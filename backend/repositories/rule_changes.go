package repositories

import (
	"context"

	"github.com/ankita-advitot/rule_based_approval_engine/app/rule_changes"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

const ruleChangesQuery = `SELECT c.id, c.rule_id, c.request_type, c.grade_id, c.change_type,
		c.before, c.after, c.changed_by, COALESCE(u.name, ''), c.changed_at
	FROM rule_changes c LEFT JOIN users u ON u.id = c.changed_by
	WHERE c.company_id = $3
	ORDER BY c.changed_at DESC, c.id DESC LIMIT $1 OFFSET $2`

type ruleChangeReader struct{ db interfaces.DB }

// NewRuleChangeReader reads the rule audit trail.
func NewRuleChangeReader(db interfaces.DB) rule_changes.Reader { return &ruleChangeReader{db: db} }

func (r *ruleChangeReader) List(ctx context.Context, limit, offset int) ([]rule_changes.Change, error) {
	rows, err := r.db.Query(ctx, ruleChangesQuery, limit, offset, utils.CompanyFrom(ctx))
	if err != nil {
		return nil, apperrors.ErrDatabase
	}
	defer rows.Close()
	changes := []rule_changes.Change{}
	for rows.Next() {
		var c rule_changes.Change
		if err := rows.Scan(&c.ID, &c.RuleID, &c.RequestType, &c.GradeID, &c.ChangeType,
			&c.Before, &c.After, &c.ChangedBy, &c.ChangedByName, &c.ChangedAt); err != nil {
			return nil, apperrors.ErrDatabase
		}
		changes = append(changes, c)
	}
	if rows.Err() != nil {
		return nil, apperrors.ErrDatabase
	}
	return changes, nil
}
