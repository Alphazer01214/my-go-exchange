package admin

import (
	"context"
	"strings"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
)

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// adminID comes from the authenticated admin identity, never the request body.
func (s *Service) Review(ctx context.Context, adminID, requestID int64, approve bool, req ReviewReq) (*entity.FundRequest, error) {
	return s.review(ctx, adminID, requestID, approve, req, "")
}

func (s *Service) review(ctx context.Context, adminID, requestID int64, approve bool, req ReviewReq, hash string) (*entity.FundRequest, error) {
	var result *entity.FundRequest
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := activeReviewer(tx, adminID, hash); err != nil {
			return err
		}
		if req.Kind != "" {
			if err := tx.Select("id").Where("kind=?", req.Kind).First(&entity.FundRequest{}, requestID).Error; err != nil {
				return err
			}
		}
		reason := strings.TrimSpace(req.Reason)
		r, err := account.ApplyFundDecision(tx, requestID, adminID, approve, reason)
		if err != nil {
			return err
		}
		action := constant.AdminActionFundReject
		if approve {
			action = constant.AdminActionFundApprove
		}
		entry := entity.AdminOperationLog{
			AdminID: adminID, Action: action, RequestID: &r.ID,
			Reason: r.Reason, CreatedAt: *r.ReviewedAt,
		}
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
