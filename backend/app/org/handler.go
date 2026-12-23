package org

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/response"

	"github.com/gin-gonic/gin"
)

const dateLayout = "2006-01-02"

// Handler serves the /api/org routes.
type Handler struct{ store *Store }

func NewHandler(store *Store) *Handler { return &Handler{store: store} }

// Register adds the routes to a group that already runs the JWT middleware.
func (h *Handler) Register(g *gin.RouterGroup) {
	g.GET("/departments", h.ListDepartments)
	g.POST("/departments", h.CreateDepartment)
	g.GET("/designations", h.ListDesignations)
	g.POST("/designations", h.CreateDesignation)
	g.GET("/employees", h.ListEmployees)
	g.POST("/employees", h.CreateEmployee)
	g.GET("/employees/:id", h.GetEmployee)
	g.PUT("/employees/:id", h.UpdateEmployee)
	g.PUT("/employees/:id/manager", h.MoveManager)
	g.GET("/employees/:id/manager-history", h.ManagerHistory)
	g.GET("/tree", h.Tree)
}

// Who may do what. HR and ADMIN manage the structure; CXO reads all of it;
// a manager reads their direct reports; an employee reads themselves.
func canManage(role string) bool  { return role == constants.RoleAdmin || role == constants.RoleHR }
func canReadAll(role string) bool { return canManage(role) || role == constants.RoleCXO }

// roles an actor may give to a new employee. Only an ADMIN creates another ADMIN, HR or CXO.
func canGrant(actor, role string) bool {
	switch actor {
	case constants.RoleAdmin:
		return role == constants.RoleEmployee || role == constants.RoleManager || role == constants.RoleHR ||
			role == constants.RoleCXO || role == constants.RoleAdmin
	case constants.RoleHR:
		return role == constants.RoleEmployee || role == constants.RoleManager
	}
	return false
}

func (h *Handler) ListDepartments(c *gin.Context) {
	out, err := h.store.ListDepartments(c.Request.Context())
	respond(c, "departments fetched", out, err)
}

func (h *Handler) ListDesignations(c *gin.Context) {
	out, err := h.store.ListDesignations(c.Request.Context())
	respond(c, "designations fetched", out, err)
}

func (h *Handler) CreateDepartment(c *gin.Context)  { h.createNamed(c, h.store.CreateDepartment) }
func (h *Handler) CreateDesignation(c *gin.Context) { h.createNamed(c, h.store.CreateDesignation) }

