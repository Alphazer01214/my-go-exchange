package admin

import (
	"context"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
)

func (s *Service) Dashboard(ctx context.Context, now time.Time) (Dashboard, error) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	data := Dashboard{DayStart: start.UnixMilli()}
	db := s.db.WithContext(ctx)
	if err := db.Model(&entity.Member{}).Count(&data.Members).Error; err != nil {
		return data, err
	}
	for kind, dest := range map[string]*int64{constant.TxTypeDeposit: &data.PendingDeposits, constant.TxTypeWithdraw: &data.PendingWithdrawals} {
		if err := db.Model(&entity.FundRequest{}).Where("kind=? AND status=?", kind, constant.FundStatusPending).Count(dest).Error; err != nil {
			return data, err
		}
	}
	err := db.Model(&entity.FundRequest{}).Select("asset,kind,count(*) AS count,sum(amount) AS amount").
		Where("status=? AND reviewed_at>=? AND reviewed_at<?", constant.FundStatusCompleted, data.DayStart, start.AddDate(0, 0, 1).UnixMilli()).
		Group("asset,kind").Order("asset,kind").Find(&data.Today).Error
	return data, err
}

func page[T any](q *gorm.DB, f Filter) ([]T, int64, error) {
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []T{}
	err := q.Order("id DESC").Limit(f.Size).Offset((f.Page - 1) * f.Size).Find(&rows).Error
	return rows, total, err
}

func (s *Service) Members(ctx context.Context, f Filter) ([]MemberSummary, int64, error) {
	db := s.db.WithContext(ctx)
	q := db.Model(&entity.Member{})
	if f.MemberID > 0 {
		q = q.Where("id=?", f.MemberID)
	}
	if f.Search != "" {
		q = q.Where("strpos(lower(username),lower(?))>0 OR strpos(lower(email),lower(?))>0", f.Search, f.Search)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []MemberSummary{}
	if err := q.Select("id", "username", "email", "created_at", "last_login_at").Order("id DESC").Limit(f.Size).Offset((f.Page - 1) * f.Size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return rows, total, nil
	}
	ids := make([]int64, 0, len(rows))
	byID := map[int64]*MemberSummary{}
	for i := range rows {
		ids = append(ids, rows[i].ID)
		byID[rows[i].ID] = &rows[i]
		rows[i].Openings = []entity.AccountOpening{}
	}
	var openings []entity.AccountOpening
	if err := db.Where("member_id IN ?", ids).Order("account_type").Find(&openings).Error; err != nil {
		return nil, 0, err
	}
	for _, o := range openings {
		m := byID[o.MemberID]
		m.Openings = append(m.Openings, o)
	}
	return rows, total, nil
}

func (s *Service) MemberAccounts(ctx context.Context, id int64) ([]entity.Account, error) {
	db := s.db.WithContext(ctx)
	if err := db.Select("id").First(&entity.Member{}, id).Error; err != nil {
		return nil, err
	}
	var rows []entity.Account
	err := db.Where("member_id=?", id).Order("is_simulation,type,asset").Find(&rows).Error
	return rows, err
}

func timeRange(q *gorm.DB, f Filter) *gorm.DB {
	if f.Start > 0 {
		q = q.Where("created_at>=?", f.Start)
	}
	if f.End > 0 {
		q = q.Where("created_at<?", f.End)
	}
	return q
}

func memberFilter(q *gorm.DB, f Filter) *gorm.DB {
	if f.MemberID > 0 {
		q = q.Where("member_id=?", f.MemberID)
	}
	if f.Asset != "" {
		q = q.Where("asset=?", f.Asset)
	}
	return timeRange(q, f)
}

func (s *Service) Requests(ctx context.Context, kind string, f Filter) ([]entity.FundRequest, int64, error) {
	q := memberFilter(s.db.WithContext(ctx).Model(&entity.FundRequest{}), f).Where("kind=?", kind)
	if f.Status != "" {
		q = q.Where("status=?", f.Status)
	}
	return page[entity.FundRequest](q, f)
}

func (s *Service) Transactions(ctx context.Context, f Filter) ([]entity.Transaction, int64, error) {
	db := s.db.WithContext(ctx)
	ids := db.Model(&entity.Account{}).Select("id").Where("NOT is_simulation")
	if f.MemberID > 0 {
		ids = ids.Where("member_id=?", f.MemberID)
	}
	q := memberFilter(db.Model(&entity.Transaction{}), f).Where("account_id IN (?)", ids)
	if f.Type != "" {
		q = q.Where("tx_type=?", f.Type)
	}
	return page[entity.Transaction](q, f)
}

func (s *Service) Transfers(ctx context.Context, f Filter) ([]entity.Transfer, int64, error) {
	return page[entity.Transfer](memberFilter(s.db.WithContext(ctx).Model(&entity.Transfer{}), f), f)
}

func (s *Service) Logs(ctx context.Context, f Filter) ([]entity.AdminOperationLog, int64, error) {
	q := timeRange(s.db.WithContext(ctx).Model(&entity.AdminOperationLog{}), f)
	if f.AdminID > 0 {
		q = q.Where("admin_id=?", f.AdminID)
	}
	if f.Action != "" {
		q = q.Where("action=?", f.Action)
	}
	return page[entity.AdminOperationLog](q, f)
}

func (s *Service) Request(ctx context.Context, kind string, id int64) (entity.FundRequest, error) {
	var row entity.FundRequest
	err := s.db.WithContext(ctx).Where("kind=?", kind).First(&row, id).Error
	return row, err
}
