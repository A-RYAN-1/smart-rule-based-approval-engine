package repositories

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/models"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"

	"github.com/jackc/pgx/v5"
)

const (
	ruleQueryGetByTypeAndGrade = `SELECT id, condition, action 
		 FROM rules 
		 WHERE request_type=$1 AND grade_id=$2 AND active=true AND company_id=$3
		 LIMIT 1`
	// rules has no unique index on (request_type, grade_id), so create is a locked
	// lookup followed by an update or an insert, not ON CONFLICT.
	ruleQueryCreate = `INSERT INTO rules (request_type, condition, action, grade_id, active, company_id)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id`
	ruleQueryGetAll = `SELECT r.id, r.request_type, r.condition, r.action, r.grade_id, COALESCE(g.name, ''), r.active
		 FROM rules r LEFT JOIN grades g ON g.id=r.grade_id WHERE r.company_id=$1 ORDER BY r.id`
	ruleQueryUpdate = `UPDATE rules
		 SET request_type=$1,
		     condition=$2,
		     action=$3,
		     grade_id=$4,
		     active=$5
		 WHERE id=$6 AND company_id=$7`
	ruleQueryDelete = `DELETE FROM rules WHERE id=$1 AND company_id=$2`

	// The rule as the audit trail stores it. FOR UPDATE keeps a second admin's edit
	// from slipping between the snapshot and the write.
	ruleSnapshot = `jsonb_build_object('request_type', request_type, 'condition', condition,
		 'action', action, 'grade_id', grade_id, 'active', active)`
	ruleQuerySnapshotByID  = `SELECT id, ` + ruleSnapshot + ` FROM rules WHERE id=$1 AND company_id=$2 FOR UPDATE`
	ruleQuerySnapshotByKey = `SELECT id, ` + ruleSnapshot + ` FROM rules WHERE request_type=$1 AND grade_id=$2 AND company_id=$3 FOR UPDATE`
	ruleQueryInsertChange  = `INSERT INTO rule_changes (rule_id, request_type, grade_id, change_type, before, after, changed_by, company_id)
		 VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, 0), $8)`
)

type ruleRepository struct {
	db interfaces.DB
}

// NewRuleRepository creates a new instance
func NewRuleRepository(ctx context.Context, db interfaces.DB) interfaces.RuleRepository {
	return &ruleRepository{db: db}
}

func (r *ruleRepository) GetByTypeAndGrade(ctx context.Context, requestType string, gradeID int64) (*models.Rule, error) {
	var rule models.Rule
	var conditionJSON []byte

	err := r.db.QueryRow(
		ctx,
		ruleQueryGetByTypeAndGrade,
		requestType, gradeID, utils.CompanyFrom(ctx),
	).Scan(&rule.ID, &conditionJSON, &rule.Action)

	if err != nil {
		return nil, apperrors.ErrNoRuleFound
	}

	err = json.Unmarshal(conditionJSON, &rule.Condition)
	if err != nil {
		return nil, apperrors.ErrDatabase // Or a specific JSON error
	}

	return &rule, nil
}

func (r *ruleRepository) Create(ctx context.Context, rule *models.Rule) error {
	conditionJSON, err := json.Marshal(rule.Condition)
	if err != nil {
		return apperrors.ErrInvalidConditionJSON
	}

	return r.inTx(ctx, func(tx interfaces.Tx) error {
		id, before, err := snapshot(ctx, tx, ruleQuerySnapshotByKey, rule.RequestType, rule.GradeID, utils.CompanyFrom(ctx))
		if err != nil {
			return err
		}

		if before != nil {
			_, err = tx.Exec(ctx, ruleQueryUpdate,
				rule.RequestType, conditionJSON, rule.Action, rule.GradeID, rule.Active, id, utils.CompanyFrom(ctx))
		} else {
			err = tx.QueryRow(ctx, ruleQueryCreate,
				rule.RequestType, conditionJSON, rule.Action, rule.GradeID, rule.Active, utils.CompanyFrom(ctx)).Scan(&id)
		}
		if err != nil {
			return utils.MapPgError(err)
		}

		_, after, err := snapshot(ctx, tx, ruleQuerySnapshotByID, id, utils.CompanyFrom(ctx))
		if err != nil {
			return err
		}

		changeType := "CREATED"
		if before != nil {
			changeType = "UPDATED"
		}
		return recordChange(ctx, tx, id, rule.RequestType, rule.GradeID, changeType, before, after)
	})
}

