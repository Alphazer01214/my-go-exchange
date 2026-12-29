package settlement

import (
	"testing"
	"time"

	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

func TestInternalPrint(t *testing.T) {
	now := time.Now().UnixMilli()
	good := entity.TradeEvent{TradeID: "t", Symbol: "ETH/USDT", BuyOrderID: "a", SellOrderID: "b", Price: decimal.NewFromInt(3000), Amount: decimal.NewFromInt(1), Turnover: decimal.NewFromInt(3000), CreatedAt: now}
	stale, future, wrong, invalid := good, good, good, good
	stale.CreatedAt -= 3001
	future.CreatedAt += 1001
	wrong.Symbol = "ETHUSDT"
	invalid.Amount = decimal.Zero
	batch := []entity.TradeEvent{stale, future, wrong, invalid}
	if latestPrint(batch, good.Symbol, now) != nil {
		t.Fatal("accepted invalid mark")
	}
	batch = append(batch, good, stale)
	if v := latestPrint(batch, good.Symbol, now); v == nil || v.CreatedAt != now {
		t.Fatal("missing print")
	}
}
