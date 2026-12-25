package auto_reject

import (
	"context"
	"errors"
	"time"

	"github.com/ankita-advitot/rule_based_approval_engine/constants"
	"github.com/ankita-advitot/rule_based_approval_engine/interfaces"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/apperrors"
	"github.com/ankita-advitot/rule_based_approval_engine/pkg/utils"
)

type AutoRejectService struct {
	leaveRepo    interfaces.LeaveRequestRepository
	expenseRepo  interfaces.ExpenseRequestRepository
	discountRepo interfaces.DiscountRequestRepository
	holidayRepo  interfaces.HolidayRepository
	db           interfaces.DB
}

func NewAutoRejectService(
	ctx context.Context,
	leaveRepo interfaces.LeaveRequestRepository,
	expenseRepo interfaces.ExpenseRequestRepository,
	discountRepo interfaces.DiscountRequestRepository,
	holidayRepo interfaces.HolidayRepository,
	db interfaces.DB,
) interfaces.AutoRejectService {
	return &AutoRejectService{
		leaveRepo:    leaveRepo,
		expenseRepo:  expenseRepo,
		discountRepo: discountRepo,
		holidayRepo:  holidayRepo,
		db:           db,
	}
}

// AutoRejectExpiredRequests runs once per company, because holidays and requests
// belong to a company: each pass sees only that company's rows.
func (s *AutoRejectService) AutoRejectExpiredRequests(ctx context.Context) error {
	rows, err := s.db.Query(ctx, "SELECT id FROM companies ORDER BY id")
	if err != nil {
		return err
	}
	var companies []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		companies = append(companies, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range companies {
		if err := s.autoRejectCompany(utils.WithCompany(ctx, id)); err != nil {
			return err
		}
	}
	return nil
}

func (s *AutoRejectService) autoRejectCompany(ctx context.Context) error {
	for _, repo := range []requestRepository{s.leaveRepo, s.expenseRepo, s.discountRepo} {
		if err := s.autoReject(ctx, repo); err != nil {
			return err
		}
	}
	return nil
}

// requestRepository is what the three request repositories share.
type requestRepository interface {
	GetPendingRequests(ctx context.Context) ([]struct {
		ID        int64
		CreatedAt time.Time
	}, error)
	UpdateStatus(ctx context.Context, tx interfaces.Tx, requestID int64, status string, approverID int64, comment string) error
}

func (s *AutoRejectService) autoReject(ctx context.Context, repo requestRepository) error {
	requests, err := repo.GetPendingRequests(ctx)
	if err != nil {
		return err
	}

	now := time.Now()

	for _, req := range requests {
		workingDays := utils.CountWorkingDays(req.CreatedAt, now, func(d time.Time) bool {
			isHoliday, _ := s.holidayRepo.IsHoliday(ctx, d)
			return isHoliday
		})
		if workingDays < 7 {
			continue
		}

		tx, err := s.db.Begin(ctx)
		if err != nil {
			return err
		}
		err = repo.UpdateStatus(ctx, tx, req.ID, constants.StatusAutoRejected, 0, "Auto rejected after 7 working days")
		if err != nil {
			_ = tx.Rollback(ctx)
			// Someone decided it after the list was read: their decision stands.
			if errors.Is(err, apperrors.ErrRequestNotPending) || errors.Is(err, apperrors.ErrDiscountRequestNotPending) {
				continue
			}
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}

	return nil
}
