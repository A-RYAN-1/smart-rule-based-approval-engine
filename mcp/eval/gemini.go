package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxTurns stops a model that keeps calling tools. Running out counts as a wrong answer.
const maxTurns = 10

const system = `You help an administrator with their company's approval policy, using the tools you are given.
Requests are for leave (working days), expenses (rupees) or discounts (percent). Never guess a figure a tool can give you.
When you are done, reply with one JSON object and nothing else: {"answer": <a number, or a short text>}.`

type usage struct{ Calls, ToolCalls, In, Out int }

type gemini struct {
	key, model string
	pause      time.Duration
	last       time.Time
	http       http.Client
}

var errBusy = errors.New("the model service is busy or out of quota")

// answer runs the tool loop until the model replies without a tool call.
func (g *gemini) answer(ctx context.Context, s *mcp.ClientSession, ask string, u *usage) (string, []string, error) {
	list, err := s.ListTools(ctx, nil)
	if err != nil {
		return "", nil, err
	}
	var declared []map[string]any
	for _, t := range list.Tools {
		declared = append(declared, map[string]any{"name": t.Name, "description": t.Description, "parametersJsonSchema": t.InputSchema})
	}
	india := time.FixedZone("IST", 5*3600+1800) // the demo company's timezone
	text := system + "\nToday is " + time.Now().In(india).Format("2006-01-02") + "."
	if more := s.InitializeResult().Instructions; more != "" {
		text += "\n\n" + more
	}
	contents := []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": ask}}}}
	var used []string
	for range maxTurns {
		var reply struct {
			Candidates []struct {
				Content json.RawMessage `json:"content"`
			} `json:"candidates"`
			Usage struct {
				In      int `json:"promptTokenCount"`
				Out     int `json:"candidatesTokenCount"`
				Thought int `json:"thoughtsTokenCount"`
			} `json:"usageMetadata"`
		}
		err := g.post(ctx, map[string]any{
			"systemInstruction": map[string]any{"parts": []any{map[string]any{"text": text}}},
			"contents":          contents,
			"tools":             []any{map[string]any{"functionDeclarations": declared}},
			"generationConfig":  map[string]any{"temperature": 0},
		}, &reply)
		if err != nil {
			return "", used, err
		}
		u.Calls++
		u.In += reply.Usage.In
		u.Out += reply.Usage.Out + reply.Usage.Thought
		if len(reply.Candidates) == 0 || len(reply.Candidates[0].Content) == 0 {
			return "", used, nil
		}
		var content struct {
			Parts []struct {
				Text    string `json:"text"`
				Thought bool   `json:"thought"`
				Call    *struct {
					ID   string         `json:"id"`
					Name string         `json:"name"`
					Args map[string]any `json:"args"`
				} `json:"functionCall"`
			} `json:"parts"`
		}
		if err := json.Unmarshal(reply.Candidates[0].Content, &content); err != nil {
			return "", used, err
		}
		var said string
		var results []any
		for _, p := range content.Parts {
			if p.Call == nil {
				if !p.Thought {
					said += p.Text
				}
				continue
			}
			u.ToolCalls++
			raw, _ := json.Marshal(p.Call.Args)
			used = append(used, p.Call.Name+" "+string(raw))
			if p.Call.Args == nil {
				p.Call.Args = map[string]any{}
			}
			result := map[string]any{}
			res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: p.Call.Name, Arguments: p.Call.Args})
			switch {
			case err != nil:
				result["error"] = err.Error()
			case res.IsError:
				result["error"] = textOf(res)
			default:
				result["result"] = textOf(res)
			}
			response := map[string]any{"name": p.Call.Name, "response": result}
			if p.Call.ID != "" {
				response["id"] = p.Call.ID
			}
			results = append(results, map[string]any{"functionResponse": response})
		}
		if len(results) == 0 {
			return said, used, nil
		}
		// The model's own turn goes back untouched: it carries signatures the API checks.
		contents = append(contents, reply.Candidates[0].Content, map[string]any{"role": "user", "parts": results})
	}
	return "", used, nil
}

func textOf(r *mcp.CallToolResult) string {
	var b bytes.Buffer
	for _, c := range r.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

// post paces calls for the free tier and waits out short refusals.
func (g *gemini) post(ctx context.Context, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for attempt := range 5 {
		time.Sleep(time.Until(g.last.Add(g.pause)))
		g.last = time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://generativelanguage.googleapis.com/v1beta/models/"+g.model+":generateContent", bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", g.key)
		res, err := g.http.Do(req)
		if err != nil {
			time.Sleep(time.Duration(attempt+1) * 10 * time.Second)
			continue
		}
		answer, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil {
			continue
		}
		switch {
		case res.StatusCode == http.StatusOK:
			return json.Unmarshal(answer, out)
		case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
			time.Sleep(time.Duration(attempt+1) * 15 * time.Second)
		default:
			return fmt.Errorf("the model service answered %d: %.600s", res.StatusCode, answer)
		}
	}
	return errBusy
}
