package jobs

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/app/escalation"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
)

// RunNightlyJob rejects expired requests, then escalates the ones still waiting.
// A failure of the first does not stop the second.
func RunNightlyJob(ctx context.Context, autoReject interfaces.AutoRejectService, escalations *escalation.Service) error {
	err := errors.Join(
		autoReject.AutoRejectExpiredRequests(ctx),
		escalations.Run(ctx, time.Now()),
	)
	if err != nil {
		log.Printf("nightly job: %v", err)
	}
	return err
}
