package repositories

import (
	"context"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/models"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

const (
	helperQueryGetMyLeaves = `SELECT id, leave_type, from_date, to_date, days, status, reason, approval_comment, created_at, rule_id, rule_limit
		 FROM leave_requests
		 WHERE employee_id = $1
		 ORDER BY created_at DESC`
	helperQueryGetMyExpenses = `SELECT id, amount, category, status, reason, approval_comment, created_at, rule_id, rule_limit
		 FROM expense_requests
		 WHERE employee_id = $1
		 ORDER BY created_at DESC`
	helperQueryGetMyDiscounts = `SELECT id, discount_percentage, status, reason, approval_comment, created_at, rule_id, rule_limit
		 FROM discount_requests
		 WHERE employee_id = $1
		 ORDER BY created_at DESC`
	helperQueryCountMyLeaves    = `SELECT COUNT(*) FROM leave_requests WHERE employee_id = $1`
	helperQueryCountMyExpenses  = `SELECT COUNT(*) FROM expense_requests WHERE employee_id = $1`
	helperQueryCountMyDiscounts = `SELECT COUNT(*) FROM discount_requests WHERE employee_id = $1`
	helperQueryAddHoliday       = `INSERT INTO holidays (holiday_date, description, created_by, company_id)
		 VALUES ($1,$2,$3,$4)`
	helperQueryGetHolidays   = `SELECT id, holiday_date, description FROM holidays WHERE company_id=$1 ORDER BY holiday_date`
	helperQueryDeleteHoliday = `DELETE FROM holidays WHERE id=$1 AND company_id=$2`
	helperQueryGetStatusDist = `
				SELECT status_text, COUNT(*) FROM (
			SELECT status::text AS status_text FROM leave_requests WHERE company_id=$1
		) l
		GROUP BY status_text

		UNION ALL

		SELECT status_text, COUNT(*) FROM (
			SELECT status::text AS status_text FROM expense_requests WHERE company_id=$1
		) e
		GROUP BY status_text

		UNION ALL

		SELECT status_text, COUNT(*) FROM (
			SELECT status::text AS status_text FROM discount_requests WHERE company_id=$1
		) d
		GROUP BY status_text;		
	`
	helperQueryGetTypeReport = `
					SELECT 'LEAVE', COUNT(*),
		COUNT(*) FILTER (WHERE status_text='AUTO_APPROVED')
	FROM (SELECT status::text AS status_text FROM leave_requests WHERE company_id=$1) l

	UNION ALL

	SELECT 'EXPENSE', COUNT(*),
		COUNT(*) FILTER (WHERE status_text='AUTO_APPROVED')
	FROM (SELECT status::text AS status_text FROM expense_requests WHERE company_id=$1) e

	UNION ALL

	SELECT 'DISCOUNT', COUNT(*),
		COUNT(*) FILTER (WHERE status_text='AUTO_APPROVED')
	FROM (SELECT status::text AS status_text FROM discount_requests WHERE company_id=$1) d
	`
	helperQueryIsHoliday           = `SELECT COUNT(*) FROM holidays WHERE holiday_date=$1 AND company_id=$2`
	helperQueryHolidayDatesBetween = `SELECT holiday_date FROM holidays WHERE holiday_date BETWEEN $1 AND $2 AND company_id=$3`
)

type myRequestsRepository struct {
	db interfaces.DB
}

// NewMyRequestsRepository creates a new instance
func NewMyRequestsRepository(ctx context.Context, db interfaces.DB) interfaces.MyRequestsRepository {
	return &myRequestsRepository{db: db}
}

func (r *myRequestsRepository) GetMyLeaveRequests(ctx context.Context, userID int64, limit, offset int) ([]map[string]interface{}, int, error) {
	var total int
	err := r.db.QueryRow(ctx, helperQueryCountMyLeaves, userID).Scan(&total)
	if err != nil {
		return nil, 0, utils.MapPgError(err)
	}

	rows, err := r.db.Query(
		ctx,
		helperQueryGetMyLeaves+" LIMIT $2 OFFSET $3",
		userID, limit, offset,
	)
	if err != nil {
		return nil, total, utils.MapPgError(err)
	}
	defer rows.Close()

	var result []map[string]interface{}

	for rows.Next() {
		var (
			id        int64
			leaveType string
			fromDate  time.Time
			toDate    time.Time
			days      int
			status    string
			reason    string
			comment   *string
			createdAt time.Time
			ruleID    *int64
			ruleLimit *float64
		)

		if err := rows.Scan(
			&id,
			&leaveType,
			&fromDate,
			&toDate,
			&days,
			&status,
			&reason,
			&comment,
			&createdAt,
			&ruleID,
			&ruleLimit,
		); err != nil {
			return nil, total, utils.MapPgError(err)
		}

		response := map[string]interface{}{
			"id":         id,
			"leave_type": leaveType,
			"from_date":  fromDate.Format("2006-01-02"),
			"to_date":    toDate.Format("2006-01-02"),
			"days":       days,
			"status":     status,
			"reason":     reason,
			"created_at": createdAt.Format(time.RFC3339),
			"decision":   utils.ExplainDecision("LEAVE", status, ruleID, ruleLimit, float64(days)),
		}

		if comment != nil {
			response["approval_comment"] = *comment
		} else {
			response["approval_comment"] = nil
		}

		result = append(result, response)
	}

	if err := rows.Err(); err != nil {
		return nil, total, utils.MapPgError(err)
	}

	return result, total, nil
}

func (r *myRequestsRepository) GetMyExpenseRequests(ctx context.Context, userID int64, limit, offset int) ([]map[string]interface{}, int, error) {
	var total int
	err := r.db.QueryRow(ctx, helperQueryCountMyExpenses, userID).Scan(&total)
	if err != nil {
		return nil, 0, utils.MapPgError(err)
	}

	rows, err := r.db.Query(
		ctx,
		helperQueryGetMyExpenses+" LIMIT $2 OFFSET $3",
		userID, limit, offset,
	)
	if err != nil {
		return nil, total, utils.MapPgError(err)
	}
	defer rows.Close()

	var result []map[string]interface{}

	for rows.Next() {
		var (
			id        int64
			amount    float64
			category  string
			status    string
			reason    string
			comment   *string
			createdAt time.Time
			ruleID    *int64
			ruleLimit *float64
		)

		if err := rows.Scan(
			&id,
			&amount,
			&category,
			&status,
			&reason,
			&comment,
			&createdAt,
			&ruleID,
			&ruleLimit,
		); err != nil {
			return nil, total, utils.MapPgError(err)
		}

		result = append(result, map[string]interface{}{
			"id":               id,
			"amount":           amount,
			"category":         category,
			"status":           status,
			"reason":           reason,
			"approval_comment": comment,
			"created_at":       createdAt.Format(time.RFC3339),
			"decision":         utils.ExplainDecision("EXPENSE", status, ruleID, ruleLimit, amount),
		})
	}

	return result, total, nil
}

func (r *myRequestsRepository) GetMyDiscountRequests(ctx context.Context, userID int64, limit, offset int) ([]map[string]interface{}, int, error) {
	var total int
	err := r.db.QueryRow(ctx, helperQueryCountMyDiscounts, userID).Scan(&total)
	if err != nil {
		return nil, 0, utils.MapPgError(err)
	}

	rows, err := r.db.Query(
		ctx,
		helperQueryGetMyDiscounts+" LIMIT $2 OFFSET $3",
		userID, limit, offset,
	)
	if err != nil {
		return nil, total, utils.MapPgError(err)
	}
	defer rows.Close()

	var result []map[string]interface{}

	for rows.Next() {
		var (
			id        int64
			percent   float64
			status    string
			reason    string
			comment   *string
			createdAt time.Time
			ruleID    *int64
			ruleLimit *float64
		)

		if err := rows.Scan(
			&id,
			&percent,
			&status,
			&reason,
			&comment,
			&createdAt,
			&ruleID,
			&ruleLimit,
		); err != nil {
			return nil, total, utils.MapPgError(err)
		}

		result = append(result, map[string]interface{}{
			"id":                  id,
			"discount_percentage": percent,
			"status":              status,
			"reason":              reason,
			"approval_comment":    comment,
			"created_at":          createdAt.Format(time.RFC3339),
			"decision":            utils.ExplainDecision("DISCOUNT", status, ruleID, ruleLimit, percent),
		})
	}

	return result, total, nil
}

func (r *myRequestsRepository) GetMyAllRequests(ctx context.Context, userID int64, limit, offset int) (leaves []map[string]interface{}, expenses []map[string]interface{}, discounts []map[string]interface{}, total int, err error) {
	return nil, nil, nil, 0, nil
}

func (r *myRequestsRepository) GetPendingAllRequests(ctx context.Context, role string, approverID int64, limit, offset int) (leaves []map[string]interface{}, expenses []map[string]interface{}, discounts []map[string]interface{}, total int, err error) {
	return nil, nil, nil, 0, nil
}

// HolidayRepository implementation is below

type holidayRepository struct {
	db interfaces.DB
}

func (r *holidayRepository) AddHoliday(ctx context.Context, date time.Time, desc string, adminID int64) error {
	_, err := r.db.Exec(
		ctx,
		helperQueryAddHoliday,
		date, desc, adminID, utils.CompanyFrom(ctx),
	)
	return utils.MapPgError(err)
}

func (r *holidayRepository) GetHolidays(ctx context.Context) ([]map[string]interface{}, error) {
	rows, err := r.db.Query(
		ctx,
		helperQueryGetHolidays,
		utils.CompanyFrom(ctx),
	)
	if err != nil {
		return nil, utils.MapPgError(err)
	}
	defer rows.Close()

	var result []map[string]interface{}
	for rows.Next() {
		var id int64
		var d time.Time
		var desc string

		if err := rows.Scan(&id, &d, &desc); err != nil {
			return nil, utils.MapPgError(err)
		}

		result = append(result, map[string]interface{}{
			"id":          id,
			"date":        d.Format("2006-01-02"),
			"description": desc,
		})
	}

	return result, nil
}

func (r *holidayRepository) GetHolidayDatesBetween(ctx context.Context, from, to time.Time) ([]time.Time, error) {
	rows, err := r.db.Query(ctx, helperQueryHolidayDatesBetween, from, to, utils.CompanyFrom(ctx))
	if err != nil {
		return nil, utils.MapPgError(err)
	}
	defer rows.Close()

	var dates []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, utils.MapPgError(err)
		}
		dates = append(dates, d)
	}

	return dates, utils.MapPgError(rows.Err())
}

