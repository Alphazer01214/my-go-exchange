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

type FundRequest struct {
	ID         int64           `json:"id"`
	MemberID   int64           `json:"member_id"`
	AccountID  int64           `json:"account_id"`
	ClientID   string          `json:"client_id"`
	Kind       string          `json:"kind"`
	Asset      string          `json:"asset"`
	Amount     decimal.Decimal `json:"amount"`
	Address    string          `json:"address,omitempty"`
	Status     string          `json:"status"`
	CreatedAt  int64           `json:"created_at" gorm:"autoCreateTime:false"`
	ReviewerID *int64          `json:"reviewer_id,omitempty"`
	ReviewedAt *int64          `json:"reviewed_at,omitempty"`
	Reason     string          `json:"reason,omitempty"`
}

func (FundRequest) TableName() string { return "accounts.fund_request" }

type AccountOpening struct {
	MemberID         int64   `gorm:"primaryKey;autoIncrement:false" json:"member_id"`
	AccountType      string  `gorm:"primaryKey" json:"account_type"`
	Status           string  `json:"status"`
	AgreementVersion *string `json:"agreement_version,omitempty"`
	OpenedAt         int64   `json:"opened_at"`
	UpdatedAt        int64   `json:"updated_at" gorm:"autoUpdateTime:false"`
}

func (AccountOpening) TableName() string { return "accounts.account_opening" }

// Transfer describes a completed, fee-free transfer. Both balances are
// captured at commit so a retry returns the same receipt after later trades.
type Transfer struct {
	ID            int64           `gorm:"primaryKey" json:"id"`
	MemberID      int64           `json:"member_id"`
	ClientID      string          `json:"client_id"`
	FromAccountID int64           `json:"from_account_id"`
	ToAccountID   int64           `json:"to_account_id"`
	FromType      string          `json:"from_type"`
	ToType        string          `json:"to_type"`
	Asset         string          `json:"asset"`
	Amount        decimal.Decimal `json:"amount"`
	FromAvailable decimal.Decimal `json:"from_available"`
	ToAvailable   decimal.Decimal `json:"to_available"`
	Status        string          `json:"status"`
	CreatedAt     int64           `gorm:"autoCreateTime:milli" json:"created_at"`
}

func (Transfer) TableName() string { return "accounts.transfer" }
