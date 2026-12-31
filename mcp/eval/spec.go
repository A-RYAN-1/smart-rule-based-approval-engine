package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp/internal/approval"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The baseline: the server anyone can generate from an OpenAPI file, one tool per operation, with
// the names, descriptions and schemas the file already has.

var notWord = regexp.MustCompile(`[^a-zA-Z0-9]+`)

// skipTags are operations no generated server should offer: the harness signs in itself, and
// health checks and the scheduled job are not for users. Leaving them out helps the baseline.
var skipTags = []string{"Operations", "Auth"}

func generated(c *approval.Client, file string) (*mcp.Server, error) {
	doc, err := openapi3.NewLoader().LoadFromFile(file)
	if err != nil {
		return nil, err
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "generated", Version: "0"}, nil)
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if slices.ContainsFunc(op.Tags, func(t string) bool { return slices.Contains(skipTags, t) }) {
				continue
			}
			props, required := map[string]any{}, []string{}
			where := map[string]string{}
			for _, ref := range append(slices.Clone(item.Parameters), op.Parameters...) {
				p := ref.Value
				schema := plain(p.Schema)
				if p.Description != "" {
					schema["description"] = p.Description
				}
				props[p.Name], where[p.Name] = schema, p.In
				if p.Required {
					required = append(required, p.Name)
				}
			}
			if op.RequestBody != nil {
				if media := op.RequestBody.Value.Content.Get("application/json"); media != nil {
					props["requestBody"] = plain(media.Schema)
					required = append(required, "requestBody")
				}
			}
			schema := map[string]any{"type": "object", "properties": props}
			if len(required) > 0 {
				schema["required"] = required
			}
			name := strings.ToLower(method) + "_" + strings.Trim(notWord.ReplaceAllString(strings.TrimPrefix(path, "/api"), "_"), "_")
			about := strings.TrimSpace(op.Summary + ". " + op.Description)
			s.AddTool(&mcp.Tool{Name: name, Description: about, InputSchema: schema}, operation(c, method, path, where))
		}
	}
	return s, nil
}

func operation(c *approval.Client, method, path string, where map[string]string) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := map[string]any{}
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
				return failed(err), nil
			}
		}
		full, query := path, url.Values{}
		for name, in := range where {
			v, ok := args[name]
			if !ok {
				continue
			}
			text := fmt.Sprint(v)
			if f, ok := v.(float64); ok {
				text = fmt.Sprintf("%.0f", f)
			}
			if in == "path" {
				full = strings.ReplaceAll(full, "{"+name+"}", url.PathEscape(text))
			} else {
				query.Set(name, text)
			}
		}
		if len(query) > 0 {
			full += "?" + query.Encode()
		}
		var out json.RawMessage
		if err := c.Do(ctx, method, full, args["requestBody"], &out); err != nil {
			return failed(err), nil
		}
		if method == http.MethodGet || len(out) > 0 {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(out)}}}, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "done"}}}, nil
	}
}

func failed(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// plain copies the parts of an OpenAPI schema a model uses, with every reference resolved.
func plain(ref *openapi3.SchemaRef) map[string]any {
	out := map[string]any{}
	if ref == nil || ref.Value == nil {
		return out
	}
	v := ref.Value
	if v.Type != nil && len(*v.Type) > 0 {
		out["type"] = (*v.Type)[0]
	}
	if v.Description != "" {
		out["description"] = v.Description
	}
	if len(v.Enum) > 0 {
		out["enum"] = v.Enum
	}
	if v.Items != nil {
		out["items"] = plain(v.Items)
	}
	if v.AdditionalProperties.Schema != nil {
		out["additionalProperties"] = plain(v.AdditionalProperties.Schema)
	}
	props, required := map[string]any{}, slices.Clone(v.Required)
	for name, p := range v.Properties {
		props[name] = plain(p)
	}
	for _, part := range v.AllOf {
		sub := plain(part)
		if more, ok := sub["properties"].(map[string]any); ok {
			for name, p := range more {
				props[name] = p
			}
		}
		if more, ok := sub["required"].([]string); ok {
			required = append(required, more...)
		}
		out["type"] = "object"
	}
	if len(props) > 0 {
		out["properties"] = props
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}