func (r *holidayRepository) DeleteHoliday(ctx context.Context, holidayID int64) error {
	_, err := r.db.Exec(
		ctx,
		helperQueryDeleteHoliday,
		holidayID, utils.CompanyFrom(ctx),
	)
	return utils.MapPgError(err)
}

type reportRepository struct {
	db interfaces.DB
}

func NewReportRepository(ctx context.Context, db interfaces.DB) interfaces.ReportRepository {
	return &reportRepository{db: db}
}

func (r *reportRepository) GetRequestStatusDistribution(ctx context.Context) (map[string]int, error) {
	rows, err := r.db.Query(ctx, helperQueryGetStatusDist, utils.CompanyFrom(ctx))
	if err != nil {
		return nil, utils.MapPgError(err)
	}
	defer rows.Close()

	result := map[string]int{
		"approved":      0,
		"rejected":      0,
		"pending":       0,
		"cancelled":     0,
		"auto_rejected": 0,
	}

	for rows.Next() {
		var status string
		var count int

		if err := rows.Scan(&status, &count); err != nil {
			return nil, utils.MapPgError(err)
		}

		switch status {
		case "APPROVED", "AUTO_APPROVED":
			result["approved"] += count
		case "REJECTED":
			result["rejected"] += count
		case "AUTO_REJECTED":
			result["auto_rejected"] += count
		case "PENDING":
			result["pending"] += count
		case "CANCELLED":
			result["cancelled"] += count
		}
	}

	return result, utils.MapPgError(rows.Err())
}

