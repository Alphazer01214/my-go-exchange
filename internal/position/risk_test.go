package position

import (
	"testing"

	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

func TestMarkFreshnessBoundaries(t *testing.T) {
	now := int64(10000)
	inst := entity.Instrument{MarkPrice: decimal.NewFromInt(100)}
	for age, want := range map[int64]bool{-1001: false, -1000: true, 3000: true, 3001: false} {
		inst.MarkAt = now - age
		if got := Fresh(&inst, now); got != want {
			t.Errorf("mark age %d ms: got %v, want %v", age, got, want)
		}
	}
}

func TestTransferable(t *testing.T) {
	d := decimal.NewFromInt
	a := entity.Account{Enable: true, Available: d(60), Frozen: d(10), Margin: d(20), Balance: d(90)}
	rules := map[string]*entity.Instrument{"ETHUSDT": {MarkAt: 10000, MarkPrice: d(100), MaintenanceMarginRate: decimal.New(5, -3)}}
	pos := func(price, margin int64, mode string) entity.Position {
		return entity.Position{Symbol: "ETHUSDT", EntryPrice: d(price), Amount: d(1), Margin: d(margin), MarginMode: mode}
	}
	for _, tc := range []struct {
		name      string
		positions []entity.Position
		want      string
	}{
		{"no positions", nil, "60"},
		{"positive pnl", []entity.Position{pos(80, 20, "cross")}, "60"},
		{"cross loss", []entity.Position{pos(105, 20, "cross")}, "55"},
		{"mixed pnl", []entity.Position{pos(90, 10, "cross"), pos(110, 10, "cross")}, "50"},
		{"isolated loss", []entity.Position{pos(105, 20, "isolated")}, "60"},
		{"isolated breach", []entity.Position{pos(120, 20, "isolated")}, "0"},
		{"maintenance boundary", []entity.Position{pos(100, 0, "cross")}, "59.499999999999999999"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Transferable(&a, tc.positions, rules, 10000)
			if err != nil || got.String() != tc.want {
				t.Fatalf("got %s, %v; want %s", got, err, tc.want)
			}
			for _, p := range tc.positions {
				if !p.MarkPrice.IsZero() {
					t.Fatal("changed caller's position snapshot")
				}
			}
		})
	}
}
