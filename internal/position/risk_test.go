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
