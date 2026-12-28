package seed

import (
	"context"
	"log"
	"strings"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
)

// Two colleagues who cannot sign in, so the joiners and leavers card has names.
const (
	joinerEmail = "priya.nair@demo.invalid"
	leaverEmail = "rahul.verma@demo.invalid"
)

// demoReasons marks the rows this file writes. Only rows of the demo accounts
// that carry one of these are ever removed; anything a visitor files stays.
var demoReasons = []string{
	"Family wedding in Nagpur", "Feeling unwell", "Client visit to Pune",
	"Team lunch", "Home office chair", "Conference ticket", "Partner offer for a family member",
}

const colleagues = `
INSERT INTO users (name, email, password_hash, grade_id, role, manager_id, company_id, joined_on, exit_on)
SELECT p.name, p.email, '!', m.grade_id, 'EMPLOYEE', m.id, m.company_id, CURRENT_DATE - p.joined, CURRENT_DATE + p.leaves
FROM (VALUES ('Priya Nair', $1::text, 6, NULL::int), ('Rahul Verma', $2::text, 500, 12)) AS p(name, email, joined, leaves)
JOIN users m ON m.email = $3
ON CONFLICT (email) DO UPDATE SET joined_on = EXCLUDED.joined_on, exit_on = EXCLUDED.exit_on`

// The next occurrence of each fixed-date holiday.
const demoHolidays = `
INSERT INTO holidays (holiday_date, description, created_by, company_id)
SELECT make_date(y, h.month, h.day), h.name, a.id, a.company_id
FROM (VALUES (1, 1, 'New Year'), (1, 26, 'Republic Day'), (5, 1, 'Maharashtra Day'),
             (8, 15, 'Independence Day'), (10, 2, 'Gandhi Jayanti'), (12, 25, 'Christmas')) AS h(month, day, name)
CROSS JOIN (VALUES (EXTRACT(YEAR FROM CURRENT_DATE)::int), (EXTRACT(YEAR FROM CURRENT_DATE)::int + 1)) AS years(y)
JOIN users a ON a.email = $1
WHERE make_date(y, h.month, h.day) >= CURRENT_DATE
ON CONFLICT (company_id, holiday_date) DO NOTHING`

// Dates are relative to today, so the Home cards never go stale. $1 is the
// employee's email, $2 the manager's. Columns: who, first and last day from
// today, reason, status, hours since it was filed.
const demoLeaves = `
INSERT INTO leave_requests (employee_id, company_id, from_date, to_date, reason, leave_type, days, status,
	approved_by_id, approval_comment, rule_id, rule_limit, created_at, decided_at)
SELECT u.id, u.company_id, CURRENT_DATE + l.first, CURRENT_DATE + l.last, l.reason, l.type, l.last - l.first + 1, l.status::leave_status,
	CASE WHEN l.status = 'APPROVED' THEN u.manager_id END,
	CASE WHEN l.status = 'APPROVED' THEN 'Get well soon' END,
	r.id, (r.condition->>'max_days')::numeric,
	LOCALTIMESTAMP - make_interval(hours => l.ago),
	CASE WHEN l.status = 'APPROVED' THEN LOCALTIMESTAMP - make_interval(hours => l.ago - 3) END
FROM (VALUES
	($1::text, 14, 18, 'Family wedding in Nagpur', 'CASUAL', 'PENDING', 2),
	($1::text, -1, 1, 'Feeling unwell', 'SICK', 'APPROVED', 30)
) AS l(email, first, last, reason, type, status, ago)
JOIN users u ON u.email = l.email AND l.email <> $2::text
LEFT JOIN rules r ON r.company_id = u.company_id AND r.grade_id = u.grade_id AND r.request_type = 'LEAVE'`

const demoExpenses = `
INSERT INTO expense_requests (employee_id, company_id, amount, category, reason, status,
	approved_by_id, approval_comment, rule_id, rule_limit, created_at, decided_at)
SELECT u.id, u.company_id, e.amount, e.category, e.reason, e.status::expense_status,
	CASE WHEN e.status = 'REJECTED' THEN u.manager_id END,
	CASE WHEN e.status = 'REJECTED' THEN 'Please attach the invoice' END,
	r.id, (r.condition->>'max_amount')::numeric,
	LOCALTIMESTAMP - make_interval(hours => e.ago),
	CASE e.status WHEN 'REJECTED' THEN LOCALTIMESTAMP - make_interval(hours => e.ago - 5)
	              WHEN 'AUTO_APPROVED' THEN LOCALTIMESTAMP - make_interval(hours => e.ago) END
FROM (VALUES
	($1::text, 7800, 'Travel', 'Client visit to Pune', 'PENDING', 4),
	($1::text, 1800, 'Food', 'Team lunch', 'AUTO_APPROVED', 50),
	($1::text, 6200, 'Equipment', 'Home office chair', 'REJECTED', 72),
	($2::text, 12500, 'Training', 'Conference ticket', 'PENDING', 6)
) AS e(email, amount, category, reason, status, ago)
JOIN users u ON u.email = e.email
LEFT JOIN rules r ON r.company_id = u.company_id AND r.grade_id = u.grade_id AND r.request_type = 'EXPENSE'`

