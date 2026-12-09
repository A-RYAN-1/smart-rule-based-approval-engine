package org

import (
	"context"
	"errors"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const employeeColumns = `u.id, u.name, u.email, u.role::text, u.status, u.employee_code, u.grade_id,
	u.department_id, u.designation_id, u.manager_id, u.joined_on, u.exit_on`

// Store reads and writes the company structure.
type Store struct {
	db       interfaces.DB
	balances interfaces.BalanceRepository
	now      func() time.Time
}

func NewStore(db interfaces.DB, balances interfaces.BalanceRepository) *Store {
	return &Store{db: db, balances: balances, now: time.Now}
}

// named is a table with an id and a name per company. The table name is one of
// two constants below, never input.
type named string

const (
	departments  named = "departments"
	designations named = "designations"
)

func (s *Store) listNamed(ctx context.Context, t named) ([]Named, error) {
	rows, err := s.db.Query(ctx, "SELECT id, name FROM "+string(t)+" WHERE company_id=$1 ORDER BY name", utils.CompanyFrom(ctx))
	if err != nil {
		return nil, apperrors.ErrDatabase
	}
	defer rows.Close()
	out := []Named{}
	for rows.Next() {
		var n Named
		if err := rows.Scan(&n.ID, &n.Name); err != nil {
			return nil, apperrors.ErrDatabase
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) createNamed(ctx context.Context, t named, name string) (Named, error) {
	n := Named{Name: name}
	err := s.db.QueryRow(ctx, "INSERT INTO "+string(t)+" (company_id, name) VALUES ($1, $2) RETURNING id",
		utils.CompanyFrom(ctx), name).Scan(&n.ID)
	return n, mapErr(err)
}

func (s *Store) ListDepartments(ctx context.Context) ([]Named, error) {
	return s.listNamed(ctx, departments)
}
func (s *Store) ListDesignations(ctx context.Context) ([]Named, error) {
	return s.listNamed(ctx, designations)
}
func (s *Store) CreateDepartment(ctx context.Context, name string) (Named, error) {
	return s.createNamed(ctx, departments, name)
}
func (s *Store) CreateDesignation(ctx context.Context, name string) (Named, error) {
	return s.createNamed(ctx, designations, name)
}

func scanEmployee(row pgx.Row) (*Employee, error) {
	var e Employee
	err := row.Scan(&e.ID, &e.Name, &e.Email, &e.Role, &e.Status, &e.EmployeeCode, &e.GradeID,
		&e.DepartmentID, &e.DesignationID, &e.ManagerID, &e.JoinedOn, &e.ExitOn)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, apperrors.ErrDatabase
	}
	return &e, nil
}

// ListEmployees returns the company's employees, or only the direct reports of
// managerID when it is not zero.
func (s *Store) ListEmployees(ctx context.Context, managerID int64, limit, offset int) ([]Employee, int, error) {
	company := utils.CompanyFrom(ctx)
	var total int
	if err := s.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM users u WHERE u.company_id=$1 AND ($2::bigint = 0 OR u.manager_id=$2)`,
		company, managerID).Scan(&total); err != nil {
		return nil, 0, apperrors.ErrDatabase
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+employeeColumns+` FROM users u
		 WHERE u.company_id=$1 AND ($2::bigint = 0 OR u.manager_id=$2)
		 ORDER BY u.name, u.id LIMIT $3 OFFSET $4`, company, managerID, limit, offset)
	if err != nil {
		return nil, 0, apperrors.ErrDatabase
	}
	defer rows.Close()
	out := []Employee{}
	for rows.Next() {
		var e Employee
		if err := rows.Scan(&e.ID, &e.Name, &e.Email, &e.Role, &e.Status, &e.EmployeeCode, &e.GradeID,
			&e.DepartmentID, &e.DesignationID, &e.ManagerID, &e.JoinedOn, &e.ExitOn); err != nil {
			return nil, 0, apperrors.ErrDatabase
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

func (s *Store) GetEmployee(ctx context.Context, id int64) (*Employee, error) {
	return scanEmployee(s.db.QueryRow(ctx,
		`SELECT `+employeeColumns+` FROM users u WHERE u.id=$1 AND u.company_id=$2`, id, utils.CompanyFrom(ctx)))
}

func (s *Store) CreateEmployee(ctx context.Context, in NewEmployee, joined time.Time, actor int64) (*Employee, error) {
	company := utils.CompanyFrom(ctx)
	hash, err := utils.HashPassword(in.Password)
	if err != nil {
		return nil, apperrors.ErrPasswordHashFailed
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperrors.ErrTransactionBegin
	}
	defer tx.Rollback(ctx)

	if in.ManagerID != nil {
		if err := s.requireActiveManager(ctx, tx, *in.ManagerID); err != nil {
			return nil, err
		}
	}
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash, grade_id, role, manager_id, company_id,
		                   employee_code, department_id, designation_id, joined_on)
		VALUES ($1, $2, $3, $4, $5::user_role, $6, $7, $8, $9, $10, $11) RETURNING id`,
		in.Name, in.Email, hash, in.GradeID, in.Role, in.ManagerID, company,
		in.EmployeeCode, in.DepartmentID, in.DesignationID, joined).Scan(&id)
	if err != nil {
		return nil, mapErr(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO employee_manager_history (company_id, employee_id, manager_id, effective_from, changed_by)
		VALUES ($1, $2, $3, $4, NULLIF($5, 0))`, company, id, in.ManagerID, joined, actor); err != nil {
		return nil, mapErr(err)
	}
	if in.Role != constants.RoleAdmin {
		if err := s.balances.InitializeBalances(ctx, tx, id, in.GradeID); err != nil {
			return nil, apperrors.ErrBalanceUpdateFailed
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.ErrTransactionCommit
	}
	return s.GetEmployee(ctx, id)
}

func (s *Store) UpdateEmployee(ctx context.Context, id int64, in EmployeeUpdate, exitOn *time.Time) (*Employee, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperrors.ErrTransactionBegin
	}
	defer tx.Rollback(ctx)

	if in.Status != nil && *in.Status == StatusInactive {
		// Lock the tree for this company so a report cannot be added while we count.
		if err := lockTree(ctx, tx); err != nil {
			return nil, err
		}
		var reports int
		if err := tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM users WHERE manager_id=$1 AND company_id=$2 AND status='ACTIVE'`,
			id, utils.CompanyFrom(ctx)).Scan(&reports); err != nil {
			return nil, apperrors.ErrDatabase
		}
		if reports > 0 {
			return nil, ErrHasReports
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE users SET
			name = COALESCE($3, name),
			employee_code = COALESCE($4, employee_code),
			grade_id = COALESCE($5, grade_id),
			department_id = COALESCE($6, department_id),
			designation_id = COALESCE($7, designation_id),
			status = COALESCE($8, status),
			exit_on = COALESCE($9, exit_on)
		WHERE id=$1 AND company_id=$2`,
		id, utils.CompanyFrom(ctx), in.Name, in.EmployeeCode, in.GradeID, in.DepartmentID,
		in.DesignationID, in.Status, exitOn)
	if err != nil {
		return nil, mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.ErrTransactionCommit
	}
	return s.GetEmployee(ctx, id)
}

// MoveManager points an employee at a new manager (or at nobody) from a date.
// It refuses a loop, an inactive manager and a date before the current
// assignment, closes the open history row and opens the next one. The company's
// tree is locked for the move, so two moves cannot together make a loop.
func (s *Store) MoveManager(ctx context.Context, employeeID int64, managerID *int64, from time.Time, actor int64) error {
	company := utils.CompanyFrom(ctx)
	if from.After(s.now().UTC().Truncate(24 * time.Hour)) {
		return ErrFutureDate
	}
	if managerID != nil && *managerID == employeeID {
		return ErrSelfManager
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperrors.ErrTransactionBegin
	}
	defer tx.Rollback(ctx)
	if err := lockTree(ctx, tx); err != nil {
		return err
	}

	var current *int64
	if err := tx.QueryRow(ctx, `SELECT manager_id FROM users WHERE id=$1 AND company_id=$2 FOR UPDATE`,
		employeeID, company).Scan(&current); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return apperrors.ErrDatabase
	}
	if sameID(current, managerID) {
		return nil // already there: repeating the request changes nothing
	}
	if managerID != nil {
		if err := s.requireActiveManager(ctx, tx, *managerID); err != nil {
			return err
		}
		var loop bool
		if err := tx.QueryRow(ctx, `
			WITH RECURSIVE chain(id) AS (
				SELECT id FROM users WHERE id=$1 AND company_id=$3
				UNION
				SELECT u.manager_id FROM users u JOIN chain c ON u.id = c.id
				WHERE u.manager_id IS NOT NULL AND u.company_id=$3
			)
			SELECT EXISTS (SELECT 1 FROM chain WHERE id=$2)`, *managerID, employeeID, company).Scan(&loop); err != nil {
			return apperrors.ErrDatabase
		}
		if loop {
			return ErrManagerLoop
		}
	}

	var openFrom time.Time
	var openID int64
	if err := tx.QueryRow(ctx, `
		SELECT id, effective_from FROM employee_manager_history
		WHERE employee_id=$1 AND company_id=$2 AND effective_to IS NULL`, employeeID, company).Scan(&openID, &openFrom); err != nil {
		return apperrors.ErrDatabase
	}
	if !from.After(openFrom) {
		return ErrDateOrder
	}
	if _, err := tx.Exec(ctx, `UPDATE employee_manager_history SET effective_to=$2 WHERE id=$1`,
		openID, from.AddDate(0, 0, -1)); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO employee_manager_history (company_id, employee_id, manager_id, effective_from, changed_by)
		VALUES ($1, $2, $3, $4, NULLIF($5, 0))`, company, employeeID, managerID, from, actor); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET manager_id=$3 WHERE id=$1 AND company_id=$2`,
		employeeID, company, managerID); err != nil {
		return mapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperrors.ErrTransactionCommit
	}
	return nil
}

func (s *Store) ManagerHistory(ctx context.Context, employeeID int64) ([]ManagerRecord, error) {
	if _, err := s.GetEmployee(ctx, employeeID); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT manager_id, effective_from, effective_to, changed_by FROM employee_manager_history
		WHERE employee_id=$1 AND company_id=$2 ORDER BY effective_from DESC, id DESC`, employeeID, utils.CompanyFrom(ctx))
	if err != nil {
		return nil, apperrors.ErrDatabase
	}
	defer rows.Close()
	out := []ManagerRecord{}
	for rows.Next() {
		var r ManagerRecord
		if err := rows.Scan(&r.ManagerID, &r.EffectiveFrom, &r.EffectiveTo, &r.ChangedBy); err != nil {
			return nil, apperrors.ErrDatabase
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Tree returns every active employee with the id of their manager; the client
// draws the tree.
func (s *Store) Tree(ctx context.Context) ([]TreeNode, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, name, role::text, manager_id FROM users WHERE company_id=$1 AND status='ACTIVE' ORDER BY name, id`,
		utils.CompanyFrom(ctx))
	if err != nil {
		return nil, apperrors.ErrDatabase
	}
	defer rows.Close()
	out := []TreeNode{}
	for rows.Next() {
		var n TreeNode
		if err := rows.Scan(&n.ID, &n.Name, &n.Role, &n.ManagerID); err != nil {
			return nil, apperrors.ErrDatabase
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) requireActiveManager(ctx context.Context, tx interfaces.Tx, managerID int64) error {
	var status string
	err := tx.QueryRow(ctx, `SELECT status FROM users WHERE id=$1 AND company_id=$2`,
		managerID, utils.CompanyFrom(ctx)).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnknownRef
	}
	if err != nil {
		return apperrors.ErrDatabase
	}
	if status != StatusActive {
		return ErrManagerInactive
	}
	return nil
}

// lockTree serialises tree changes inside one company until the transaction ends.
func lockTree(ctx context.Context, tx interfaces.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, utils.CompanyFrom(ctx)); err != nil {
		return apperrors.ErrDatabase
	}
	return nil
}

func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// mapErr turns the database's constraint errors into the errors the handler explains.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return ErrDuplicate
		case "23503":
			return ErrUnknownRef
		case "23514":
			return ErrInvalid
		}
	}
	return apperrors.ErrDatabase
}
