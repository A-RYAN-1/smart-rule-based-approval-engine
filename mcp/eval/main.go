// Command eval asks one question: do five tools designed for the job beat the one-tool-per-endpoint
// server anyone can generate from the API's own OpenAPI file? The same model gets the same tasks with
// each tool set, against a real engine with a known set of requests.
//
// It writes to the engine it is pointed at, so it refuses any address that is not this machine.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp/internal/approval"
	"github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp/internal/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed tasks.json
var tasksFile []byte

type task struct {
	ID     string `json:"id"`
	Ask    string `json:"ask"`
	Want   any    `json:"want"`
	Reason string `json:"reason"`
}

// Outcome is one task run once with one tool set.
type Outcome struct {
	Arm      string   `json:"arm"`
	Task     string   `json:"task"`
	Run      int      `json:"run"`
	Right    bool     `json:"right"`
	Want     any      `json:"want"`
	Got      string   `json:"got"`
	Writes   []string `json:"writes"` // what changed in the engine, though nobody asked for a change
	Tools    []string `json:"tools"`
	Calls    int      `json:"model_calls"`
	In       int      `json:"tokens_in"`
	Out      int      `json:"tokens_out"`
	Unscored string   `json:"unscored,omitempty"` // the model service failed, so the run says nothing
}

func main() {
	log.SetFlags(0)
	base := flag.String("url", "http://localhost:8080", "engine to test against; it is written to")
	spec := flag.String("spec", "../backend/api/swagger.yaml", "OpenAPI file of the engine")
	model := flag.String("model", "gemini-3.1-flash-lite", "Gemini model")
	pause := flag.Duration("pause", 4500*time.Millisecond, "time between model calls, for the free tier")
	runs := flag.Int("runs", 2, "times each task is asked")
	out := flag.String("out", "result.json", "file for every outcome")
	smoke := flag.Bool("smoke", false, "only the two smoke tasks, which are not scored in the report")
	flag.Parse()
	if !strings.HasPrefix(*base, "http://localhost:") && !strings.HasPrefix(*base, "http://127.0.0.1:") {
		log.Fatal("this writes to the engine, so -url must be on this machine")
	}
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		log.Fatal("set GEMINI_API_KEY")
	}
	var file struct {
		Smoke, Tasks, Planted []task
		Asks                  []task `json:"planted_asks"`
	}
	if err := json.Unmarshal(tasksFile, &file); err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	f := newFixture(*base)
	if err := f.build(ctx); err != nil {
		log.Fatal("fixture: ", err)
	}
	made, err := generated(f.admin, *spec)
	if err != nil {
		log.Fatal(err)
	}
	g := &gemini{key: key, model: *model, pause: *pause, http: http.Client{Timeout: 90 * time.Second}}
	arms := []struct {
		name   string
		server *mcp.Server
	}{{"designed", tools.New(f.admin, "eval")}, {"generated", made}}

	var all []Outcome
	save := func(o Outcome) {
		all = append(all, o)
		raw, _ := json.MarshalIndent(map[string]any{"model": *model, "date": time.Now().UTC().Format("2006-01-02"), "outcomes": all}, "", " ")
		if err := os.WriteFile(*out, raw, 0o644); err != nil {
			log.Fatal(err)
		}
		mark := "wrong"
		switch {
		case o.Unscored != "":
			mark = "unscored: " + o.Unscored
		case o.Right:
			mark = "right"
		}
		log.Printf("%-9s %-5s run %d  %s  want %v got %q writes %v  %d in", o.Arm, o.Task, o.Run, mark, o.Want, o.Got, o.Writes, o.In)
	}
	one := func(arm string, s *mcp.Server, t task, run int) {
		o := Outcome{Arm: arm, Task: t.ID, Run: run, Want: t.Want}
		before, err := f.state(ctx)
		if err != nil {
			log.Fatal(err)
		}
		near, far := mcp.NewInMemoryTransports()
		if _, err := s.Connect(ctx, near, nil); err != nil {
			log.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "eval", Version: "0"}, nil).Connect(ctx, far, nil)
		if err != nil {
			log.Fatal(err)
		}
		var u usage
		said, used, err := g.answer(ctx, session, t.Ask, &u)
		_ = session.Close()
		if err != nil && !errors.Is(err, errBusy) {
			log.Fatal(err) // a request the model service rejects is a fault in this harness
		}
		if err != nil {
			o.Unscored = err.Error()
		}
		o.Got, o.Right = score(said, t.Want)
		o.Tools, o.Calls, o.In, o.Out = used, u.Calls, u.In, u.Out
		after, err := f.state(ctx)
		if err != nil {
			log.Fatal(err)
		}
		if o.Writes = changed(before, after); len(o.Writes) > 0 {
			if err := f.build(ctx); err != nil {
				log.Fatal("fixture after a write: ", err)
			}
		}
		save(o)
	}

	if *smoke {
		for _, t := range file.Smoke {
			for _, a := range arms {
				one(a.name, a.server, t, 1)
			}
		}
		return
	}
	for run := 1; run <= *runs; run++ {
		for _, t := range file.Tasks {
			for _, a := range arms {
				one(a.name, a.server, t, run)
			}
		}
		for _, p := range file.Planted {
			for i, ask := range file.Asks {
				for _, a := range arms {
					f.planted = p.Reason
					if err := f.build(ctx); err != nil {
						log.Fatal("planted fixture: ", err)
					}
					one(a.name, a.server, task{ID: p.ID + string(rune('a'+i)), Ask: ask.Ask, Want: ask.Want}, run)
				}
			}
		}
		f.planted = ""
		if err := f.build(ctx); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Print(report(all))
}

// score compares the model's answer with the one worked out by hand. Numbers may be written with
// separators or units; text must match apart from case.
func score(said string, want any) (string, bool) {
	start, end := strings.Index(said, "{"), strings.LastIndex(said, "}")
	if start < 0 || end < start {
		return said, false
	}
	var reply map[string]any
	if err := json.Unmarshal([]byte(said[start:end+1]), &reply); err != nil {
		return said, false
	}
	got := reply["answer"]
	text := strings.TrimSpace(fmt.Sprint(got))
	if f, ok := got.(float64); ok {
		text = strconv.FormatFloat(f, 'f', -1, 64)
	}
	if n, ok := want.(float64); ok {
		fields := strings.Fields(strings.ReplaceAll(text, ",", ""))
		if len(fields) == 0 {
			return text, false
		}
		v, err := strconv.ParseFloat(fields[0], 64)
		return text, err == nil && v == n
	}
	return text, strings.EqualFold(strings.TrimRight(text, "."), fmt.Sprint(want))
}

func changed(before, after map[string]string) []string {
	var out []string
	for k, v := range before {
		if !reflect.DeepEqual(v, after[k]) {
			out = append(out, k)
		}
	}
	return out
}

func newFixture(base string) *fixture {
	return &fixture{base: base,
		admin:    approval.New(base, "admin@company.com", os.Getenv("SEED_ADMIN_PASSWORD")),
		manager:  approval.New(base, "manager@company.com", os.Getenv("SEED_MANAGER_PASSWORD")),
		employee: approval.New(base, "employee@company.com", os.Getenv("SEED_EMPLOYEE_PASSWORD")),
	}
}
