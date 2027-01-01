package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/config"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

// The decision report against a real database: a company of its own, rows with
// known times, and the numbers a hand count gives.
func TestDecisionReport(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	cfg, err := config.FromEnv(func(k string) string {
		return map[string]string{"DATABASE_URL": dbURL, "JWT_SECRET": "integration-test-secret-0123456789abcdef",
			"GIN_MODE": "test", "COOKIE_SECURE": "false", "CRON_SECRET": "cron-test-secret"}[k]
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
	get := func(path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		return rec
	}

	stamp := time.Now().UnixNano()
	company := id(`INSERT INTO companies (name, slug) VALUES ('Report', $1) RETURNING id`, fmt.Sprintf("rep-%d", stamp))
	grade := id(`INSERT INTO grades (name, annual_leave_limit, annual_expense_limit, discount_limit_percent, company_id)
		VALUES ('G', 30, 20000, 20, $1) RETURNING id`, company)
	hash, err := utils.HashPassword("Passw0rd!x")
	if err != nil {
		t.Fatal(err)
	}
	token := func(role string) (int64, string) {
		email := fmt.Sprintf("%s-%d@rep.example", strings.ToLower(role), stamp)
		user := id(`INSERT INTO users (name, email, password_hash, grade_id, role, company_id)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, role, email, hash, grade, role, company)
		req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":"Passw0rd!x"}`, email)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		var out struct {
			Data struct{ Token string }
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Data.Token == "" {
			t.Fatalf("login %s: %d %s", role, rec.Code, rec.Body)
		}
		return user, out.Data.Token
	}
	admin, adminT := token("ADMIN")
	emp, empT := token("EMPLOYEE")

	rule := id(`INSERT INTO rules (request_type, condition, action, grade_id, company_id)
		VALUES ('EXPENSE', '{"max_amount": 5000}', 'AUTO_APPROVE', $1, $2) RETURNING id`, grade, company)
	t.Cleanup(func() { // TestMainFlow counts the rules of every company
		_, _ = app.Pool.Exec(ctx, `DELETE FROM rules WHERE id = $1`, rule)
	})
	expense := func(amount int, status, filed string) int64 {
		return id(`INSERT INTO expense_requests (employee_id, amount, category, reason, status, rule_id, rule_limit, company_id, created_at)
			VALUES ($1, $2, 'TRAVEL', 'visit', $3, $4, 5000, $5, $6::timestamp) RETURNING id`, emp, amount, status, rule, company, filed)
	}
	expense(100, "AUTO_APPROVED", "2026-11-02 10:00")
	byHand := expense(9000, "PENDING", "2026-11-03 10:00")
	expense(9100, "PENDING", "2026-11-04 10:00")
	expense(200, "AUTO_APPROVED", "2026-11-30 20:00") // already 1 December in India
	if _, err := app.Pool.Exec(ctx, `UPDATE expense_requests SET status = 'APPROVED', approved_by_id = $1 WHERE id = $2`, admin, byHand); err != nil {
		t.Fatal(err)
	}
	if n := id(`SELECT count(*) FROM expense_requests WHERE id = $1 AND decided_at IS NOT NULL`, byHand); n != 1 {
		t.Fatal("a decision must record its time")
	}

	path := "/api/admin/reports/decisions?from=2026-11-01&to=2026-11-30"
	if rec := get(path, empT); rec.Code != http.StatusForbidden {
		t.Fatalf("employee: %d", rec.Code)
	}
	rec := get(path, adminT)
	var out struct {
		Data struct {
			Summary struct {
				Requests     int     `json:"requests"`
				AutoApproved int     `json:"auto_approved"`
				ByPerson     int     `json:"by_person"`
				Pending      int     `json:"pending"`
				Rate         float64 `json:"auto_rate_percent"`
				Timed        int     `json:"timed"`
			}
			TopRules []struct {
				Requests int     `json:"requests"`
				Grade    *string `json:"grade"`
			} `json:"top_rules"`
			Rows []struct {
				DecidedBy string `json:"decided_by"`
			}
		}
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("report: %d %s", rec.Code, rec.Body)
	}
	s := out.Data.Summary
	if s.Requests != 3 || s.AutoApproved != 1 || s.ByPerson != 1 || s.Pending != 1 || s.Rate != 33.3 || s.Timed != 1 {
		t.Fatalf("summary: %+v", s)
	}
	if len(out.Data.Rows) != 3 || out.Data.Rows[1].DecidedBy != "ADMIN" || out.Data.TopRules[0].Requests != 3 || *out.Data.TopRules[0].Grade != "G" {
		t.Fatalf("rows and rules: %s", rec.Body)
	}

	// Without dates the range ends on the company's today. At any moment at least one of these two
	// zones, 26 hours apart, is on another date than the server.
	for _, zone := range []string{"Pacific/Kiritimati", "Etc/GMT+12"} {
		if _, err := app.Pool.Exec(ctx, `UPDATE companies SET timezone = $1 WHERE id = $2`, zone, company); err != nil {
			t.Fatal(err)
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(`"to":%q`, time.Now().In(loc).Format(time.DateOnly))
		if rec := get("/api/admin/reports/decisions", adminT); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("default range in %s: want %s in %.200s", zone, want, rec.Body)
		}
	}
	if _, err := app.Pool.Exec(ctx, `UPDATE companies SET timezone = 'Asia/Kolkata' WHERE id = $1`, company); err != nil {
		t.Fatal(err)
	}

	csv := get(path+"&format=csv", adminT)
	if csv.Code != http.StatusOK || strings.Count(csv.Body.String(), "\n") != 4 || !strings.Contains(csv.Header().Get("Content-Disposition"), "decisions_2026-11-01_to_2026-11-30.csv") {
		t.Fatalf("csv: %d %s", csv.Code, csv.Body)
	}
	if rec := get("/api/admin/reports/decisions?from=2026-12-02&to=2026-12-01", adminT); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a backwards range: %d", rec.Code)
	}
}
