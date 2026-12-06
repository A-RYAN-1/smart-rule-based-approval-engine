package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	apidocs "github.com/ankita-advitot/rule_based_approval_engine/api"
	"github.com/ankita-advitot/rule_based_approval_engine/api/speccheck"
	"github.com/ankita-advitot/rule_based_approval_engine/config"
)

// TestMainFlow runs against a real, empty PostgreSQL database named by
// TEST_DATABASE_URL (CI starts one; locally see the README). It is skipped
// when the variable is not set.
func TestMainFlow(t *testing.T) {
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
			"DEMO_MODE":              "true",
		}[k]
	})
	if err != nil {
		t.Fatal(err)
	}

	app, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Pool.Close)

	// The API reference is public, and the spec describes every route the
	// running server has, including the ones New registers itself.
	for path, want := range map[string]string{
		apidocs.UIPath:   "swagger-ui",
		apidocs.SpecPath: "openapi: 3.0.3",
	} {
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("GET %s: %d, body lacks %q", path, rec.Code, want)
		}
	}
	var served []string
	for _, r := range app.Router.Routes() {
		served = append(served, speccheck.FromGin(r.Method, r.Path))
	}
	described, err := speccheck.Operations(apidocs.Spec)
	if err != nil {
		t.Fatal(err)
	}
	undocumented, unserved := speccheck.Diff(described, served,
		[]string{"GET " + apidocs.UIPath, "GET " + apidocs.SpecPath})
	if len(undocumented)+len(unserved) > 0 {
		t.Fatalf("spec drift: served but undocumented %v, documented but not served %v", undocumented, unserved)
	}

	// Building a second time must be a no-op for migrations and seeding.
	again, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("second startup: %v", err)
	}
	again.Pool.Close()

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
	status := func(out map[string]any) string {
		data, _ := out["data"].(map[string]any)
		return fmt.Sprint(data["status"])
	}

	if code, out := call("GET", "/api/health", "", nil); code != http.StatusOK || out["database"] != "ok" {
		t.Fatalf("health: %d %v", code, out)
	}

	email := "employee@example.com"
	if code, out := call("POST", "/api/auth/register", "", map[string]string{
		"name": "Employee", "email": email, "password": "Employee@123",
	}); code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, out)
	}
	if code, _ := call("POST", "/api/auth/register", "", map[string]string{
		"name": "Mallory", "email": "admin@company.com", "password": "Mallory@123",
	}); code != http.StatusConflict {
		t.Fatalf("sign-up with the admin email must be refused, got %d", code)
	}

	employee := login(email, "Employee@123")
	manager := login("manager@company.com", "Manager@12345")

	// Grade 1 rule: up to 3 days is approved by the system.
	if _, out := call("POST", "/api/leaves/request", employee, map[string]string{
		"from_date": "2031-03-03", "to_date": "2031-03-04", "leave_type": "CASUAL", "reason": "family",
	}); status(out) != "AUTO_APPROVED" {
		t.Fatalf("short leave should be auto-approved: %v", out)
	}
	// Longer leave waits for the manager.
	if _, out := call("POST", "/api/leaves/request", employee, map[string]string{
		"from_date": "2031-04-07", "to_date": "2031-04-18", "leave_type": "CASUAL", "reason": "trip",
	}); status(out) != "PENDING" {
		t.Fatalf("long leave should be pending: %v", out)
	}

	// Every request says why it has its status: the rule and the limit that
	// applied at submission.
	_, mine := call("GET", "/api/my-requests/all", employee, nil)
	leaves := mine["data"].(map[string]any)["leave_request"].([]any)
	got := map[string]string{}
	for _, l := range leaves {
		row := l.(map[string]any)
		d, ok := row["decision"].(map[string]any)
		if !ok {
			t.Fatalf("leave %v has no decision: %v", row["id"], row)
		}
		if d["rule_id"] == nil || d["limit"] != float64(3) {
			t.Fatalf("decision lacks rule or limit: %v", d)
		}
		got[fmt.Sprint(row["status"])] = fmt.Sprint(d["kind"])
	}
	if got["AUTO_APPROVED"] != "AUTO_APPROVED" || got["PENDING"] != "SENT_TO_PERSON" {
		t.Fatalf("decision kinds by status: %v", got)
	}
	// The per-type list and the manager's pending list explain it too.
	_, perType := call("GET", "/api/leaves/my", employee, nil)
	for _, l := range perType["data"].(map[string]any)["requests"].([]any) {
		if _, ok := l.(map[string]any)["decision"].(map[string]any); !ok {
			t.Fatalf("per-type leave has no decision: %v", l)
		}
	}
	_, pendingAll := call("GET", "/api/pending/all", manager, nil)
	pend := pendingAll["data"].(map[string]any)["leave_request"].([]any)
	if len(pend) == 0 {
		t.Fatalf("manager sees no pending leave: %v", pendingAll)
	}
	if d, ok := pend[0].(map[string]any)["decision"].(map[string]any); !ok || d["kind"] != "SENT_TO_PERSON" {
		t.Fatalf("pending leave decision: %v", pend[0])
	}

	code, out := call("GET", "/api/leaves/pending", manager, nil)
	if code != http.StatusOK {
		t.Fatalf("pending: %d %v", code, out)
	}
	requests := out["data"].(map[string]any)["requests"].([]any)
	if len(requests) != 1 {
		t.Fatalf("manager should see 1 pending leave, got %d", len(requests))
	}
	id := int64(requests[0].(map[string]any)["id"].(float64))
	if code, out := call("POST", fmt.Sprintf("/api/leaves/%d/approve", id), manager, map[string]string{"comment": "ok"}); code != http.StatusOK {
		t.Fatalf("approve: %d %v", code, out)
	}

	if code, _ := call("GET", "/api/admin/rules", employee, nil); code == http.StatusOK {
		t.Fatal("an employee must not read the admin rules")
	}
	if code, _ := call("GET", "/api/me", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("no token should be 401, got %d", code)
	}
	if code, _ := call("GET", "/api/cron/auto-reject", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("cron without the secret should be 401, got %d", code)
	}
	if code, _ := call("GET", "/api/cron/auto-reject", "cron-test-secret", nil); code != http.StatusOK {
		t.Fatalf("cron with the secret should run, got %d", code)
	}

	// Demo mode: the three seed logins are published and work, and the
	// cron run undoes rule changes made with the public admin login.
	code, out = call("GET", "/api/demo-logins", "", nil)
	if code != http.StatusOK || len(out["logins"].([]any)) != 3 {
		t.Fatalf("demo logins: %d %v", code, out)
	}
	demoEmployee := login("employee@company.com", "Employee@12345")
	admin := login("admin@company.com", "Admin@12345")
	if code, _ := call("GET", "/api/me", demoEmployee, nil); code != http.StatusOK {
		t.Fatalf("demo employee /me: %d", code)
	}
	code, out = call("GET", "/api/admin/rules", admin, nil)
	if code != http.StatusOK {
		t.Fatalf("admin rules: %d %v", code, out)
	}
	countRules := func() int {
		var n int
		if err := app.Pool.QueryRow(context.Background(), "SELECT count(*) FROM rules").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := countRules()
	if _, err := app.Pool.Exec(context.Background(), "DELETE FROM rules"); err != nil {
		t.Fatal(err)
	}
	if code, _ := call("GET", "/api/cron/auto-reject", "cron-test-secret", nil); code != http.StatusOK {
		t.Fatalf("cron: %d", code)
	}
	if after := countRules(); after != before || after != 9 {
		t.Fatalf("rules after demo reset = %d, want %d (9 defaults)", after, before)
	}

	// Rule history: every edit through the API leaves one row with the admin, before and after.
	history := func() []map[string]any {
		t.Helper()
		code, out := call("GET", "/api/admin/rules/history?limit=50", admin, nil)
		if code != http.StatusOK {
			t.Fatalf("rule history: %d %v", code, out)
		}
		var rows []map[string]any
		for _, r := range out["data"].([]any) {
			rows = append(rows, r.(map[string]any))
		}
		return rows
	}
	if rows := history(); len(rows) != 0 {
		t.Fatalf("history after the demo reset has %d rows, want 0", len(rows))
	}
	if code, _ := call("GET", "/api/admin/rules/history", demoEmployee, nil); code != http.StatusForbidden {
		t.Fatalf("employee reading rule history: %d, want 403", code)
	}
	newRule := map[string]any{"request_type": "LEAVE", "grade_id": 1, "action": "AUTO_APPROVE", "active": true,
		"condition": map[string]any{"max_days": 2}}
	var ruleID int64
	if err := app.Pool.QueryRow(context.Background(),
		"SELECT id FROM rules WHERE request_type='LEAVE' AND grade_id=1").Scan(&ruleID); err != nil {
		t.Fatal(err)
	}
	if code, out := call("PUT", fmt.Sprintf("/api/admin/rules/%d", ruleID), admin, newRule); code != http.StatusOK {
		t.Fatalf("update rule: %d %v", code, out)
	}
	// Saving the same rule again changes nothing and writes no row.
	if code, out := call("PUT", fmt.Sprintf("/api/admin/rules/%d", ruleID), admin, newRule); code != http.StatusOK {
		t.Fatalf("repeat update: %d %v", code, out)
	}
	rows := history()
	if len(rows) != 1 || rows[0]["change_type"] != "UPDATED" || rows[0]["changed_by_name"] == "" {
		t.Fatalf("history after one real edit: %v", rows)
	}
	if rows[0]["before"].(map[string]any)["condition"].(map[string]any)["max_days"] != float64(3) ||
		rows[0]["after"].(map[string]any)["condition"].(map[string]any)["max_days"] != float64(2) {
		t.Fatalf("before/after limits wrong: %v", rows[0])
	}
	if code, out := call("DELETE", fmt.Sprintf("/api/admin/rules/%d", ruleID), admin, nil); code != http.StatusOK {
		t.Fatalf("delete rule: %d %v", code, out)
	}
	if code, out := call("POST", "/api/admin/rules", admin, newRule); code != http.StatusCreated {
		t.Fatalf("create rule: %d %v", code, out)
	}
	rows = history()
	if len(rows) != 3 || rows[0]["change_type"] != "CREATED" || rows[1]["change_type"] != "DELETED" || rows[1]["after"] != nil {
		t.Fatalf("history after delete and create: %v", rows)
	}
	if code, _ := call("DELETE", "/api/admin/rules/999999", admin, nil); code == http.StatusOK || len(history()) != 3 {
		t.Fatalf("deleting a missing rule must fail and write no history")
	}
	// Creating a rule for a type and grade that already has one replaces it and is recorded as an update.
	newRule["condition"] = map[string]any{"max_days": 1}
	if code, out := call("POST", "/api/admin/rules", admin, newRule); code != http.StatusCreated {
		t.Fatalf("create over an existing rule: %d %v", code, out)
	}
	if rows = history(); len(rows) != 4 || rows[0]["change_type"] != "UPDATED" || countRules() != 9 {
		t.Fatalf("history after create over existing: %v, rules %d", rows, countRules())
	}

	// Leave counts working days: Friday 2031-05-02 to Monday 2031-05-05.
	workingDays := func(from, to string) int {
		t.Helper()
		code, out := call("GET", "/api/leaves/working-days?from="+from+"&to="+to, demoEmployee, nil)
		if code != http.StatusOK {
			t.Fatalf("working-days %s..%s: %d %v", from, to, code, out)
		}
		return int(out["data"].(map[string]any)["days"].(float64))
	}
	leaveRemaining := func() int {
		t.Helper()
		code, out := call("GET", "/api/balances", demoEmployee, nil)
		if code != http.StatusOK {
			t.Fatalf("balances: %d %v", code, out)
		}
		return int(out["data"].(map[string]any)["leave"].(map[string]any)["remaining"].(float64))
	}
	if got := workingDays("2031-05-02", "2031-05-05"); got != 2 {
		t.Fatalf("Friday to Monday = %d working days, want 2", got)
	}
	if code, _ := call("GET", "/api/leaves/working-days?from=2031-05-05&to=2031-05-02", demoEmployee, nil); code != http.StatusBadRequest {
		t.Fatalf("reversed range should be 400, got %d", code)
	}
	if code, _ := call("POST", "/api/leaves/request", demoEmployee, map[string]string{
		"from_date": "2031-05-03", "to_date": "2031-05-04", "leave_type": "CASUAL", "reason": "weekend",
	}); code != http.StatusBadRequest {
		t.Fatalf("a weekend-only request should be 400, got %d", code)
	}

	if code, out := call("POST", "/api/admin/holidays", admin, map[string]string{
		"date": "2031-05-05", "description": "Test holiday",
	}); code != http.StatusOK && code != http.StatusCreated {
		t.Fatalf("add holiday: %d %v", code, out)
	}
	if got := workingDays("2031-05-02", "2031-05-05"); got != 1 {
		t.Fatalf("with the Monday a holiday = %d working days, want 1", got)
	}

	balanceBefore := leaveRemaining()
	if _, out := call("POST", "/api/leaves/request", demoEmployee, map[string]string{
		"from_date": "2031-05-02", "to_date": "2031-05-05", "leave_type": "CASUAL", "reason": "long weekend",
	}); status(out) != "AUTO_APPROVED" {
		t.Fatalf("one working day should be auto-approved: %v", out)
	}
	var leaveID int64
	var storedDays int
	if err := app.Pool.QueryRow(context.Background(),
		"SELECT id, days FROM leave_requests WHERE from_date = '2031-05-02'").Scan(&leaveID, &storedDays); err != nil {
		t.Fatal(err)
	}
	if storedDays != 1 || leaveRemaining() != balanceBefore-1 {
		t.Fatalf("stored days = %d, balance %d -> %d; want 1 and a drop of 1", storedDays, balanceBefore, leaveRemaining())
	}

	// Removing the holiday later must not change what cancelling gives back.
	if _, err := app.Pool.Exec(context.Background(), "DELETE FROM holidays WHERE holiday_date = '2031-05-05'"); err != nil {
		t.Fatal(err)
	}
	if code, out := call("POST", fmt.Sprintf("/api/leaves/%d/cancel", leaveID), demoEmployee, nil); code != http.StatusOK {
		t.Fatalf("cancel: %d %v", code, out)
	}
	if got := leaveRemaining(); got != balanceBefore {
		t.Fatalf("balance after cancel = %d, want the original %d", got, balanceBefore)
	}
}
