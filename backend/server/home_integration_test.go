package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/config"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

// TestHomeCards builds its own company with rows that can be counted by hand,
// then reads /api/home as each role.
func TestHomeCards(t *testing.T) {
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

	id := func(sql string, args ...any) int64 {
		t.Helper()
		var v int64
		if err := app.Pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return v
	}
	slug := fmt.Sprintf("home-%d", time.Now().UnixNano())
	company := id(`INSERT INTO companies (name, slug) VALUES ('Home Co', $1) RETURNING id`, slug)
	grade := id(`INSERT INTO grades (name, annual_leave_limit, annual_expense_limit, discount_limit_percent, company_id)
		VALUES ('G', 30, 20000, 20, $1) RETURNING id`, company)
	user := func(name, role string, manager *int64, joinedDaysAgo int) int64 {
		return id(`INSERT INTO users (name, email, password_hash, grade_id, role, company_id, manager_id, joined_on)
			VALUES ($1::text, $1::text || '@' || $2::text, 'x', $3, $4, $5, $6, CURRENT_DATE - $7::int) RETURNING id`,
			name, slug, grade, role, company, manager, joinedDaysAgo)
	}
	boss := user("Boss", "MANAGER", nil, 400)
	ann := user("Ann", "EMPLOYEE", &boss, 400)
	newbie := user("Newbie", "EMPLOYEE", nil, 5)
	hr := user("Hr", "HR", nil, 400)
	cxo := user("Cxo", "CXO", nil, 400)

	leave := func(who int64, fromDays, toDays int, status string) {
		id(`INSERT INTO leave_requests (employee_id, company_id, from_date, to_date, reason, leave_type, days, status)
			VALUES ($1, $2, CURRENT_DATE + $3::int, CURRENT_DATE + $4::int, 'x', 'CASUAL', 1, $5) RETURNING id`,
			who, company, fromDays, toDays, status)
	}
	leave(ann, -2, 2, "APPROVED")    // Ann is away today
	leave(ann, 40, 41, "PENDING")    // in Boss's inbox
	leave(newbie, 50, 51, "PENDING") // not Boss's report
	id(`INSERT INTO holidays (holiday_date, description, created_by, company_id)
		VALUES (CURRENT_DATE + 10, 'Soon', $1, $2) RETURNING id`, hr, company)

	cards := func(who int64, role string) map[string]any {
		t.Helper()
		token, err := utils.GenerateToken(who, role, company)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("GET", "/api/home", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", role, rec.Code, rec.Body)
		}
		var out struct {
			Data struct {
				Cards map[string]any `json:"cards"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Data.Cards
	}
	check := func(role string, got map[string]any, names ...string) {
		t.Helper()
		var have []string
		for name, c := range got {
			have = append(have, name)
			if c.(map[string]any)["error"].(bool) {
				t.Fatalf("%s: card %s failed", role, name)
			}
		}
		slices.Sort(have)
		slices.Sort(names)
		if !slices.Equal(have, names) {
			t.Fatalf("%s cards = %v, want %v", role, have, names)
		}
	}
	rows := func(c map[string]any, name string) string {
		b, _ := json.Marshal(c[name].(map[string]any)["rows"])
		return string(b)
	}

	e := cards(ann, "EMPLOYEE")
	check("employee", e, "my_pending", "holidays")
	if got := rows(e, "my_pending"); got != `[{"count":1,"type":"leave"}]` {
		t.Fatalf("my_pending = %s", got)
	}
	if !strings.Contains(rows(e, "holidays"), `"Soon"`) {
		t.Fatalf("holidays = %s", rows(e, "holidays"))
	}

	m := cards(boss, "MANAGER")
	check("manager", m, "my_pending", "holidays", "team_away", "inbox")
	if got := rows(m, "inbox"); got != `[{"count":1,"type":"leave"}]` {
		t.Fatalf("inbox = %s", got)
	}
	if got := rows(m, "team_away"); !strings.Contains(got, `"Ann"`) || strings.Contains(got, "Newbie") {
		t.Fatalf("team_away = %s", got)
	}

	h := cards(hr, "HR")
	check("hr", h, "my_pending", "holidays", "open_requests", "joiners_leavers")
	if got := rows(h, "open_requests"); got != `[{"count":2,"type":"leave"}]` {
		t.Fatalf("open_requests = %s", got)
	}
	if got := rows(h, "joiners_leavers"); !strings.Contains(got, "Newbie") || strings.Contains(got, "Ann") {
		t.Fatalf("joiners_leavers = %s", got)
	}

	x := cards(cxo, "CXO")
	check("cxo", x, "my_pending", "holidays", "headcount", "turnaround")
	if got := rows(x, "headcount"); got != `[{"active":5,"left_12_months":0}]` {
		t.Fatalf("headcount = %s", got)
	}
}
