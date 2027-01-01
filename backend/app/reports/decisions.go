package reports

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/response"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"

	"github.com/gin-gonic/gin"
)

// The decision report: every request submitted in a range, how it was decided
// and by which rule. The screen and the CSV export are built from the same rows.

const (
	maxRows      = 5000
	maxRangeDays = 366
	topRules     = 5
)

// Decision is one request in the report.
type Decision struct {
	Type        string     `json:"type"`
	ID          int64      `json:"id"`
	SubmittedAt time.Time  `json:"submitted_at"`
	Employee    string     `json:"employee"`
	Value       float64    `json:"value"` // days, rupees or percent, by type
	Status      string     `json:"status"`
	RuleID      *int64     `json:"rule_id"`
	RuleLimit   *float64   `json:"rule_limit"`
	RuleGrade   *string    `json:"rule_grade"`
	DecidedAt   *time.Time `json:"decided_at"`
	DecidedBy   string     `json:"decided_by"`
}

// RuleVolume is how many requests of the range one rule routed.
type RuleVolume struct {
	Type         string   `json:"type"`
	RuleID       *int64   `json:"rule_id"` // nil: no rule matched
	Limit        *float64 `json:"limit"`
	Grade        *string  `json:"grade"`
	Requests     int      `json:"requests"`
	AutoApproved int      `json:"auto_approved"`
}

// Summary counts leave out cancelled requests, which were never decided.
type Summary struct {
	Requests        int      `json:"requests"`
	AutoApproved    int      `json:"auto_approved"`
	AutoRatePercent float64  `json:"auto_rate_percent"`
	ByPerson        int      `json:"by_person"`
	AutoRejected    int      `json:"auto_rejected"`
	Pending         int      `json:"pending"`
	Cancelled       int      `json:"cancelled"`
	MedianHours     *float64 `json:"median_hours"` // wait of requests a rule did not approve
	Timed           int      `json:"timed"`        // how many of those have a recorded time
	Untimed         int      `json:"untimed"`
}

// Report is the response body.
type Report struct {
	From     string       `json:"from"`
	To       string       `json:"to"`
	Summary  Summary      `json:"summary"`
	TopRules []RuleVolume `json:"top_rules"`
	Rows     []Decision   `json:"rows"` // newest first
}

// Summarise counts the rows. It is pure, so the numbers can be checked by hand.
func Summarise(rows []Decision) (Summary, []RuleVolume) {
	var s Summary
	var waits []float64
	type key struct {
		kind string
		rule int64
	}
	volumes := map[key]*RuleVolume{}
	order := []*RuleVolume{}
	for _, r := range rows {
		if r.Status == constants.StatusCancelled {
			s.Cancelled++
			continue
		}
		s.Requests++
		k := key{kind: r.Type}
		if r.RuleID != nil {
			k.rule = *r.RuleID
		}
		v := volumes[k]
		if v == nil { // rows are newest first, so the limit shown is the latest one used
			v = &RuleVolume{Type: r.Type, RuleID: r.RuleID, Limit: r.RuleLimit, Grade: r.RuleGrade}
			volumes[k] = v
			order = append(order, v)
		}
		v.Requests++

		switch r.Status {
		case constants.StatusAutoApproved:
			s.AutoApproved++
			v.AutoApproved++
			continue
		case constants.StatusApproved, constants.StatusRejected:
			s.ByPerson++
		case constants.StatusAutoRejected:
			s.AutoRejected++
		default:
			s.Pending++
			continue
		}
		if r.DecidedAt == nil {
			s.Untimed++
		} else {
			waits = append(waits, r.DecidedAt.Sub(r.SubmittedAt).Hours())
		}
	}
	if s.Requests > 0 {
		s.AutoRatePercent = float64(int(float64(s.AutoApproved)/float64(s.Requests)*1000+0.5)) / 10
	}
	s.Timed = len(waits)
	if n := len(waits); n > 0 {
		slices.Sort(waits)
		m := (waits[(n-1)/2] + waits[n/2]) / 2
		s.MedianHours = &m
	}
	slices.SortStableFunc(order, func(a, b *RuleVolume) int { return b.Requests - a.Requests })
	top := []RuleVolume{}
	for _, v := range order[:min(topRules, len(order))] {
		top = append(top, *v)
	}
	return s, top
}

// cell stops a spreadsheet from running a value as a formula.
func cell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// CSV writes the rows of a report.
func CSV(rows []Decision) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"type", "id", "submitted_at_utc", "employee", "value", "status", "rule_id", "rule_limit", "decided_at_utc", "decided_by", "hours_to_decision"})
	number := func(f *float64) string {
		if f == nil {
			return ""
		}
		return strconv.FormatFloat(*f, 'f', -1, 64)
	}
	for _, r := range rows {
		rule, decided, hours := "", "", ""
		if r.RuleID != nil {
			rule = strconv.FormatInt(*r.RuleID, 10)
		}
		if r.DecidedAt != nil {
			decided = r.DecidedAt.UTC().Format(time.RFC3339)
			hours = strconv.FormatFloat(r.DecidedAt.Sub(r.SubmittedAt).Hours(), 'f', 2, 64)
		}
		_ = w.Write([]string{r.Type, strconv.FormatInt(r.ID, 10), r.SubmittedAt.UTC().Format(time.RFC3339), cell(r.Employee),
			number(&r.Value), r.Status, rule, number(r.RuleLimit), decided, cell(r.DecidedBy), hours})
	}
	w.Flush()
	return b.String()
}