func (h *Handler) createNamed(c *gin.Context, create func(ctx context.Context, name string) (Named, error)) {
	if !canManage(c.GetString("role")) {
		fail(c, ErrForbidden)
		return
	}
	var in struct {
		Name string `json:"name" binding:"required,max=100"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || strings.TrimSpace(in.Name) == "" {
		fail(c, ErrInvalid)
		return
	}
	n, err := create(c.Request.Context(), strings.TrimSpace(in.Name))
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, "created", n)
}

func (h *Handler) ListEmployees(c *gin.Context) {
	role, me := c.GetString("role"), c.GetInt64("user_id")
	var managerID int64
	switch {
	case canReadAll(role):
	case role == constants.RoleManager:
		managerID = me
	default:
		fail(c, ErrForbidden)
		return
	}
	limit, offset := page(c)
	out, total, err := h.store.ListEmployees(c.Request.Context(), managerID, limit, offset)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, "employees fetched", gin.H{"items": out, "total": total})
}

func (h *Handler) GetEmployee(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	e, err := h.store.GetEmployee(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	role, me := c.GetString("role"), c.GetInt64("user_id")
	allowed := canReadAll(role) || id == me ||
		(role == constants.RoleManager && e.ManagerID != nil && *e.ManagerID == me)
	if !allowed {
		// The same answer as a missing row, so ids cannot be probed.
		fail(c, ErrNotFound)
		return
	}
	response.Success(c, "employee fetched", e)
}

func (h *Handler) CreateEmployee(c *gin.Context) {
	role := c.GetString("role")
	if !canManage(role) {
		fail(c, ErrForbidden)
		return
	}
	var in NewEmployee
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, ErrInvalid)
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || !canGrant(role, in.Role) {
		fail(c, forbiddenOrInvalid(role, in.Role))
		return
	}
	joined, err := time.Parse(dateLayout, in.JoinedOn)
	if err != nil {
		fail(c, ErrInvalid)
		return
	}
	e, err := h.store.CreateEmployee(c.Request.Context(), in, joined, c.GetInt64("user_id"))
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, "employee created", e)
}

func (h *Handler) UpdateEmployee(c *gin.Context) {
	if !canManage(c.GetString("role")) {
		fail(c, ErrForbidden)
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in EmployeeUpdate
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, ErrInvalid)
		return
	}
	if in.Status != nil && *in.Status != StatusActive && *in.Status != StatusInactive {
		fail(c, ErrInvalid)
		return
	}
	var exit *time.Time
	if in.ExitOn != nil {
		t, err := time.Parse(dateLayout, *in.ExitOn)
		if err != nil {
			fail(c, ErrInvalid)
			return
		}
		exit = &t
	}
	if id == c.GetInt64("user_id") && in.Status != nil && *in.Status == StatusInactive {
		fail(c, ErrInvalid) // nobody deactivates their own account
		return
	}
	e, err := h.store.UpdateEmployee(c.Request.Context(), id, in, exit)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, "employee updated", e)
}

func (h *Handler) MoveManager(c *gin.Context) {
	if !canManage(c.GetString("role")) {
		fail(c, ErrForbidden)
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	var in ManagerMove
	if err := c.ShouldBindJSON(&in); err != nil {
		fail(c, ErrInvalid)
		return
	}
	from, err := time.Parse(dateLayout, in.EffectiveFrom)
	if err != nil {
		fail(c, ErrInvalid)
		return
	}
	if err := h.store.MoveManager(c.Request.Context(), id, in.ManagerID, from, c.GetInt64("user_id")); err != nil {
		fail(c, err)
		return
	}
	response.Success(c, "reporting line updated", nil)
}

func (h *Handler) ManagerHistory(c *gin.Context) {
	if !canReadAll(c.GetString("role")) {
		fail(c, ErrForbidden)
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}
	out, err := h.store.ManagerHistory(c.Request.Context(), id)
	respond(c, "history fetched", out, err)
}

func (h *Handler) Tree(c *gin.Context) {
	if !canReadAll(c.GetString("role")) {
		fail(c, ErrForbidden)
		return
	}
	out, err := h.store.Tree(c.Request.Context())
	respond(c, "tree fetched", out, err)
}

func forbiddenOrInvalid(actor, role string) error {
	switch role {
	case constants.RoleEmployee, constants.RoleManager:
		return ErrInvalid
	case constants.RoleAdmin, constants.RoleHR, constants.RoleCXO:
		if actor != constants.RoleAdmin {
			return ErrForbidden
		}
	}
	return ErrInvalid
}

func respond(c *gin.Context, msg string, data any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, msg, data)
}

func fail(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrForbidden):
		status = http.StatusForbidden
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, ErrDuplicate), errors.Is(err, ErrManagerLoop), errors.Is(err, ErrHasReports):
		status = http.StatusConflict
	case errors.Is(err, ErrUnknownRef), errors.Is(err, ErrSelfManager), errors.Is(err, ErrManagerInactive),
		errors.Is(err, ErrFutureDate), errors.Is(err, ErrDateOrder):
		status = http.StatusUnprocessableEntity
	}
	response.Error(c, status, err.Error(), nil)
}

func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, ErrInvalid)
		return 0, false
	}
	return id, true
}

func page(c *gin.Context) (limit, offset int) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if err != nil || limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset, err = strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		offset = 0
	}
	return limit, offset
}