func (r *reportRepository) GetRequestsByTypeReport(ctx context.Context) ([]models.RequestTypeReport, error) {
	rows, err := r.db.Query(ctx, helperQueryGetTypeReport, utils.CompanyFrom(ctx))
	if err != nil {
		return nil, utils.MapPgError(err)
	}
	defer rows.Close()

	var reports []models.RequestTypeReport

	for rows.Next() {
		var r models.RequestTypeReport
		if err := rows.Scan(&r.Type, &r.TotalRequests, &r.AutoApproved); err != nil {
			return nil, utils.MapPgError(err)
		}

		if r.TotalRequests > 0 {
			r.AutoApprovedPercent = (float64(r.AutoApproved) / float64(r.TotalRequests)) * 100
		}
		reports = append(reports, r)
	}

	return reports, utils.MapPgError(rows.Err())
}

func (r *reportRepository) GetPendingLeaveCount(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM leave_requests WHERE status = 'PENDING'",
	).Scan(&count)
	return count, utils.MapPgError(err)
}

func (r *reportRepository) GetPendingExpenseCount(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM expense_requests WHERE status = 'PENDING'",
	).Scan(&count)
	return count, utils.MapPgError(err)
}

func (r *reportRepository) GetPendingDiscountCount(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRow(
		ctx,
		"SELECT COUNT(*) FROM discount_requests WHERE status = 'PENDING'",
	).Scan(&count)
	return count, utils.MapPgError(err)
}

func (r *holidayRepository) IsHoliday(ctx context.Context, date time.Time) (bool, error) {
	var count int
	err := r.db.QueryRow(
		ctx,
		helperQueryIsHoliday,
		date.Format("2006-01-02"), utils.CompanyFrom(ctx),
	).Scan(&count)
	return count > 0, utils.MapPgError(err)
}

func NewHolidayRepository(ctx context.Context, db interfaces.DB) interfaces.HolidayRepository {
	return &holidayRepository{db: db}
}
