package entity

import "github.com/shopspring/decimal"

type BlockchainAsset struct {
	ID     int64  `gorm:"primaryKey" json:"id"`
	Name   string `gorm:"varchar(128)" json:"name"` // Bitcoin
	Symbol string `json:"symbol"`                   // BTC
	Type   string `json:"type"`                     // Crypto, Fiat

	Decimals int  `json:"decimals"` // 精度
	Enabled  bool `json:"enabled"`
}

type BlockchainAccount struct {
	ID       int64 `gorm:"primaryKey" json:"id"`
	MemberID int64 `json:"member_id"`
	AssetID  int64 `json:"asset_id"`

	Address string          `gorm:"size:128" json:"address"`
	Balance decimal.Decimal `gorm:"type:numeric(38,18)" json:"balance"`
	Frozen  decimal.Decimal `gorm:"type:numeric(38,18)" json:"frozen"`

	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

// Records

const (
	BlockchainTransactionExchange string = "exchange"
	BlockchainTransactionDeposit  string = "deposit"
	BlockchainTransactionWithdraw string = "withdraw"
)

// BlockchainTransaction 账户流水
type BlockchainTransaction struct {
	ID       int64 `gorm:"primaryKey" json:"id"`
	MemberID int64 `json:"member_id"`
	AssetID  int64 `json:"asset_id"`
	//Symbol    string `json:"symbol"`
	Type      string          `json:"type"`
	Amount    decimal.Decimal `gorm:"type:numeric(38,18)" json:"amount"`
	Fee       decimal.Decimal `gorm:"type:numeric(38,18)" json:"fee"`
	Balance   decimal.Decimal `gorm:"type:numeric(38,18)" json:"balance"`
	Remark    string          `gorm:"size:256" json:"remark"`
	CreatedAt int64           `json:"created_at"`
}

type BlockchainDepositRecord struct {
	ID            int64           `gorm:"primaryKey" json:"id"`
	MemberID      int64           `json:"member_id"`
	AssetID       int64           `json:"asset_id"`
	Address       string          `gorm:"size:128" json:"address"`
	Amount        decimal.Decimal `gorm:"type:numeric(38,18)" json:"amount"`
	Fee           decimal.Decimal `gorm:"type:numeric(38,18)" json:"fee"`
	Txid          string          `gorm:"size:128" json:"txid"`
	Height        int64           `json:"height"`
	Confirmations int64           `json:"confirmations"`
	Status        string          `json:"status"`

	CreatedAt int64 `json:"created_at"`
}

// BlockchainWithdrawRecord 链上取款记录
type BlockchainWithdrawRecord struct {
	ID            int64           `gorm:"primaryKey" json:"id"`
	MemberID      int64           `json:"member_id"`
	AssetID       int64           `json:"asset_id"`
	Address       string          `gorm:"size:128" json:"address"`
	Amount        decimal.Decimal `gorm:"type:numeric(38,18)" json:"amount"`
	Fee           decimal.Decimal `gorm:"type:numeric(38,18)" json:"fee"`
	ArrivedAmount decimal.Decimal `gorm:"type:numeric(38,18)" json:"arrived_amount"`
	Txid          string          `gorm:"size:128" json:"txid"`
	Status        string          `gorm:"size:16" json:"status"`
	Remark        string          `gorm:"size:256" json:"remark"`

	CreatedAt int64 `json:"created_at"`
}
