package escalation

import (
	"context"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
)

// CheckApprover allows a manager to decide only the requests their pending list
// shows: those of their own reports and those escalated to them. An admin may
// decide any. Which role may decide whose request is utils.ValidateApproverRole's job.
func CheckApprover(ctx context.Context, tx interfaces.Tx, role string, approverID int64, requestType string, requestID int64) error {
	if role == constants.RoleAdmin {
		return nil
	}
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM `+tables[requestType]+` r JOIN users u ON u.id = r.employee_id WHERE r.id=$1 AND u.manager_id=$2
		) OR EXISTS (
			SELECT 1 FROM request_escalations WHERE request_type=$3 AND request_id=$1 AND to_approver_id=$2
		)`, requestID, approverID, requestType).Scan(&allowed)
	if err != nil {
		return apperrors.ErrDatabase
	}
	if !allowed {
		return apperrors.ErrUnauthorizedApprover
	}
	return nil
}
