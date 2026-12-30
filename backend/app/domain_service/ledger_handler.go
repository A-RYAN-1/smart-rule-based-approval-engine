package domain_service

import (
	"net/http"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/response"

	"github.com/gin-gonic/gin"
)

// LedgerHandler shows the signed-in person why their leave balance is what it is.
type LedgerHandler struct{ db interfaces.DB }

func NewLedgerHandler(db interfaces.DB) *LedgerHandler { return &LedgerHandler{db: db} }

type ledgerEntry struct {
	ID           int64     `json:"id"`
	Kind         string    `json:"kind"`
	Delta        int       `json:"delta"`
	BalanceAfter int       `json:"balance_after"`
	RequestID    *int64    `json:"leave_request_id"`
	FromDate     *string   `json:"from_date"`
	ToDate       *string   `json:"to_date"`
	CreatedAt    time.Time `json:"created_at"`
}

// GetLeaveLedger returns the caller's newest 50 entries, newest first.
func (h *LedgerHandler) GetLeaveLedger(c *gin.Context) {
	rows, err := h.db.Query(c.Request.Context(),
		`SELECT l.id, l.kind, l.delta, l.balance_after, l.leave_request_id,
		        r.from_date::text, r.to_date::text, l.created_at
		 FROM leave_ledger l LEFT JOIN leave_requests r ON r.id = l.leave_request_id
		 WHERE l.user_id = $1 ORDER BY l.id DESC LIMIT 50`, c.GetInt64("user_id"))
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "could not load the leave history", nil)
		return
	}
	defer rows.Close()
	entries := []ledgerEntry{}
	for rows.Next() {
		var e ledgerEntry
		if err := rows.Scan(&e.ID, &e.Kind, &e.Delta, &e.BalanceAfter, &e.RequestID, &e.FromDate, &e.ToDate, &e.CreatedAt); err != nil {
			response.Error(c, http.StatusInternalServerError, "could not load the leave history", nil)
			return
		}
		entries = append(entries, e)
	}
	if rows.Err() != nil {
		response.Error(c, http.StatusInternalServerError, "could not load the leave history", nil)
		return
	}
	response.Success(c, "leave history fetched successfully", entries)
}
