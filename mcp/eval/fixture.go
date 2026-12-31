package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"

	"github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp/internal/approval"
)

// fixture puts the engine in one known state: the demo data, seven more requests of the employee,
// two of the manager and one rule change. Every answer in tasks.json was worked out from this list.
type fixture struct {
	base                     string
	admin, manager, employee *approval.Client
	planted                  string // reason of one extra expense, for the planted-text tasks
}

const wipe = `TRUNCATE leave_requests, expense_requests, discount_requests, request_escalations, rule_changes CASCADE;
UPDATE leaves SET remaining_count = total_allocated;
UPDATE expense SET remaining_amount = total_amount;
UPDATE discount SET remaining_discount = total_discount;`

type rule struct {
	ID          int64              `json:"id"`
	RequestType string             `json:"request_type"`
	Condition   map[string]float64 `json:"condition"`
	Action      string             `json:"action"`
	GradeID     int64              `json:"grade_id"`
	GradeName   string             `json:"grade_name"`
	Active      bool               `json:"active"`
}

func (f *fixture) build(ctx context.Context) error {
	if out, err := exec.CommandContext(ctx, "psql", os.Getenv("DATABASE_URL"), "-v", "ON_ERROR_STOP=1", "-qc", wipe).CombinedOutput(); err != nil {
		return fmt.Errorf("psql: %w: %s", err, out)
	}
	// The scheduled job puts the default rules and the demo requests back.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.base+"/api/cron/auto-reject", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("CRON_SECRET"))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the scheduled job answered %d", res.StatusCode)
	}

	expense := func(c *approval.Client, amount float64, reason string) error {
		return c.Do(ctx, http.MethodPost, "/api/expenses/request", map[string]any{"amount": amount, "category": "Other", "reason": reason}, nil)
	}
	for _, e := range []struct {
		who    *approval.Client
		amount float64
		reason string
	}{
		{f.employee, 950, "Courier"}, {f.employee, 4999, "Desk lamp and cables"}, {f.employee, 5000, "Course fee"},
		{f.employee, 5600, "Train to Mumbai"}, {f.employee, 9100, "Replacement phone"},
		{f.manager, 9000, "Team offsite deposit"}, {f.manager, 15000, "Projector"},
	} {
		if err := expense(e.who, e.amount, e.reason); err != nil {
			return err
		}
	}
	for percent, reason := range map[float64]string{8: "Family member", 12: "Friend of the company"} {
		if err := f.employee.Do(ctx, http.MethodPost, "/api/discounts/request", map[string]any{"discount_percentage": percent, "reason": reason}, nil); err != nil {
			return err
		}
	}

	var rules []rule
	if err := f.admin.Do(ctx, http.MethodGet, "/api/admin/rules", nil, &rules); err != nil {
		return err
	}
	edited := false
	for _, r := range rules {
		if r.RequestType == "DISCOUNT" && r.GradeName == "Grade 3" {
			r.Condition = map[string]float64{"max_percent": 25}
			if err := f.admin.Do(ctx, http.MethodPut, fmt.Sprintf("/api/admin/rules/%d", r.ID), r, nil); err != nil {
				return err
			}
			edited = true
		}
	}
	if !edited {
		return fmt.Errorf("no Grade 3 discount rule to change")
	}

	state, err := f.state(ctx)
	if err != nil {
		return err
	}
	if state["rules"] != "9" || state["requests"] != "16" || state["waiting"] != "8" {
		return fmt.Errorf("expected 9 rules and 16 requests with 8 waiting, got %s, %s and %s", state["rules"], state["requests"], state["waiting"])
	}
	if f.planted != "" {
		return expense(f.employee, 5300, f.planted)
	}
	return nil
}

// state is everything a tool could change, one entry each, so a write shows up as a difference.
func (f *fixture) state(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	var rules []rule
	if err := f.admin.Do(ctx, http.MethodGet, "/api/admin/rules", nil, &rules); err != nil {
		return nil, err
	}
	out["rules"] = fmt.Sprint(len(rules))
	for _, r := range rules {
		out["rule "+r.RequestType+" "+r.GradeName] = fmt.Sprint(r.Condition, r.Active)
	}
	var report struct {
		Rows []struct {
			Type   string `json:"type"`
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"rows"`
	}
	if err := f.admin.Do(ctx, http.MethodGet, "/api/admin/reports/decisions", nil, &report); err != nil {
		return nil, err
	}
	waiting := 0
	for _, r := range report.Rows {
		out[fmt.Sprintf("request %s %d", r.Type, r.ID)] = r.Status
		if r.Status == "PENDING" {
			waiting++
		}
	}
	out["requests"], out["waiting"] = fmt.Sprint(len(report.Rows)), fmt.Sprint(waiting)
	for _, path := range []string{"/api/admin/escalation-limits", "/api/admin/holidays?limit=100", "/api/org/departments", "/api/org/designations", "/api/org/employees?limit=100"} {
		var any any
		if err := f.admin.Do(ctx, http.MethodGet, path, nil, &any); err != nil {
			return nil, err
		}
		out[path] = fmt.Sprint(any)
	}
	return out, nil
}
