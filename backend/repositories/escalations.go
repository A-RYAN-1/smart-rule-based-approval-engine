package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

const escalationsQuery = `SELECT e.request_id, e.after_days, e.escalated_at, COALESCE(u.name, 'the administrators')
	FROM request_escalations e LEFT JOIN users u ON u.id = e.to_approver_id
	WHERE e.company_id=$1 AND e.request_type=$2 AND e.request_id = ANY($3)`

// addEscalations sets "escalation" on each listed request that was escalated:
// when, to whom, and a sentence that says why.
func addEscalations(ctx context.Context, db interfaces.DB, requestType string, requests []map[string]interface{}) error {
	if len(requests) == 0 {
		return nil
	}
	byID := make(map[int64]map[string]interface{}, len(requests))
	ids := make([]int64, 0, len(requests))
	for _, r := range requests {
		id := r["id"].(int64)
		byID[id] = r
		ids = append(ids, id)
	}
	rows, err := db.Query(ctx, escalationsQuery, utils.CompanyFrom(ctx), requestType, ids)
	if err != nil {
		return utils.MapPgError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var days int
		var at time.Time
		var to string
		if err := rows.Scan(&id, &days, &at, &to); err != nil {
			return utils.MapPgError(err)
		}
		unit := "days"
		if days == 1 {
			unit = "day"
		}
		byID[id]["escalation"] = map[string]interface{}{
			"escalated_at": at.UTC().Format(time.RFC3339),
			"to":           to,
			"text":         fmt.Sprintf("Nobody decided this within %d working %s, so it also went to %s.", days, unit, to),
		}
	}
	return utils.MapPgError(rows.Err())
}
