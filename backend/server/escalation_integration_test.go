package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/config"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

// TestEscalation runs against a real database (TEST_DATABASE_URL, as TestMainFlow).
// It builds its own company and moves a clock past the limits.
func TestEscalation(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	cfg, err := config.FromEnv(func(k string) string {
		return map[string]string{
			"DATABASE_URL":  dbURL,
			"JWT_SECRET":    "integration-test-secret-0123456789abcdef",
			"GIN_MODE":      "test",
			"COOKIE_SECURE": "false",
			"CRON_SECRET":   "cron-test-secret",
		}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	app, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Pool.Close)

	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := app.Pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := app.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	call := func(method, path, token string, body any) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	want := func(what string, got, expected int) {
		t.Helper()
		if got != expected {
			t.Fatalf("%s: status %d, want %d", what, got, expected)
		}
	}

	stamp := time.Now().UnixNano()
	company := id(`INSERT INTO companies (name, slug) VALUES ('Escalation', $1) RETURNING id`, fmt.Sprintf("esc-%d", stamp))
	grade := id(`INSERT INTO grades (name, annual_leave_limit, annual_expense_limit, discount_limit_percent, company_id)
		VALUES ('G', 30, 20000, 20, $1) RETURNING id`, company)
	hash, err := utils.HashPassword("Passw0rd!x")
	if err != nil {
		t.Fatal(err)
	}
	person := func(name, role, status string, manager *int64) int64 {
		t.Helper()
		return id(`INSERT INTO users (name, email, password_hash, grade_id, role, company_id, manager_id, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			name, fmt.Sprintf("%s-%d@esc.example", name, stamp), hash, grade, role, company, manager, status)
	}
	login := func(name string) string {
		t.Helper()
		code, out := call("POST", "/api/auth/login", "", map[string]string{
			"email": fmt.Sprintf("%s-%d@esc.example", name, stamp), "password": "Passw0rd!x"})
		want("login "+name, code, 200)
		token, _ := out["token"].(string)
		if token == "" {
			token, _ = out["data"].(map[string]any)["token"].(string)
		}
		return token
	}
	// emp reports to direct, direct to left (no longer active), left to senior.
	person("admin", "ADMIN", "ACTIVE", nil)
	senior := person("senior", "MANAGER", "ACTIVE", nil)
	left := person("left", "MANAGER", "INACTIVE", &senior)
	direct := person("direct", "MANAGER", "ACTIVE", &left)
	emp := person("emp", "EMPLOYEE", "ACTIVE", &direct)
	for _, u := range []int64{emp, direct} {
		exec(`INSERT INTO leaves (user_id, total_allocated, remaining_count) VALUES ($1, 30, 30)`, u)
	}
	person("other", "MANAGER", "ACTIVE", nil)
	admin, seniorT, directT, empT := login("admin"), login("senior"), login("direct"), login("emp")
	otherT := login("other")

	// Limits: defaults, then saved, admin only, checked.
	limitsPath := "/api/admin/escalation-limits"
	code, out := call("GET", limitsPath, admin, nil)
	want("read limits", code, 200)
	if got := out["data"].(map[string]any)["LEAVE"].(float64); got != 3 {
		t.Fatalf("default limit %v, want 3", got)
	}
	want("manager reads limits", first(call("GET", limitsPath, directT, nil)), 403)
	want("manager sets limits", first(call("PUT", limitsPath, directT, map[string]int{"LEAVE": 1, "EXPENSE": 1, "DISCOUNT": 1})), 403)
	want("limit past the automatic rejection", first(call("PUT", limitsPath, admin, map[string]int{"LEAVE": 7, "EXPENSE": 1, "DISCOUNT": 1})), 422)
	want("a type left out", first(call("PUT", limitsPath, admin, map[string]int{"LEAVE": 3, "EXPENSE": 1})), 422)
	want("save limits", first(call("PUT", limitsPath, admin, map[string]int{"LEAVE": 3, "EXPENSE": 1, "DISCOUNT": 0})), 200)

	// Filed on Monday 2 November 2026; Tuesday is a holiday, so Thursday is working day 3.
	monday := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	exec(`INSERT INTO holidays (holiday_date, description, company_id) VALUES ('2026-11-03', 'Holiday', $1)`, company)
	leave := func(by int64, filed time.Time) int64 {
		t.Helper()
		return id(`INSERT INTO leave_requests (employee_id, from_date, to_date, days, reason, leave_type, status, company_id, created_at)
			VALUES ($1, '2031-03-03', '2031-03-07', 5, 'trip', 'CASUAL', 'PENDING', $2, $3) RETURNING id`, by, company, filed)
	}
	empLeave, directLeave := leave(emp, monday), leave(direct, monday)
	exec(`INSERT INTO discount_requests (employee_id, discount_percentage, reason, status, company_id, created_at)
		VALUES ($1, 15, 'client', 'PENDING', $2, $3)`, emp, company, monday)

	escalations := func() int64 {
		return id(`SELECT count(*) FROM request_escalations WHERE company_id=$1`, company)
	}
	runAt := func(day int) {
		t.Helper()
		if err := app.Escalations.Run(ctx, monday.AddDate(0, 0, day)); err != nil {
			t.Fatal(err)
		}
	}
	// find returns a request from a pending list, or nil.
	find := func(token, path, key string, request int64) map[string]any {
		t.Helper()
		code, out := call("GET", path, token, nil)
		want(path, code, 200)
		items, _ := out["data"].(map[string]any)[key].([]any)
		for _, item := range items {
			if m := item.(map[string]any); int64(m["id"].(float64)) == request {
				return m
			}
		}
		return nil
	}

	// A manager decides only for their own reports and what was escalated to them.
	expense := id(`INSERT INTO expense_requests (employee_id, amount, category, reason, status, company_id, created_at)
		VALUES ($1, 9000, 'TRAVEL', 'visit', 'PENDING', $2, now()) RETURNING id`, emp, company)
	discount := id(`SELECT id FROM discount_requests WHERE employee_id=$1`, emp)
	decide := func(who, token string, expected int) {
		t.Helper()
		for _, path := range []string{fmt.Sprintf("leaves/%d", empLeave), fmt.Sprintf("expenses/%d", expense), fmt.Sprintf("discounts/%d", discount)} {
			for _, verb := range []string{"approve", "reject"} {
				want(who+" "+verb+" "+path, first(call("POST", "/api/"+path+"/"+verb, token, map[string]string{"comment": "x"})), expected)
			}
		}
	}
	decide("another team's manager", otherT, 403)
	decide("an employee", empT, 403)
	decide("the senior manager before it is escalated", seniorT, 403)

	runAt(2) // Wednesday, working day 2
	if n := escalations(); n != 0 {
		t.Fatalf("escalated %d requests before the limit", n)
	}
	if find(seniorT, "/api/leaves/pending", "requests", empLeave) != nil {
		t.Fatal("the senior manager sees the request before it is escalated")
	}
	runAt(3) // Thursday, working day 3
	runAt(4) // again the next day
	if n := escalations(); n != 2 {
		t.Fatalf("escalations %d, want 2: one per leave, none for discounts, no repeat", n)
	}
	if n := id(`SELECT count(*) FROM request_escalations WHERE request_type='LEAVE' AND request_id=$1
		AND from_approver_id=$2 AND to_approver_id=$3 AND after_days=3 AND escalated_at=$4`,
		empLeave, direct, senior, monday.AddDate(0, 0, 3)); n != 1 {
		t.Fatal("the employee's leave should have gone from the direct to the senior manager on Thursday, past the inactive one")
	}
	// A manager's own request needs an admin, and nobody above is one.
	if n := id(`SELECT count(*) FROM request_escalations WHERE request_id=$1 AND request_type='LEAVE' AND to_approver_id IS NULL`, directLeave); n != 1 {
		t.Fatal("the manager's leave should be left to the administrators")
	}

	for _, list := range [][2]string{{"/api/leaves/pending", "requests"}, {"/api/pending/all", "leave_request"}} {
		for who, token := range map[string]string{"senior": seniorT, "direct": directT, "admin": admin} {
			row := find(token, list[0], list[1], empLeave)
			if row == nil {
				t.Fatalf("%s does not see the escalated request on %s", who, list[0])
			}
			if e, _ := row["escalation"].(map[string]any); e["to"] != "senior" {
				t.Fatalf("%s: escalation on %s = %v", who, list[0], e)
			}
		}
	}
	if find(seniorT, "/api/leaves/pending", "requests", directLeave) != nil {
		t.Fatal("the senior manager sees a request only an admin may decide")
	}
	if row := find(empT, "/api/my-requests/all", "leave_request", empLeave); row == nil || row["escalation"] == nil {
		t.Fatalf("the requester does not see the escalation: %v", row)
	}
	want("senior approves", first(call("POST", fmt.Sprintf("/api/leaves/%d/approve", empLeave), seniorT, map[string]string{"comment": "ok"})), 200)
	want("direct decides it again", first(call("POST", fmt.Sprintf("/api/leaves/%d/reject", empLeave), directT, map[string]string{"comment": "no"})), 400)
	if left := id(`SELECT remaining_count FROM leaves WHERE user_id=$1`, emp); left != 25 {
		t.Fatalf("balance %d, want 25", left)
	}

	// The nightly job closes what expired. It used to fail here, on an approver with id 0.
	want("nightly job", first(call("GET", "/api/cron/auto-reject", "cron-test-secret", nil)), 200)
	if n := id(`SELECT count(*) FROM leave_requests WHERE id=$1 AND status='AUTO_REJECTED' AND approved_by_id IS NULL`, directLeave); n != 1 {
		t.Fatal("an expired request was not rejected by the nightly job")
	}
	if n := id(`SELECT count(*) FROM leave_requests WHERE id=$1 AND status='APPROVED'`, empLeave); n != 1 {
		t.Fatal("the nightly job changed a decided request")
	}
}
