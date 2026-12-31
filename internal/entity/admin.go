package entity

import "github.com/shopspring/decimal"

type Admin struct {
	ID           int64  `gorm:"primaryKey" json:"id"`
	Username     string `json:"username"`
	SessionHash  string `json:"-"`
	PasswordHash string `json:"-"`
	Enabled      bool   `json:"enabled"`
}

func (Admin) TableName() string { return "exchange_admin.admin" }

type AdminOperationLog struct {
	ID        int64  `gorm:"primaryKey" json:"id"`
	AdminID   int64  `json:"admin_id"`
	Action    string `json:"action"`
	RequestID *int64 `json:"request_id,omitempty"`
	Reason    string `json:"reason,omitempty"`
	CreatedAt int64  `gorm:"autoCreateTime:milli" json:"created_at"`
}

func (AdminOperationLog) TableName() string { return "exchange_admin.operation_log" }

// AdminAccount all fee will be collected to this account
type AdminAccount struct {
	ID int64 `gorm:"primaryKey" json:"id"`

	Balance decimal.Decimal `gorm:"numeric(38,18)" json:"balance"`
}
