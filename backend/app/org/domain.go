// Package org holds the company structure: departments, designations, the
// employee master and the reporting tree. Every query is limited to the company
// of the request (utils.CompanyFrom), so one company never reads another's rows.
package org

import (
	"errors"
	"time"
)

var (
	ErrForbidden       = errors.New("access denied")
	ErrNotFound        = errors.New("not found")
	ErrDuplicate       = errors.New("already exists")
	ErrInvalid         = errors.New("invalid input")
	ErrUnknownRef      = errors.New("unknown grade, department, designation or manager")
	ErrManagerLoop     = errors.New("that manager would put the employee above themselves in the reporting tree")
	ErrSelfManager     = errors.New("an employee cannot report to themselves")
	ErrManagerInactive = errors.New("the manager is not an active employee")
	ErrHasReports      = errors.New("the employee still has active direct reports; move them first")
	ErrFutureDate      = errors.New("the effective date cannot be in the future")
	ErrDateOrder       = errors.New("the effective date is before the current assignment started")
)

const (
	StatusActive   = "ACTIVE"
	StatusInactive = "INACTIVE"
)

type Named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Employee struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	Status        string     `json:"status"`
	EmployeeCode  *string    `json:"employee_code"`
	GradeID       int64      `json:"grade_id"`
	DepartmentID  *int64     `json:"department_id"`
	DesignationID *int64     `json:"designation_id"`
	ManagerID     *int64     `json:"manager_id"`
	JoinedOn      *time.Time `json:"joined_on"`
	ExitOn        *time.Time `json:"exit_on"`
}

type NewEmployee struct {
	Name          string  `json:"name" binding:"required,max=150"`
	Email         string  `json:"email" binding:"required,email,max=150"`
	Password      string  `json:"password" binding:"required,min=8,max=72"`
	Role          string  `json:"role" binding:"required"`
	GradeID       int64   `json:"grade_id" binding:"required"`
	EmployeeCode  *string `json:"employee_code" binding:"omitempty,max=30"`
	DepartmentID  *int64  `json:"department_id"`
	DesignationID *int64  `json:"designation_id"`
	ManagerID     *int64  `json:"manager_id"`
	JoinedOn      string  `json:"joined_on" binding:"required"`
}

// EmployeeUpdate changes only the fields that are present.
type EmployeeUpdate struct {
	Name          *string `json:"name" binding:"omitempty,max=150"`
	EmployeeCode  *string `json:"employee_code" binding:"omitempty,max=30"`
	GradeID       *int64  `json:"grade_id"`
	DepartmentID  *int64  `json:"department_id"`
	DesignationID *int64  `json:"designation_id"`
	Status        *string `json:"status"`
	ExitOn        *string `json:"exit_on"`
}

type ManagerMove struct {
	ManagerID     *int64 `json:"manager_id"`
	EffectiveFrom string `json:"effective_from" binding:"required"`
}

type ManagerRecord struct {
	ManagerID     *int64     `json:"manager_id"`
	EffectiveFrom time.Time  `json:"effective_from"`
	EffectiveTo   *time.Time `json:"effective_to"`
	ChangedBy     *int64     `json:"changed_by"`
}

type TreeNode struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	ManagerID *int64 `json:"manager_id"`
}