func (r *ruleRepository) GetAll(ctx context.Context) ([]models.Rule, error) {
	rows, err := r.db.Query(
		ctx,
		ruleQueryGetAll,
		utils.CompanyFrom(ctx),
	)
	if err != nil {
		return nil, utils.MapPgError(err)
	}
	defer rows.Close()

	var rules []models.Rule

	for rows.Next() {
		var rule models.Rule
		var conditionJSON []byte

		if err := rows.Scan(
			&rule.ID,
			&rule.RequestType,
			&conditionJSON,
			&rule.Action,
			&rule.GradeID,
			&rule.GradeName,
			&rule.Active,
		); err != nil {
			return nil, utils.MapPgError(err)
		}

		_ = json.Unmarshal(conditionJSON, &rule.Condition)
		rules = append(rules, rule)
	}

	return rules, nil
}

func (r *ruleRepository) Update(ctx context.Context, ruleID int64, rule *models.Rule) error {
	conditionJSON, err := json.Marshal(rule.Condition)
	if err != nil {
		return apperrors.ErrInvalidConditionJSON
	}

	return r.inTx(ctx, func(tx interfaces.Tx) error {
		_, before, err := snapshot(ctx, tx, ruleQuerySnapshotByID, ruleID, utils.CompanyFrom(ctx))
		if err != nil {
			return err
		}
		if before == nil {
			return apperrors.ErrNoRuleFound
		}

		if _, err := tx.Exec(
			ctx,
			ruleQueryUpdate,
			rule.RequestType,
			conditionJSON,
			rule.Action,
			rule.GradeID,
			rule.Active,
			ruleID,
			utils.CompanyFrom(ctx),
		); err != nil {
			return utils.MapPgError(err)
		}

		_, after, err := snapshot(ctx, tx, ruleQuerySnapshotByID, ruleID, utils.CompanyFrom(ctx))
		if err != nil {
			return err
		}
		return recordChange(ctx, tx, ruleID, rule.RequestType, rule.GradeID, "UPDATED", before, after)
	})
}

func (r *ruleRepository) Delete(ctx context.Context, ruleID int64) error {
	return r.inTx(ctx, func(tx interfaces.Tx) error {
		_, before, err := snapshot(ctx, tx, ruleQuerySnapshotByID, ruleID, utils.CompanyFrom(ctx))
		if err != nil {
			return err
		}
		if before == nil {
			return apperrors.ErrRuleNotFoundForDelete
		}

		if _, err := tx.Exec(ctx, ruleQueryDelete, ruleID, utils.CompanyFrom(ctx)); err != nil {
			return utils.MapPgError(err)
		}

		var snap struct {
			RequestType string `json:"request_type"`
			GradeID     int64  `json:"grade_id"`
		}
		if err := json.Unmarshal(before, &snap); err != nil {
			return apperrors.ErrDatabase
		}
		return recordChange(ctx, tx, ruleID, snap.RequestType, snap.GradeID, "DELETED", before, nil)
	})
}

// inTx runs fn in one transaction, so a rule write and its audit row succeed or fail together.
func (r *ruleRepository) inTx(ctx context.Context, fn func(tx interfaces.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperrors.ErrTransactionBegin
	}
	defer tx.Rollback(ctx)

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperrors.ErrDatabase
	}
	return nil
}

// snapshot returns the locked rule as JSON, or nil when no rule matches.
func snapshot(ctx context.Context, tx interfaces.Tx, query string, args ...any) (int64, []byte, error) {
	var id int64
	var doc []byte
	err := tx.QueryRow(ctx, query, args...).Scan(&id, &doc)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, utils.MapPgError(err)
	}
	return id, doc, nil
}

// recordChange writes the audit row. A save that changed nothing writes none.
func recordChange(ctx context.Context, tx interfaces.Tx, ruleID int64, requestType string, gradeID int64, changeType string, before, after []byte) error {
	if before != nil && bytes.Equal(before, after) {
		return nil
	}
	if _, err := tx.Exec(ctx, ruleQueryInsertChange,
		ruleID, requestType, gradeID, changeType, before, after, utils.ActorFrom(ctx), utils.CompanyFrom(ctx)); err != nil {
		return utils.MapPgError(err)
	}
	return nil
}
