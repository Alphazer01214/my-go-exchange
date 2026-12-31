package account

import "my-go-exchange/internal/entity"

type WithdrawReq struct {
	Channel  string `json:"channel"`
	Asset    string `json:"asset"`
	Amount   string `json:"amount"`
	IsSim    bool   `json:"is_sim"`
	Address  string `json:"address"`
	ClientID string `json:"client_id"`
}
type DepositReq struct {
	Channel  string `json:"channel"`
	ClientID string `json:"client_id"`
	Asset    string `json:"asset"`
	Amount   string `json:"amount"`
	IsSim    bool   `json:"is_sim"`
}

type OpenAccountReq struct {
	Accepted         bool   `json:"accepted"`
	AgreementVersion string `json:"agreement_version"`
}

type AccountStatus struct {
	FundingOpened    bool                    `json:"funding_opened"`
	SpotOpened       bool                    `json:"spot_opened"`
	ContractOpened   bool                    `json:"contract_opened"`
	SimulationOpened bool                    `json:"simulation_opened"`
	Openings         []entity.AccountOpening `json:"openings"`
}

type TransferReq struct {
	ClientID string `json:"client_id"`
	FromType string `json:"from_type"`
	ToType   string `json:"to_type"`
	Asset    string `json:"asset"`
	Amount   string `json:"amount"`
	IsSim    bool   `json:"is_sim"`
}
