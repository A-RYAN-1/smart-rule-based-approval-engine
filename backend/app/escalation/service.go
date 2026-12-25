// Package escalation moves a request nobody has decided to the next approver up
// the reporting tree. The first approver can still decide it.
package escalation

import (
	"context"
	"fmt"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

const (
	// DefaultDays applies to a company that has not set its own limit.
	DefaultDays = 3
	// MaxDays is one less than the day on which the system rejects a request.
	MaxDays = 6
)

// tables holds the request table of each type. Names are constants, never input.
var tables = map[string]string{
	"LEAVE":    "leave_requests",
	"EXPENSE":  "expense_requests",
	"DISCOUNT": "discount_requests",
}

// Limits is the number of working days per request type; 0 means never escalate.
type Limits map[string]int

type Service struct {
	db       interfaces.DB
	holidays interfaces.HolidayRepository
}

func NewService(db interfaces.DB, holidays interfaces.HolidayRepository) *Service {
	return &Service{db: db, holidays: holidays}
}

// Limits returns the caller's company's limits, with the default for a type it has not set.
func (s *Service) Limits(ctx context.Context) (Limits, error) {
	limits := Limits{}
	for t := range tables {
		limits[t] = DefaultDays
	}
	rows, err := s.db.Query(ctx, "SELECT request_type::text, working_days FROM escalation_limits WHERE company_id=$1", utils.CompanyFrom(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		var days int
		if err := rows.Scan(&t, &days); err != nil {
			return nil, err
		}
		limits[t] = days
	}
	return limits, rows.Err()
}

// Valid says whether every request type has a limit in range, and nothing else is set.
func (l Limits) Valid() bool {
	for t := range tables {
		if days, ok := l[t]; !ok || days < 0 || days > MaxDays {
			return false
		}
	}
	return len(l) == len(tables)
}

// SetLimits saves all three limits together.
func (s *Service) SetLimits(ctx context.Context, l Limits) error {
	_, err := s.db.Exec(ctx, `INSERT INTO escalation_limits (company_id, request_type, working_days)
		VALUES ($1, 'LEAVE', $2), ($1, 'EXPENSE', $3), ($1, 'DISCOUNT', $4)
		ON CONFLICT (company_id, request_type) DO UPDATE SET working_days = EXCLUDED.working_days`,
		utils.CompanyFrom(ctx), l["LEAVE"], l["EXPENSE"], l["DISCOUNT"])
	return err
}

// Run escalates every stale request of every company, as of now. Running it again changes nothing.
func (s *Service) Run(ctx context.Context, now time.Time) error {
	companies, err := s.ids(ctx, "SELECT id FROM companies ORDER BY id")
	if err != nil {
		return err
	}
	for _, id := range companies {
		company := utils.WithCompany(ctx, id)
		limits, err := s.Limits(company)
		if err != nil {
			return err
		}
		for requestType, days := range limits {
			if days == 0 {
				continue
			}
			if err := s.escalateType(company, requestType, days, now); err != nil {
				return fmt.Errorf("escalate %s of company %d: %w", requestType, id, err)
			}
		}
	}
	return nil
}

func (s *Service) escalateType(ctx context.Context, requestType string, days int, now time.Time) error {
	rows, err := s.db.Query(ctx, `SELECT r.id, r.created_at FROM `+tables[requestType]+` r
		WHERE r.status='PENDING' AND r.company_id=$1 AND NOT EXISTS (
			SELECT 1 FROM request_escalations e WHERE e.request_type=$2 AND e.request_id=r.id)
		ORDER BY r.id`, utils.CompanyFrom(ctx), requestType)
	if err != nil {
		return err
	}
	filed := map[int64]time.Time{}
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return err
		}
		filed[id] = at
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for id, at := range filed {
		// Counted like the automatic rejection: the day it was filed is day 1.
		var holidayErr error
		waited := utils.CountWorkingDays(at, now, func(d time.Time) bool {
			holiday, err := s.holidays.IsHoliday(ctx, d)
			if err != nil {
				holidayErr = err
			}
			return holiday
		})
		if holidayErr != nil {
			return holidayErr
		}
		if waited < days {
			continue
		}
		if _, err := s.db.Exec(ctx, escalateQuery(requestType), requestType, id, utils.CompanyFrom(ctx), days, now); err != nil {
			return err
		}
	}
	return nil
}

// escalateQuery walks up from the requester's manager to the first active person
// above who may decide the request: a manager for an employee, otherwise an admin
// (the same rule as utils.ValidateApproverRole). It writes nothing when the request
// was decided in the meantime or was escalated before.
func escalateQuery(requestType string) string {
	return `WITH RECURSIVE request AS (
		SELECT r.id, u.role::text AS requester_role, u.manager_id
		FROM ` + tables[requestType] + ` r JOIN users u ON u.id = r.employee_id
		WHERE r.id=$2 AND r.company_id=$3 AND r.status='PENDING'
	), chain AS (
		SELECT m.id, m.manager_id, m.role::text AS role, m.status, 1 AS hop
		FROM request JOIN users m ON m.id = request.manager_id
		UNION ALL
		SELECT m.id, m.manager_id, m.role::text, m.status, chain.hop + 1
		FROM chain JOIN users m ON m.id = chain.manager_id WHERE chain.hop < 100
	)
	INSERT INTO request_escalations (company_id, request_type, request_id, from_approver_id, to_approver_id, after_days, escalated_at)
	SELECT $3, $1::request_type_enum, request.id, request.manager_id, (
		SELECT chain.id FROM chain
		WHERE chain.hop > 1 AND chain.status='ACTIVE'
		  AND (chain.role='ADMIN' OR (chain.role='MANAGER' AND request.requester_role='EMPLOYEE'))
		ORDER BY chain.hop LIMIT 1
	), $4, $5
	FROM request
	ON CONFLICT (request_type, request_id) DO NOTHING`
}

func (s *Service) ids(ctx context.Context, query string) ([]int64, error) {
	rows, err := s.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
