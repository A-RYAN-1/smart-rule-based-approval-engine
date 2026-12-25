package escalation

import (
	"net/http"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/response"

	"github.com/gin-gonic/gin"
)

// Handler serves GET and PUT /api/admin/escalation-limits.
type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Get(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	limits, err := h.service.Limits(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusInternalServerError, apperrors.ErrDatabase.Error(), err)
		return
	}
	response.Success(c, "Escalation limits fetched successfully", limits)
}

func (h *Handler) Put(c *gin.Context) {
	if !adminOnly(c) {
		return
	}
	var limits Limits
	if err := c.ShouldBindJSON(&limits); err != nil {
		response.Error(c, http.StatusBadRequest, apperrors.ErrInvalidRequestPayload.Error(), nil)
		return
	}
	if !limits.Valid() {
		response.Error(c, http.StatusUnprocessableEntity, "each request type needs a limit from 0 to 6 working days", nil)
		return
	}
	if err := h.service.SetLimits(c.Request.Context(), limits); err != nil {
		response.Error(c, http.StatusInternalServerError, apperrors.ErrDatabase.Error(), err)
		return
	}
	response.Success(c, "Escalation limits saved", limits)
}

func adminOnly(c *gin.Context) bool {
	if c.GetString("role") != constants.RoleAdmin {
		response.Error(c, http.StatusForbidden, apperrors.ErrAdminOnly.Error(), nil)
		return false
	}
	return true
}
