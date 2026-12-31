package admin

import (
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

type ReviewReq struct {
	Reason string `json:"reason"`
	Kind   string `json:"-"`
}

type LoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type PasswordReq struct {
	Current string `json:"current_password"`
	New     string `json:"new_password"`
}

type Session struct {
	Admin       entity.Admin `json:"admin"`
	Token       string       `json:"token"`
	ExpiresInMS int64        `json:"expires_in_ms"`
}

type MemberSummary struct {
	ID          int64                   `json:"id"`
	Username    string                  `json:"username"`
	Email       string                  `json:"email"`
	CreatedAt   int64                   `json:"created_at"`
	LastLoginAt int64                   `json:"last_login_at"`
	Openings    []entity.AccountOpening `gorm:"-" json:"openings"`
}

type DailyTotal struct {
	Asset  string          `json:"asset"`
	Kind   string          `json:"kind"`
	Count  int64           `json:"count"`
	Amount decimal.Decimal `json:"amount"`
}

type Dashboard struct {
	Members            int64        `json:"members"`
	PendingDeposits    int64        `json:"pending_deposits"`
	PendingWithdrawals int64        `json:"pending_withdrawals"`
	DayStart           int64        `json:"day_start"`
	Today              []DailyTotal `json:"today"`
}

type Filter struct {
	MemberID, AdminID, Start, End       int64
	Asset, Status, Search, Action, Type string
	Page, Size                          int
}
