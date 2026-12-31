package tradebot

import (
	"context"
	"fmt"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

type allocation struct {
	Asset    string
	Spot     decimal.Decimal
	Contract decimal.Decimal
}

type accountStatus struct {
	Funding  bool `json:"funding_opened"`
	Spot     bool `json:"spot_opened"`
	Contract bool `json:"contract_opened"`
}

func validateAllocations(plans []allocation) error {
	seen := make(map[string]bool)
	for _, plan := range plans {
		if plan.Asset == "" || seen[plan.Asset] || plan.Spot.IsNegative() || plan.Contract.IsNegative() ||
			!plan.Spot.Add(plan.Contract).IsPositive() || plan.Contract.IsPositive() && plan.Asset != constant.ContractAsset {
			return fmt.Errorf("invalid initial_funds allocation for %q", plan.Asset)
		}
		seen[plan.Asset] = true
	}
	return nil
}

func (u *user) prepare(ctx context.Context) (bool, error) {
	var state accountStatus
	if err := u.call(ctx, "/accounts/status", nil, &state); err != nil {
		return false, err
	}
	if !state.Funding || !state.Spot {
		if err := u.call(ctx, "/accounts/open", object{"accepted": true, "agreement_version": constant.AccountAgreementVersion}, &state); err != nil {
			return false, err
		}
	}
	if !state.Contract {
		if err := u.call(ctx, "/accounts/contract/open", object{"accepted": true, "agreement_version": constant.ContractAgreementVersion}, &state); err != nil {
			return false, err
		}
	}
	if !state.Funding || !state.Spot || !state.Contract {
		return false, fmt.Errorf("account opening incomplete")
	}
	balances := map[string]map[string]entity.Account{}
	for _, kind := range []string{constant.AccountTypeSpot, constant.AccountTypeContract, constant.AccountTypeFunding} {
		var list struct{ Accounts []entity.Account }
		if err := u.call(ctx, "/accounts?type="+kind, nil, &list); err != nil {
			return false, err
		}
		balances[kind] = map[string]entity.Account{}
		for _, a := range list.Accounts {
			if a.MemberID != u.s.Member.ID || a.IsSimulation || a.Type != kind {
				return false, fmt.Errorf("unexpected account identity")
			}
			balances[kind][a.Asset] = a
		}
	}
	ready := true
	for _, plan := range u.b.c.InitialFunds {
		asset := plan.Asset
		funding := balances[constant.AccountTypeFunding][asset]
		spot := balances[constant.AccountTypeSpot][asset]
		contract := balances[constant.AccountTypeContract][asset]
		if !funding.Enable || plan.Spot.IsPositive() && !spot.Enable || plan.Contract.IsPositive() && !contract.Enable {
			return false, fmt.Errorf("missing or disabled %s account", asset)
		}
		// Never top up an existing trading balance. Stable IDs let a retry
		// complete an interrupted initial transfer without posting a second leg.
		needSpot := plan.Spot.IsPositive() && spot.Balance.IsZero()
		needContract := plan.Contract.IsPositive() && contract.Balance.IsZero()
		if !needSpot && !needContract {
			continue
		}
		required := decimal.Zero
		if needSpot {
			required = required.Add(plan.Spot)
		}
		if needContract {
			required = required.Add(plan.Contract)
		}
		if funding.Available.LessThan(required) {
			if !funding.Balance.IsZero() || !spot.Balance.IsZero() || !contract.Balance.IsZero() {
				ready = false
				continue
			}
			var request entity.FundRequest
			if err := u.call(ctx, "/accounts/deposit", object{"asset": asset, "amount": required.String(), "client_id": "initial-deposit-" + asset}, &request); err != nil {
				return false, err
			}
			switch request.Status {
			case constant.FundStatusPending:
				ready = false
				continue
			case constant.FundStatusRejected:
				return false, fmt.Errorf("%s deposit %d rejected", asset, request.ID)
			case constant.FundStatusCompleted:
				// An old receipt does not prove that the funds remain available.
				ready = false
				continue
			default:
				return false, fmt.Errorf("unexpected deposit status %q", request.Status)
			}
		}
		if needSpot {
			if err := u.allocate(ctx, asset, constant.AccountTypeSpot, plan.Spot); err != nil {
				return false, err
			}
		}
		if needContract {
			if err := u.allocate(ctx, asset, constant.AccountTypeContract, plan.Contract); err != nil {
				return false, err
			}
		}
	}
	return ready, nil
}

func (u *user) allocate(ctx context.Context, asset, kind string, amount decimal.Decimal) error {
	return u.call(ctx, "/accounts/transfer", object{"client_id": "initial-" + kind + "-" + asset,
		"from_type": constant.AccountTypeFunding, "to_type": kind, "asset": asset, "amount": amount.String()}, nil)
}
