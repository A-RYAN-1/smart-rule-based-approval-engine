// Package rule_changes serves the audit trail of rule edits.
package rule_changes

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/response"

	"github.com/gin-gonic/gin"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

// Change is one create, update or delete of a rule, with the rule before and after.
type Change struct {
	ID            int64           `json:"id"`
	RuleID        int64           `json:"rule_id"`
	RequestType   string          `json:"request_type"`
	GradeID       int64           `json:"grade_id"`
	ChangeType    string          `json:"change_type"`
	Before        json.RawMessage `json:"before"`
	After         json.RawMessage `json:"after"`
	ChangedBy     *int64          `json:"changed_by"`
	ChangedByName string          `json:"changed_by_name"`
	ChangedAt     time.Time       `json:"changed_at"`
}

// Reader returns the newest changes first.
type Reader interface {
	List(ctx context.Context, limit, offset int) ([]Change, error)
}

// Handler serves GET /api/admin/rules/history.
type Handler struct{ reader Reader }

func NewHandler(reader Reader) *Handler { return &Handler{reader: reader} }

func (h *Handler) List(c *gin.Context) {
	if c.GetString("role") != constants.RoleAdmin {
		response.Error(c, http.StatusForbidden, apperrors.ErrAdminOnly.Error(), nil)
		return
	}
	limit, err := intParam(c, "limit", defaultLimit)
	if err != nil || limit < 1 || limit > maxLimit {
		response.Error(c, http.StatusBadRequest, apperrors.ErrInvalidRequestPayload.Error(), nil)
		return
	}
	offset, err := intParam(c, "offset", 0)
	if err != nil || offset < 0 {
		response.Error(c, http.StatusBadRequest, apperrors.ErrInvalidRequestPayload.Error(), nil)
		return
	}
	changes, err := h.reader.List(c.Request.Context(), limit, offset)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response.Success(c, "Rule changes fetched successfully", changes)
}

func intParam(c *gin.Context, name string, fallback int) (int, error) {
	raw := c.Query(name)
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}
