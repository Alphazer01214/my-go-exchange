package entity

import "github.com/shopspring/decimal"

type Admin struct {
	ID       int64  `json:"id"`

}

// AdminAccount all fee will be collected to this account
type AdminAccount struct {
	ID int64 `gorm:"primaryKey" json:"id"`

	Balance decimal.Decimal `gorm:"numeric(38,18)" json:"balance"`
}