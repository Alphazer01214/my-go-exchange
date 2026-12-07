package position

import (
	"errors"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"testing"

	"github.com/shopspring/decimal"
)

func dec(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func checkDecimal(t *testing.T, name string, got, want decimal.Decimal) {
	t.Helper()
	if !got.Equal(want) {
		t.Errorf("%s = %s, want %s", name, got, want)
	}
}

func buyOrder(leverage string) *entity.Order {
	return &entity.Order{
		PositionSide: constant.PositionSideLong,
		OrderSide:    constant.OrderSideBuy,
		Leverage:     decimal.RequireFromString(leverage),
	}
}

func sellOrder(leverage string) *entity.Order {
	return &entity.Order{
		PositionSide: constant.PositionSideLong,
		OrderSide:    constant.OrderSideSell,
		Leverage:     decimal.RequireFromString(leverage),
	}
}

func trade(amount, price string) *entity.TradeEvent {
	a := decimal.RequireFromString(amount)
	p := decimal.RequireFromString(price)
	return &entity.TradeEvent{
		Price:    p,
		Amount:   a,
		Turnover: p.Mul(a),
	}
}

// 开多：无仓位时创建，数量=成交量，开仓均价=成交价，保证金=成交额/杠杆
func TestApplyFillOpenLong(t *testing.T) {
	pos := &entity.Position{PositionSide: constant.PositionSideLong}
	if err := applyFill(pos, buyOrder("10"), trade("2", "100")); err != nil {
		t.Fatal(err)
	}
	checkDecimal(t, "amount", pos.Amount, dec(t, "2"))
	checkDecimal(t, "entry", pos.EntryPrice, dec(t, "100"))
	checkDecimal(t, "margin", pos.Margin, dec(t, "20"))
	checkDecimal(t, "realized", pos.RealizedPnl, decimal.Zero)
}

// 加多：开仓均价按成交量加权，保证金累加
func TestApplyFillAddLong(t *testing.T) {
	pos := &entity.Position{
		PositionSide: constant.PositionSideLong,
		Amount:       decimal.RequireFromString("1"),
		EntryPrice:   decimal.RequireFromString("100"),
		Margin:       decimal.RequireFromString("10"),
	}
	if err := applyFill(pos, buyOrder("10"), trade("1", "200")); err != nil {
		t.Fatal(err)
	}
	checkDecimal(t, "amount", pos.Amount, dec(t, "2"))
	checkDecimal(t, "entry", pos.EntryPrice, dec(t, "150"))
	checkDecimal(t, "margin", pos.Margin, dec(t, "30"))
}

// 减多：已实现盈亏 = (成交价-开仓均价)*数量，保证金按比例释放
func TestApplyFillReduceLong(t *testing.T) {
	pos := &entity.Position{
		PositionSide: constant.PositionSideLong,
		Amount:       decimal.RequireFromString("2"),
		EntryPrice:   decimal.RequireFromString("150"),
		Margin:       decimal.RequireFromString("30"),
	}
	if err := applyFill(pos, sellOrder("10"), trade("1", "180")); err != nil {
		t.Fatal(err)
	}
	checkDecimal(t, "amount", pos.Amount, dec(t, "1"))
	checkDecimal(t, "margin", pos.Margin, dec(t, "15"))
	checkDecimal(t, "realized", pos.RealizedPnl, dec(t, "30"))
}

// 清多：数量归零时清空开仓均价与保证金，已实现盈亏累计保留
func TestApplyFillCloseLongAll(t *testing.T) {
	pos := &entity.Position{
		PositionSide: constant.PositionSideLong,
		Amount:       decimal.RequireFromString("1"),
		EntryPrice:   decimal.RequireFromString("100"),
		Margin:       decimal.RequireFromString("10"),
		RealizedPnl:  decimal.RequireFromString("30"),
	}
	if err := applyFill(pos, sellOrder("10"), trade("1", "90")); err != nil {
		t.Fatal(err)
	}
	checkDecimal(t, "amount", pos.Amount, decimal.Zero)
	checkDecimal(t, "entry", pos.EntryPrice, decimal.Zero)
	checkDecimal(t, "margin", pos.Margin, decimal.Zero)
	checkDecimal(t, "realized", pos.RealizedPnl, dec(t, "20")) // 30 + (90-100)*1
}

// 开空：卖出加空仓
func TestApplyFillOpenShort(t *testing.T) {
	pos := &entity.Position{PositionSide: constant.PositionSideShort}
	order := &entity.Order{
		PositionSide: constant.PositionSideShort,
		OrderSide:    constant.OrderSideSell,
		Leverage:     decimal.RequireFromString("5"),
	}
	if err := applyFill(pos, order, trade("2", "50")); err != nil {
		t.Fatal(err)
	}
	checkDecimal(t, "amount", pos.Amount, dec(t, "-2"))
	checkDecimal(t, "entry", pos.EntryPrice, dec(t, "50"))
	checkDecimal(t, "margin", pos.Margin, dec(t, "20"))
}

// 平空：已实现盈亏 = (开仓均价-成交价)*数量
func TestApplyFillReduceShort(t *testing.T) {
	pos := &entity.Position{
		PositionSide: constant.PositionSideShort,
		Amount:       decimal.RequireFromString("-2"),
		EntryPrice:   decimal.RequireFromString("50"),
		Margin:       decimal.RequireFromString("20"),
	}
	order := &entity.Order{
		PositionSide: constant.PositionSideShort,
		OrderSide:    constant.OrderSideBuy,
		Leverage:     decimal.RequireFromString("5"),
	}
	if err := applyFill(pos, order, trade("1", "40")); err != nil {
		t.Fatal(err)
	}
	checkDecimal(t, "amount", pos.Amount, dec(t, "-1"))
	checkDecimal(t, "margin", pos.Margin, dec(t, "10"))
	checkDecimal(t, "realized", pos.RealizedPnl, dec(t, "10")) // (50-40)*1
}

// 超额平仓：报错且仓位不变
func TestApplyFillInsufficientAmount(t *testing.T) {
	pos := &entity.Position{
		PositionSide: constant.PositionSideLong,
		Amount:       decimal.RequireFromString("1"),
		EntryPrice:   decimal.RequireFromString("100"),
		Margin:       decimal.RequireFromString("10"),
	}
	err := applyFill(pos, sellOrder("10"), trade("2", "90"))
	if !errors.Is(err, constant.ErrPositionInsufficientAmount) {
		t.Fatalf("err = %v, want %v", err, constant.ErrPositionInsufficientAmount)
	}
	checkDecimal(t, "amount", pos.Amount, dec(t, "1"))
	checkDecimal(t, "margin", pos.Margin, dec(t, "10"))
	checkDecimal(t, "realized", pos.RealizedPnl, decimal.Zero)
}

// 无仓位平仓：报错
func TestApplyFillCloseWithoutPosition(t *testing.T) {
	pos := &entity.Position{PositionSide: constant.PositionSideLong}
	err := applyFill(pos, sellOrder("10"), trade("1", "90"))
	if !errors.Is(err, constant.ErrPositionInsufficientAmount) {
		t.Fatalf("err = %v, want %v", err, constant.ErrPositionInsufficientAmount)
	}
}

// 杠杆无效：报错且仓位不变
func TestApplyFillInvalidLeverage(t *testing.T) {
	pos := &entity.Position{PositionSide: constant.PositionSideLong}
	err := applyFill(pos, buyOrder("0"), trade("1", "100"))
	if !errors.Is(err, constant.ErrPositionInvalidLeverage) {
		t.Fatalf("err = %v, want %v", err, constant.ErrPositionInvalidLeverage)
	}
	checkDecimal(t, "amount", pos.Amount, decimal.Zero)
}

// 成交量必须为正
func TestApplyFillInvalidAmount(t *testing.T) {
	pos := &entity.Position{PositionSide: constant.PositionSideLong}
	if err := applyFill(pos, buyOrder("10"), trade("0", "100")); !errors.Is(err, constant.ErrInvalidNumber) {
		t.Fatalf("err = %v, want %v", err, constant.ErrInvalidNumber)
	}
}
