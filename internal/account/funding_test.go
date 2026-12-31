package account

import (
	"errors"
	"testing"

	"my-go-exchange/internal/constant"
)

func TestInvalidFundRequests(t *testing.T) {
	s := &Service{}
	for _, amount := range []string{"", "0", "-1", "1e3", "NaN", "1.0000000000000000001", "100000000000000000000"} {
		if _, err := s.Deposit(t.Context(), 1, DepositReq{Asset: "USDT", Amount: amount, ClientID: "d1"}); !errors.Is(err, constant.ErrInvalidFundRequest) {
			t.Fatal(amount, err)
		}
	}
	if _, err := s.Deposit(t.Context(), 1, DepositReq{Asset: "USDT", Amount: "1", ClientID: "d1", IsSim: true}); !errors.Is(err, constant.ErrInvalidFundRequest) {
		t.Fatal(err)
	}
	for _, req := range []WithdrawReq{
		{Asset: "USDT", Amount: "1", ClientID: "w1", Address: " "},
		{Asset: "USDT", Amount: "1", ClientID: "w1", Address: "test", IsSim: true},
		{Asset: "USDT", Amount: "1", Address: "test"},
	} {
		if _, err := s.Withdraw(t.Context(), 1, req); !errors.Is(err, constant.ErrInvalidFundRequest) {
			t.Fatal(err)
		}
	}
}