// reportRange reads from and to (YYYY-MM-DD, both included). The default is the
// last 30 days up to today.
func reportRange(from, to string, today time.Time) (string, string, error) {
	end := today
	if to != "" {
		t, err := time.Parse(time.DateOnly, to)
		if err != nil {
			return "", "", fmt.Errorf("to must be a date like 2026-12-31")
		}
		end = t
	}
	start := end.AddDate(0, 0, -29)
	if from != "" {
		t, err := time.Parse(time.DateOnly, from)
		if err != nil {
			return "", "", fmt.Errorf("from must be a date like 2026-12-01")
		}
		start = t
	}
	first, last := start.Format(time.DateOnly), end.Format(time.DateOnly)
	if first > last {
		return "", "", fmt.Errorf("from must not be after to")
	}
	if start.AddDate(0, 0, maxRangeDays).Format(time.DateOnly) <= last {
		return "", "", fmt.Errorf("choose a range of at most %d days", maxRangeDays)
	}
	return first, last, nil
}

// One SELECT per request table; only the table and the value column differ.
var decisionsQuery = func() string {
	parts := []string{}
	for _, t := range [][3]string{
		{"LEAVE", "leave_requests", "days"},
		{"EXPENSE", "expense_requests", "amount"},
		{"DISCOUNT", "discount_requests", "discount_percentage"},
	} {
		parts = append(parts, fmt.Sprintf(`
		SELECT '%s' AS type, r.id, r.created_at, e.name, r.%s::float8, r.status::text, r.rule_id, r.rule_limit::float8, g.name,
			r.decided_at, CASE r.status::text WHEN 'AUTO_APPROVED' THEN 'rule' WHEN 'AUTO_REJECTED' THEN 'system'
				WHEN 'APPROVED' THEN COALESCE(a.name, '') WHEN 'REJECTED' THEN COALESCE(a.name, '') ELSE '' END
		FROM %s r
		JOIN companies c ON c.id = r.company_id
		JOIN users e ON e.id = r.employee_id
		LEFT JOIN users a ON a.id = r.approved_by_id AND a.company_id = r.company_id
		LEFT JOIN rules ru ON ru.id = r.rule_id AND ru.company_id = r.company_id
		LEFT JOIN grades g ON g.id = ru.grade_id
		WHERE r.company_id = $1 AND (r.created_at AT TIME ZONE 'UTC' AT TIME ZONE c.timezone)::date BETWEEN $2::date AND $3::date`,
			t[0], t[2], t[1]))
	}
	return strings.Join(parts, "\n\t\tUNION ALL") + fmt.Sprintf("\n\t\tORDER BY 3 DESC, 2 DESC LIMIT %d", maxRows+1)
}()

// DecisionsHandler serves the report.
type DecisionsHandler struct{ db interfaces.DB }

// NewDecisionsHandler builds the handler.
func NewDecisionsHandler(db interfaces.DB) *DecisionsHandler { return &DecisionsHandler{db: db} }

func (h *DecisionsHandler) rows(ctx context.Context, from, to string) ([]Decision, error) {
	rows, err := h.db.Query(ctx, decisionsQuery, utils.CompanyFrom(ctx), from, to)
	if err != nil {
		return nil, utils.MapPgError(err)
	}
	defer rows.Close()
	out := []Decision{}
	for rows.Next() {
		var d Decision
		if err := rows.Scan(&d.Type, &d.ID, &d.SubmittedAt, &d.Employee, &d.Value, &d.Status, &d.RuleID, &d.RuleLimit, &d.RuleGrade, &d.DecidedAt, &d.DecidedBy); err != nil {
			return nil, utils.MapPgError(err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, utils.MapPgError(err)
	}
	return out, nil
}

// Get answers GET /api/admin/reports/decisions?from=&to=&format=csv for admins.
func (h *DecisionsHandler) Get(c *gin.Context) {
	if c.GetString("role") != constants.RoleAdmin {
		handleReportError(c, apperrors.ErrAdminOnly)
		return
	}
	// The rows are dated in the company's timezone, so the default range ends on its today, not the server's.
	var today time.Time
	if err := h.db.QueryRow(c.Request.Context(), `SELECT (now() AT TIME ZONE timezone)::date FROM companies WHERE id = $1`,
		utils.CompanyFrom(c.Request.Context())).Scan(&today); err != nil {
		handleReportError(c, utils.MapPgError(err))
		return
	}
	from, to, err := reportRange(c.Query("from"), c.Query("to"), today)
	if err != nil {
		response.Error(c, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	rows, err := h.rows(c.Request.Context(), from, to)
	if err != nil {
		handleReportError(c, err)
		return
	}
	if len(rows) > maxRows { // never show or export a silently cut list
		response.Error(c, http.StatusUnprocessableEntity, fmt.Sprintf("more than %d requests in this range, choose a shorter one", maxRows), nil)
		return
	}
	if c.Query("format") == "csv" {
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="decisions_%s_to_%s.csv"`, from, to))
		c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(CSV(rows)))
		return
	}
	summary, top := Summarise(rows)
	response.Success(c, "decision report fetched", Report{From: from, To: to, Summary: summary, TopRules: top, Rows: rows})
}
