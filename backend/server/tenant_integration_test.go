package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/config"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

// TestCompanyIsolationAndOrg runs against a real database (TEST_DATABASE_URL, as
// TestMainFlow). It builds a second company straight in SQL and proves that no
// route of one company reads or changes the other's rows, then walks the
// organisation API: role matrix, reporting-tree edge cases and history.
func TestCompanyIsolationAndOrg(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	cfg, err := config.FromEnv(func(k string) string {
		return map[string]string{
			"DATABASE_URL":           dbURL,
			"JWT_SECRET":             "integration-test-secret-0123456789abcdef",
			"GIN_MODE":               "test",
			"COOKIE_SECURE":          "false",
			"CRON_SECRET":            "cron-test-secret",
			"SEED_ADMIN_PASSWORD":    "Admin@12345",
			"SEED_MANAGER_PASSWORD":  "Manager@12345",
			"SEED_EMPLOYEE_PASSWORD": "Employee@12345",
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

	call := func(method, path, token string, body any) (int, map[string]any) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	login := func(email, password string) string {
		t.Helper()
		code, out := call("POST", "/api/auth/login", "", map[string]string{"email": email, "password": password})
		if code != http.StatusOK {
			t.Fatalf("login %s: %d %v", email, code, out)
		}
		return out["data"].(map[string]any)["token"].(string)
	}
	want := func(what string, got, expected int) {
		t.Helper()
		if got != expected {
			t.Fatalf("%s: status %d, want %d", what, got, expected)
		}
	}
	data := func(out map[string]any) any { return out["data"] }
	list := func(out map[string]any) []any {
		l, _ := out["data"].([]any)
		return l
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := app.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	// --- Company B, built directly: one grade and one admin.
	var companyB, gradeB int64
	if err := app.Pool.QueryRow(ctx,
		`INSERT INTO companies (name, slug) VALUES ('Company B', 'b-' || extract(epoch from now())::bigint) RETURNING id`).Scan(&companyB); err != nil {
		t.Fatal(err)
	}
	if err := app.Pool.QueryRow(ctx,
		`INSERT INTO grades (name, annual_leave_limit, annual_expense_limit, discount_limit_percent, company_id)
		 VALUES ('Grade B', 30, 20000, 20, $1) RETURNING id`, companyB).Scan(&gradeB); err != nil {
		t.Fatal(err)
	}
	hash, err := utils.HashPassword("B-admin-pass-1")
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO users (name, email, password_hash, grade_id, role, company_id, joined_on)
	      VALUES ('B Admin', 'b-admin@b.example', $1, $2, 'ADMIN', $3, CURRENT_DATE)`, hash, gradeB, companyB)
	exec(`INSERT INTO employee_manager_history (company_id, employee_id, manager_id, effective_from)
	      SELECT company_id, id, NULL, CURRENT_DATE FROM users WHERE email = 'b-admin@b.example'`)

	adminA := login("admin@company.com", "Admin@12345")
	managerA := login("manager@company.com", "Manager@12345")
	employeeA := login("employee@company.com", "Employee@12345")
	adminB := login("b-admin@b.example", "B-admin-pass-1")

	// --- Company A has data: a holiday, a pending leave, a rule.
	if code, out := call("POST", "/api/admin/holidays", adminA, map[string]string{"date": "2031-12-25", "description": "Winter"}); code >= 300 {
		t.Fatalf("add holiday A: %d %v", code, out)
	}
	if code, out := call("POST", "/api/leaves/request", employeeA, map[string]string{
		"from_date": "2031-06-02", "to_date": "2031-06-20", "leave_type": "CASUAL", "reason": "trip"}); code >= 300 {
		t.Fatalf("long leave A: %d %v", code, out)
	}
	_, rulesA := call("GET", "/api/admin/rules", adminA, nil)
	ruleA := int64(list(rulesA)[0].(map[string]any)["id"].(float64))
	_, holsA := call("GET", "/api/admin/holidays", adminA, nil)
	holidayA := int64(list(holsA)[0].(map[string]any)["id"].(float64))
	_, pendA := call("GET", "/api/leaves/pending", managerA, nil)
	leaveA := int64(pendA["data"].(map[string]any)["requests"].([]any)[0].(map[string]any)["id"].(float64))

	// --- Company B sees none of it, on any list.
	for _, path := range []string{"/api/admin/rules", "/api/admin/holidays", "/api/admin/rules/history"} {
		code, out := call("GET", path, adminB, nil)
		want("B "+path, code, 200)
		if l := list(out); len(l) != 0 {
			t.Fatalf("B reads A's rows on %s: %v", path, l)
		}
	}
	for _, path := range []string{"/api/leaves/pending", "/api/expenses/pending", "/api/discounts/pending"} {
		code, out := call("GET", path, adminB, nil)
		want("B "+path, code, 200)
		if reqs, _ := out["data"].(map[string]any)["requests"].([]any); len(reqs) != 0 {
			t.Fatalf("B sees A's pending requests on %s: %v", path, reqs)
		}
	}
	_, all := call("GET", "/api/pending/all", adminB, nil)
	if l, _ := all["data"].(map[string]any)["leave_request"].([]any); len(l) != 0 {
		t.Fatalf("B sees A's pending on /pending/all: %v", l)
	}
	_, dist := call("GET", "/api/admin/reports/request-status-distribution", adminB, nil)
	for status, n := range data(dist).(map[string]any) {
		if n.(float64) != 0 {
			t.Fatalf("B's status report counts A's requests: %s=%v", status, n)
		}
	}
	_, byType := call("GET", "/api/admin/reports/requests-by-type", adminB, nil)
	for _, row := range list(byType) {
		if row.(map[string]any)["total_requests"].(float64) != 0 {
			t.Fatalf("B's type report counts A's requests: %v", row)
		}
	}
	_, gradesB := call("GET", "/api/org/employees", adminB, nil)
	if items := gradesB["data"].(map[string]any)["items"].([]any); len(items) != 1 {
		t.Fatalf("B should list only its own admin, got %d employees", len(items))
	}

	// --- B cannot change A's rows by id.
	code, _ := call("DELETE", fmt.Sprintf("/api/admin/rules/%d", ruleA), adminB, nil)
	if code == 200 {
		t.Fatal("B deleted A's rule")
	}
	call("DELETE", fmt.Sprintf("/api/admin/holidays/%d", holidayA), adminB, nil)
	code, _ = call("POST", fmt.Sprintf("/api/leaves/%d/approve", leaveA), adminB, map[string]string{"comment": "no"})
	if code == 200 {
		t.Fatal("B approved A's leave")
	}
	var stillPending int
	if err := app.Pool.QueryRow(ctx, `SELECT count(*) FROM leave_requests WHERE id=$1 AND status='PENDING'`, leaveA).Scan(&stillPending); err != nil || stillPending != 1 {
		t.Fatalf("A's leave changed state after B's attempt: %v %d", err, stillPending)
	}
	var ruleStill, holidayStill int
	_ = app.Pool.QueryRow(ctx, `SELECT count(*) FROM rules WHERE id=$1`, ruleA).Scan(&ruleStill)
	_ = app.Pool.QueryRow(ctx, `SELECT count(*) FROM holidays WHERE id=$1`, holidayA).Scan(&holidayStill)
	if ruleStill != 1 || holidayStill != 1 {
		t.Fatalf("A lost data to B: rule=%d holiday=%d", ruleStill, holidayStill)
	}
	// The database refuses a cross-company link even if a handler were wrong.
	if _, err := app.Pool.Exec(ctx, `INSERT INTO users (name, email, password_hash, grade_id, role, company_id)
		SELECT 'x', 'x@b.example', 'x', g.id, 'EMPLOYEE', $1 FROM grades g WHERE g.company_id <> $1 LIMIT 1`, companyB); err == nil {
		t.Fatal("the database accepted a user of company B on a grade of company A")
	}

	// --- Organisation: role matrix.
	want("employee lists employees", first(call("GET", "/api/org/employees", employeeA, nil)), 403)
	want("employee reads tree", first(call("GET", "/api/org/tree", employeeA, nil)), 403)
	want("manager reads tree", first(call("GET", "/api/org/tree", managerA, nil)), 403)
	want("manager creates a department", first(call("POST", "/api/org/departments", managerA, map[string]string{"name": "X"})), 403)
	want("manager lists own reports", first(call("GET", "/api/org/employees", managerA, nil)), 200)
	want("no token", first(call("GET", "/api/org/employees", "", nil)), 401)

	stamp := time.Now().UnixNano()
	name := func(p string) string { return fmt.Sprintf("%s-%d", p, stamp) }
	dept := name("Eng")
	code, out := call("POST", "/api/org/departments", adminA, map[string]string{"name": dept})
	want("create department", code, 201)
	want("duplicate department", first(call("POST", "/api/org/departments", adminA, map[string]string{"name": dept})), 409)
	// Same name in another company is fine.
	want("same department name in B", first(call("POST", "/api/org/departments", adminB, map[string]string{"name": dept})), 201)
	deptID := int64(out["data"].(map[string]any)["id"].(float64))
	_, gradesRows := call("GET", "/api/me", adminA, nil)
	gradeA := int64(gradesRows["data"].(map[string]any)["grade_id"].(float64))

	newEmp := func(token, email, role string, manager *int64, expect int) int64 {
		t.Helper()
		body := map[string]any{"name": email, "email": email, "password": "Passw0rd!x", "role": role,
			"grade_id": gradeA, "joined_on": "2020-01-01", "department_id": deptID}
		if manager != nil {
			body["manager_id"] = *manager
		}
		code, out := call("POST", "/api/org/employees", token, body)
		want("create "+email, code, expect)
		if code != 201 {
			return 0
		}
		return int64(out["data"].(map[string]any)["id"].(float64))
	}
	hrEmail := name("hr") + "@a.example"
	hrID := newEmp(adminA, hrEmail, "HR", nil, 201)
	hr := login(hrEmail, "Passw0rd!x")
	newEmp(hr, name("badadmin")+"@a.example", "ADMIN", nil, 403) // HR cannot mint an admin
	newEmp(hr, name("badhr")+"@a.example", "HR", nil, 403)
	newEmp(hr, hrEmail, "EMPLOYEE", nil, 409) // duplicate email
	top := newEmp(hr, name("top")+"@a.example", "MANAGER", nil, 201)
	mid := newEmp(hr, name("mid")+"@a.example", "MANAGER", &top, 201)
	leaf := newEmp(hr, name("leaf")+"@a.example", "EMPLOYEE", &mid, 201)
	newEmp(hr, name("ghost")+"@a.example", "EMPLOYEE", ptr(999999999), 422) // no such manager
	_ = hrID

	// A grade of company B cannot be used in company A.
	code, _ = call("POST", "/api/org/employees", hr, map[string]any{"name": "x", "email": name("x") + "@a.example",
		"password": "Passw0rd!x", "role": "EMPLOYEE", "grade_id": gradeB, "joined_on": "2020-01-01"})
	want("grade of another company", code, 422)

	// --- Reporting tree edge cases.
	move := func(id int64, manager *int64, from string, expect int) {
		t.Helper()
		code, out := call("PUT", fmt.Sprintf("/api/org/employees/%d/manager", id), hr,
			map[string]any{"manager_id": manager, "effective_from": from})
		if code != expect {
			t.Fatalf("move %d to %v from %s: %d, want %d: %v", id, manager, from, code, expect, out)
		}
	}
	today := time.Now().UTC().Format("2006-01-02")
	move(top, &leaf, today, 409)        // a loop: top under their own descendant
	move(top, &top, today, 422)         // self
	move(leaf, &mid, today, 200)        // same manager: nothing changes
	move(leaf, &top, "2031-01-01", 422) // in the future
	move(leaf, &top, "2019-12-31", 422) // before the assignment began
	move(leaf, &top, today, 200)        // a real move
	move(leaf, &top, today, 200)        // repeat: idempotent
	_, hist := call("GET", fmt.Sprintf("/api/org/employees/%d/manager-history", leaf), hr, nil)
	if n := len(list(hist)); n != 2 {
		t.Fatalf("history should hold the opening record and one move, got %d: %v", n, hist)
	}
	want("history for an employee", first(call("GET", fmt.Sprintf("/api/org/employees/%d/manager-history", leaf), employeeA, nil)), 403)

	// Deactivation: refused while a manager has active reports, allowed after.
	deactivate := func(id int64, expect int) {
		t.Helper()
		want(fmt.Sprintf("deactivate %d", id), first(call("PUT", fmt.Sprintf("/api/org/employees/%d", id), hr,
			map[string]any{"status": "INACTIVE", "exit_on": today})), expect)
	}
	deactivate(top, 409) // mid and leaf report to top
	deactivate(leaf, 200)
	// An inactive employee cannot sign in and cannot become a manager.
	code, _ = call("POST", "/api/auth/login", "", map[string]string{"email": name("leaf") + "@a.example", "password": "Passw0rd!x"})
	want("inactive login", code, 401)
	move(mid, &leaf, today, 422)

	// B cannot read A's people, and ids answer the same as a missing row.
	want("B reads A's employee", first(call("GET", fmt.Sprintf("/api/org/employees/%d", top), adminB, nil)), 404)
	want("B moves A's employee", first(call("PUT", fmt.Sprintf("/api/org/employees/%d/manager", mid), adminB,
		map[string]any{"manager_id": nil, "effective_from": today})), 404)
	want("employee reads another employee", first(call("GET", fmt.Sprintf("/api/org/employees/%d", top), employeeA, nil)), 404)
	_, tree := call("GET", "/api/org/tree", hr, nil)
	if len(list(tree)) == 0 {
		t.Fatal("HR sees an empty tree")
	}
}

func first(code int, _ map[string]any) int { return code }
func ptr(v int64) *int64                   { return &v }
