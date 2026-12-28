package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/ankita-advitot/rule_based_approval_engine/config"
	"github.com/ankita-advitot/rule_based_approval_engine/database"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
	"github.com/ankita-advitot/rule_based_approval_engine/seed"
)

// TestDemoData runs the nightly demo rebuild twice: the manager's Home cards
// must have rows, and a second run must not move a balance again.
func TestDemoData(t *testing.T) {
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
	// Other tests count the demo accounts' requests, so leave none behind.
	t.Cleanup(func() {
		if err := seed.ClearDemoRequests(ctx, database.DB); err != nil {
			t.Error(err)
		}
		if _, err := app.Pool.Exec(ctx, "DELETE FROM holidays WHERE company_id = (SELECT id FROM companies WHERE slug = 'default')"); err != nil {
			t.Error(err)
		}
		app.Pool.Close()
	})

	balances := func() (total float64) {
		t.Helper()
		if err := app.Pool.QueryRow(ctx, `SELECT COALESCE(SUM(l.remaining_count + e.remaining_amount), 0)
			FROM users u JOIN leaves l ON l.user_id = u.id JOIN expense e ON e.user_id = u.id
			WHERE u.email IN ('employee@company.com', 'manager@company.com')`).Scan(&total); err != nil {
			t.Fatal(err)
		}
		return total
	}
	if err := seed.ResetDemoData(ctx, database.DB); err != nil {
		t.Fatal(err)
	}
	first := balances()
	if err := seed.ResetDemoData(ctx, database.DB); err != nil {
		t.Fatal(err)
	}
	if again := balances(); again != first {
		t.Fatalf("balances moved on the second run: %v then %v", first, again)
	}

	var manager, company int64
	if err := app.Pool.QueryRow(ctx, "SELECT id, company_id FROM users WHERE email = 'manager@company.com'").Scan(&manager, &company); err != nil {
		t.Fatal(err)
	}
	token, err := utils.GenerateToken(manager, "MANAGER", company)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/home", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	app.Router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Data struct {
			Cards map[string]struct {
				Rows []map[string]any `json:"rows"`
			} `json:"cards"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"my_pending", "holidays", "inbox", "team_away"} {
		if len(out.Data.Cards[name].Rows) == 0 {
			t.Errorf("card %s is empty", name)
		}
	}
}
