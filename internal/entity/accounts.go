package entity

import "github.com/shopspring/decimal"

type Account struct {
	Deficit      decimal.Decimal `gorm:"type:numeric(38,18)" json:"deficit"`
	ID           int64           `gorm:"primaryKey" json:"id"`
	MemberID     int64           `json:"member_id"`
	Type         string          `json:"type"`                     // spot, contract
	Asset        string          `gorm:"varchar(32)" json:"asset"` // BTC, USDT
	IsSimulation bool            `gorm:"default:false" json:"is_simulation"`

	Balance   decimal.Decimal `gorm:"type:numeric(38,18)" json:"balance"`
	Available decimal.Decimal `gorm:"type:numeric(38,18)" json:"available"`
	Frozen    decimal.Decimal `gorm:"type:numeric(38,18)" json:"frozen"`
	Margin    decimal.Decimal `gorm:"type:numeric(38,18)" json:"margin"`

	Enable    bool  `gorm:"default:true" json:"enable"`
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

func (Account) TableName() string {
	return "accounts.account"
}

// Transaction 账户流水, deposit, withdraw, exchange
type Transaction struct {
	ID        int64 `gorm:"primaryKey" json:"id"`
	MemberID  int64 `json:"member_id"`
	AccountID int64 `json:"account_id"`
	// AssetID  int64 `json:"asset_id"`
	Asset  string `json:"asset"`
	TxType string `json:"tx_type"` // deposit, withdraw, exchange

	Amount    decimal.Decimal `gorm:"type:numeric(38,18)" json:"amount"`
	Fee       decimal.Decimal `gorm:"type:numeric(38,18)" json:"fee"`
	Balance   decimal.Decimal `gorm:"type:numeric(38,18)" json:"balance"`
	Message   string          `json:"message"`
	Remark    string          `json:"remark"`
	Status    string          `json:"status"` // pending, completed, cancelled, failed
	CreatedAt int64           `json:"created_at"`
}

func (Transaction) TableName() string {
	return "accounts.transaction"
}

type Withdrawal struct {
	ID        int64           `gorm:"primaryKey" json:"id"`
	MemberID  int64           `json:"member_id"`
	AccountID int64           `json:"account_id"`
	Asset     string          `gorm:"varchar(32)" json:"asset"` // BTC, USDT
	Amount    decimal.Decimal `gorm:"type:numeric(38,18)" json:"amount"`
	Fee       decimal.Decimal `gorm:"type:numeric(38,18)" json:"fee"`
	Arrive    decimal.Decimal `gorm:"type:numeric(38,18)" json:"arrive"`
	Address   string          `json:"address"`
	Txid      string          `json:"txid"`
	Message   string          `json:"message"`
	Status    string          `json:"status"` // pending, completed, cancelled, failed
}

func (Withdrawal) TableName() string {
	return "accounts.withdrawal"
}
