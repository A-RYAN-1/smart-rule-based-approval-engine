package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/config"
)

// The ledger entries of a person must add up to their balance, and a balance
// change made by a request must name it.
func TestLeaveLedger(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	cfg, err := config.FromEnv(func(k string) string {
		return map[string]string{
			"DATABASE_URL": dbURL, "JWT_SECRET": "integration-test-secret-0123456789abcdef",
			"GIN_MODE": "test", "COOKIE_SECURE": "false",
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
	email := "ledger-" + time.Now().Format("150405.000000") + "@example.com"
	email = string(bytes.ReplaceAll([]byte(email), []byte(".0"), []byte("-0")))
	if code, out := call("POST", "/api/auth/register", "", map[string]string{"name": "Ledger", "email": email, "password": "Employee@123"}); code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, out)
	}
	_, out := call("POST", "/api/auth/login", "", map[string]string{"email": email, "password": "Employee@123"})
	token := out["data"].(map[string]any)["token"].(string)

	ledger := func() []any {
		t.Helper()
		code, out := call("GET", "/api/balances/leave-ledger", token, nil)
		if code != http.StatusOK {
			t.Fatalf("ledger: %d %v", code, out)
		}
		return out["data"].([]any)
	}
	first := ledger()
	if len(first) != 1 || first[0].(map[string]any)["kind"] != "ALLOCATION" {
		t.Fatalf("a new account has one allocation: %v", first)
	}
	start := first[0].(map[string]any)["balance_after"].(float64)

	// A change tied to a request: written the way approval does it, balance first.
	var userID, requestID int64
	if err := app.Pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	tx, err := app.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE leaves SET remaining_count = remaining_count - 2 WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO leave_requests (employee_id, company_id, from_date, to_date, days, reason, leave_type, status)
		SELECT id, company_id, CURRENT_DATE + 30, CURRENT_DATE + 31, 2, 'trip', 'EARN', 'APPROVED' FROM users WHERE id = $1 RETURNING id`, userID).Scan(&requestID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// A change with no request, and one that changes nothing.
	for _, change := range []int{1, 0} {
		if _, err := app.Pool.Exec(ctx, `UPDATE leaves SET remaining_count = remaining_count + $2 WHERE user_id = $1`, userID, change); err != nil {
			t.Fatal(err)
		}
	}

	got := ledger()
	if len(got) != 3 {
		t.Fatalf("want 3 entries, got %v", got)
	}
	taken := got[1].(map[string]any)
	if taken["kind"] != "TAKEN" || taken["delta"].(float64) != -2 || taken["leave_request_id"].(float64) != float64(requestID) {
		t.Fatalf("taken entry: %v", taken)
	}
	last := got[0].(map[string]any)
	if last["kind"] != "RETURNED" || last["leave_request_id"] != nil || last["balance_after"].(float64) != start-1 {
		t.Fatalf("returned entry: %v", last)
	}
	sum := 0.0
	for _, e := range got {
		sum += e.(map[string]any)["delta"].(float64)
	}
	if sum != start-1 {
		t.Fatalf("entries add to %v, balance %v", sum, start-1)
	}
	if code, _ := call("GET", "/api/balances/leave-ledger", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", code)
	}
}
