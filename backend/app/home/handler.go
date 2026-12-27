// Package home serves the cards of the Home screen. The role in the token
// decides which cards exist, so a role never receives another role's data.
package home

import (
	"context"
	"log/slog"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

// today is the date in the company's own timezone; $1 is the company.
const today = `(SELECT (now() AT TIME ZONE timezone)::date FROM companies WHERE id = $1)`

const requests = `(
	SELECT 'leave' AS type, id, employee_id, company_id, status::text AS status, created_at, decided_at FROM leave_requests
	UNION ALL SELECT 'expense', id, employee_id, company_id, status::text, created_at, decided_at FROM expense_requests
	UNION ALL SELECT 'discount', id, employee_id, company_id, status::text, created_at, decided_at FROM discount_requests
) r`

// A card is one query. $1 is always the company, $2 the signed-in user when the query needs it.
type card struct {
	name  string
	mine  bool
	query string
}

var (
	everyone = []card{
		{"my_pending", true, `SELECT type, COUNT(*) AS count FROM ` + requests + `
			WHERE company_id = $1 AND employee_id = $2 AND status = 'PENDING' GROUP BY type ORDER BY type`},
		{"holidays", false, `SELECT holiday_date::text AS date, description FROM holidays
			WHERE company_id = $1 AND holiday_date >= ` + today + ` ORDER BY holiday_date LIMIT 3`},
	}
	manager = []card{
		{"team_away", true, `SELECT u.name, l.from_date::text AS from_date, l.to_date::text AS to_date
			FROM leave_requests l JOIN users u ON u.id = l.employee_id
			WHERE l.company_id = $1 AND u.manager_id = $2 AND l.status IN ('APPROVED', 'AUTO_APPROVED')
			AND ` + today + ` BETWEEN l.from_date AND l.to_date ORDER BY u.name`},
		{"inbox", true, `SELECT r.type, COUNT(*) AS count FROM ` + requests + ` JOIN users u ON u.id = r.employee_id
			WHERE r.company_id = $1 AND r.status = 'PENDING' AND (u.manager_id = $2 OR EXISTS (
				SELECT 1 FROM request_escalations e
				WHERE e.request_type::text = upper(r.type) AND e.request_id = r.id AND e.to_approver_id = $2))
			GROUP BY r.type ORDER BY r.type`},
	}
	people = []card{
		{"open_requests", false, `SELECT type, COUNT(*) AS count FROM ` + requests + `
			WHERE company_id = $1 AND status = 'PENDING' GROUP BY type ORDER BY type`},
		{"joiners_leavers", false, `SELECT name, kind, on_date::text AS date FROM (
				SELECT name, 'joiner' AS kind, joined_on AS on_date FROM users WHERE company_id = $1
				UNION ALL SELECT name, 'leaver', exit_on FROM users WHERE company_id = $1
			) p WHERE on_date BETWEEN ` + today + ` - 30 AND ` + today + ` + 30 ORDER BY on_date, name`},
	}
	leadership = []card{
		{"headcount", false, `SELECT
				COUNT(*) FILTER (WHERE status = 'ACTIVE') AS active,
				COUNT(*) FILTER (WHERE exit_on > ` + today + ` - 365 AND exit_on <= ` + today + `) AS left_12_months
			FROM users WHERE company_id = $1`},
		{"turnaround", false, `SELECT COUNT(*) AS decided,
				percentile_cont(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM decided_at - created_at) / 3600)::float8 AS median_hours
			FROM ` + requests + ` WHERE company_id = $1 AND status IN ('APPROVED', 'REJECTED')
			AND decided_at IS NOT NULL AND created_at > now() - interval '365 days'`},
	}
)

func cardsFor(role string) []card {
	out := append([]card{}, everyone...)
	switch role {
	case constants.RoleManager:
		out = append(out, manager...)
	case constants.RoleHR:
		out = append(out, people...)
	case constants.RoleCXO:
		out = append(out, leadership...)
	case constants.RoleAdmin:
		out = append(append(out, people...), leadership...)
	}
	return out
}

// Result is one card: its rows, or a flag that it could not be read.
type Result struct {
	Rows  []map[string]any `json:"rows"`
	Error bool             `json:"error"`
}

// Handler serves GET /api/home.
type Handler struct{ db interfaces.DB }

func NewHandler(db interfaces.DB) *Handler { return &Handler{db: db} }

func (h *Handler) Get(c *gin.Context) {
	company, me := c.GetInt64("company_id"), c.GetInt64("user_id")
	out := map[string]Result{}
	for _, card := range cardsFor(c.GetString("role")) {
		args := []any{company}
		if card.mine {
			args = append(args, me)
		}
		rows, err := h.read(c.Request.Context(), card.query, args)
		if err != nil {
			// One broken card must not blank the whole screen.
			slog.Error("home card", "card", card.name, "error", err)
		}
		out[card.name] = Result{Rows: rows, Error: err != nil}
	}
	response.Success(c, "home fetched", gin.H{"cards": out})
}

func (h *Handler) read(ctx context.Context, query string, args []any) ([]map[string]any, error) {
	rows, err := h.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToMap)
}