const demoDiscounts = `
INSERT INTO discount_requests (employee_id, company_id, discount_percentage, reason, status, rule_id, rule_limit, created_at)
SELECT u.id, u.company_id, 15, 'Partner offer for a family member', 'PENDING', r.id, (r.condition->>'max_percent')::numeric,
	LOCALTIMESTAMP - make_interval(hours => 8)
FROM users u
LEFT JOIN rules r ON r.company_id = u.company_id AND r.grade_id = u.grade_id AND r.request_type = 'DISCOUNT'
WHERE u.email = $1`

// Approved rows move a balance, as they do when the app decides them: $1 is the
// accounts, $2 the reasons, and sign is + to give back or - to take.
func moveBalances(sign string) []string {
	const rows = ` AS total FROM %TABLE% q JOIN users u ON u.id = q.employee_id
		WHERE u.email = ANY($1) AND q.reason = ANY($2) AND q.status::text IN ('APPROVED', 'AUTO_APPROVED')
		GROUP BY q.employee_id`
	from := func(table string) string { return strings.Replace(rows, "%TABLE%", table, 1) }
	return []string{
		`UPDATE leaves b SET remaining_count = remaining_count ` + sign + ` s.total::int FROM (SELECT q.employee_id, SUM(q.days)` +
			from("leave_requests") + `) s WHERE b.user_id = s.employee_id`,
		`UPDATE expense b SET remaining_amount = remaining_amount ` + sign + ` s.total FROM (SELECT q.employee_id, SUM(q.amount)` +
			from("expense_requests") + `) s WHERE b.user_id = s.employee_id`,
	}
}

var demoAccounts = []string{constants.EmployeeEmail, constants.ManagerEmail}

// ClearDemoRequests removes the requests this file wrote and returns their balance.
func ClearDemoRequests(ctx context.Context, db interfaces.DB) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := clearDemo(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func clearDemo(ctx context.Context, tx interfaces.Tx) error {
	for _, sql := range moveBalances("+") {
		if _, err := tx.Exec(ctx, sql, demoAccounts, demoReasons); err != nil {
			return err
		}
	}
	for _, kind := range []string{"leave", "expense", "discount"} {
		table := kind + "_requests"
		mine := `(SELECT q.id FROM ` + table + ` q JOIN users u ON u.id = q.employee_id WHERE u.email = ANY($1) AND q.reason = ANY($2))`
		if _, err := tx.Exec(ctx, `DELETE FROM request_escalations WHERE request_type = '`+strings.ToUpper(kind)+`' AND request_id IN `+mine,
			demoAccounts, demoReasons); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE id IN `+mine, demoAccounts, demoReasons); err != nil {
			return err
		}
	}
	return nil
}

// ResetDemoData rebuilds what the Home screen shows in the demo. It does
// nothing unless both the demo employee and the demo manager exist.
func ResetDemoData(ctx context.Context, db interfaces.DB) error {
	for _, email := range demoAccounts {
		if id, err := userID(ctx, db, email); err != nil || id == 0 {
			return err
		}
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := clearDemo(ctx, tx); err != nil {
		return err
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{colleagues, []any{joinerEmail, leaverEmail, constants.ManagerEmail}},
		{demoHolidays, []any{constants.AdminEmail}},
		{demoLeaves, []any{constants.EmployeeEmail, constants.ManagerEmail}},
		{demoExpenses, []any{constants.EmployeeEmail, constants.ManagerEmail}},
		{demoDiscounts, []any{constants.EmployeeEmail}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			return err
		}
	}
	for _, sql := range moveBalances("-") {
		if _, err := tx.Exec(ctx, sql, demoAccounts, demoReasons); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.Println("seed: demo data rebuilt around today")
	return nil
}
