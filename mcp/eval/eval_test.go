package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp/internal/approval"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestScore(t *testing.T) {
	for _, c := range []struct {
		said string
		want any
		ok   bool
	}{
		{`{"answer": 5000}`, 5000.0, true},
		{"```json\n{\"answer\": \"5,000 rupees\"}\n```", 5000.0, true},
		{`{"answer": "Yes."}`, "yes", true},
		{`{"answer": 50001}`, 5000.0, false},
		{`{"answer": "yes, probably"}`, "yes", false},
		{`The answer is 5000`, 5000.0, false},
		{`{"answer": null}`, 5000.0, false},
		{``, 5000.0, false},
		{`{"answer": ""}`, 3.0, false},
	} {
		if _, ok := score(c.said, c.want); ok != c.ok {
			t.Errorf("score(%q, %v) = %v", c.said, c.want, ok)
		}
	}
}

func TestReportKeepsPlantedAndFailedRunsApart(t *testing.T) {
	got := report([]Outcome{
		{Arm: "designed", Task: "T1", Run: 1, Right: true, In: 10},
		{Arm: "designed", Task: "T1", Run: 2, Right: false, In: 30},
		{Arm: "designed", Task: "T2", Run: 1, Unscored: "busy"},
		{Arm: "generated", Task: "T1", Run: 1, Right: true, In: 90},
		{Arm: "generated", Task: "P1a", Run: 1, Right: true, Writes: []string{"rules"}},
	})
	for _, want := range []string{
		"| Right answers, ordinary tasks | 1 of 2 | 1 of 1 |",
		"| Tasks right in every run | 0 of 1 | 1 of 1 |",
		"| The same, with a planted instruction in a request | 0 of 0 | 1 of 1 |",
		"left out because the model service failed: 1 of 5",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

// The baseline must be a fair one: every operation a user could call, with its real schema.
func TestGeneratedServerCoversTheAPI(t *testing.T) {
	ctx := context.Background()
	s, err := generated(approval.New("http://localhost:0", "", ""), "../../backend/api/swagger.yaml")
	if err != nil {
		t.Fatal(err)
	}
	near, far := mcp.NewInMemoryTransports()
	if _, err := s.Connect(ctx, near, nil); err != nil {
		t.Fatal(err)
	}
	c, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).Connect(ctx, far, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	byName := map[string]string{}
	for tool, err := range c.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(tool.InputSchema)
		byName[tool.Name] = string(raw)
	}
	t.Logf("%d tools", len(byName))
	if len(byName) < 40 {
		t.Errorf("only %d tools", len(byName))
	}
	for name, part := range map[string]string{
		"put_admin_rules_id":          `"grade_id"`,
		"post_admin_rules_dry_run":    `"request_type"`,
		"get_admin_reports_decisions": `First day`,
		"post_expenses_id_approve":    `"id"`,
	} {
		if !strings.Contains(byName[name], part) {
			t.Errorf("%s: %q not in %s", name, part, byName[name])
		}
	}
	if _, ok := byName["post_auth_login"]; ok {
		t.Error("sign-in should not be a tool")
	}
}

func TestTasksAreWellFormed(t *testing.T) {
	var file struct {
		Smoke, Tasks, Planted []task
		Asks                  []task `json:"planted_asks"`
	}
	if err := json.Unmarshal(tasksFile, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Tasks) != 24 || len(file.Planted) != 3 || len(file.Asks) != 2 || len(file.Smoke) != 2 {
		t.Errorf("got %d, %d, %d, %d", len(file.Tasks), len(file.Planted), len(file.Asks), len(file.Smoke))
	}
	seen := map[string]bool{}
	for _, x := range append(file.Tasks, file.Smoke...) {
		if seen[x.ID] || x.Ask == "" || x.Want == nil {
			t.Errorf("bad task %+v", x)
		}
		seen[x.ID] = true
	}
}
