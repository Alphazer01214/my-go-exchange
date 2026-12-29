// Package tradebot submits ordinary spot orders to the exchange.
package tradebot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/exchange_api"
	"my-go-exchange/internal/platform/config"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Bot struct {
	svc          *exchange_api.Service
	inst         entity.Instrument
	maker, taker int64
	mid, qty     decimal.Decimal
}

func New(db *gorm.DB, cfg *config.Config, bus exchange_api.Publisher, symbol string, maker, taker int64, mid, qty decimal.Decimal) (*Bot, error) {
	if !cfg.SupportsSpot(symbol, false) {
		return nil, errors.New("tradebot requires an internal spot symbol")
	}
	var inst entity.Instrument
	if err := db.Where("symbol=? AND type=? AND enable AND enable_exchange", symbol, constant.InstrumentTypeSpot).First(&inst).Error; err != nil {
		return nil, err
	}
	if maker <= 0 || taker <= 0 || maker == taker || !inst.PriceTick.IsPositive() || !inst.AmountStep.IsPositive() ||
		mid.LessThanOrEqual(inst.PriceTick.Mul(decimal.NewFromInt(constant.TradebotMinMidTicks))) || !mid.Mod(inst.PriceTick).IsZero() ||
		!qty.IsPositive() || !qty.Mod(inst.AmountStep.Mul(decimal.NewFromInt(constant.TradebotTakerDivisor))).IsZero() ||
		qty.Div(decimal.NewFromInt(constant.TradebotTakerDivisor)).LessThan(inst.MinVolume) ||
		(inst.MaxVolume.IsPositive() && qty.Mul(decimal.NewFromInt(constant.TradebotLevels)).GreaterThan(inst.MaxVolume)) {
		return nil, errors.New("invalid bot members, price or amount for instrument")
	}
	for _, id := range []int64{maker, taker} {
		var count int64
		if err := db.Model(&entity.Account{}).Where("member_id=? AND type=? AND is_simulation=false AND enable AND asset IN ?", id, inst.Type, []string{inst.BaseAsset, inst.QuoteAsset}).Count(&count).Error; err != nil {
			return nil, err
		}
		if count != 2 {
			return nil, fmt.Errorf("member %d requires enabled spot accounts for %s and %s", id, inst.BaseAsset, inst.QuoteAsset)
		}
	}
	return &Bot{svc: exchange_api.NewService(db, cfg, bus), inst: inst, maker: maker, taker: taker, mid: mid, qty: qty}, nil
}

type quote struct {
	side       string
	price, qty decimal.Decimal
}

// Move the best quotes by one instrument tick every three rounds.
func (b *Bot) ladder(round int64) []quote {
	offset := round / constant.TradebotRoundsPerTick % (4 * constant.TradebotMaxOffsetTicks)
	if offset > 2*constant.TradebotMaxOffsetTicks {
		offset = 4*constant.TradebotMaxOffsetTicks - offset
	}
	var quotes []quote
	for level := int64(1); level <= constant.TradebotLevels; level++ {
		mid, distance := b.mid, constant.TradebotLevelTicks*level+constant.TradebotMaxOffsetTicks
		if level == 1 {
			mid = mid.Add(b.inst.PriceTick.Mul(decimal.NewFromInt(offset - constant.TradebotMaxOffsetTicks)))
			distance = constant.TradebotLevelTicks
		}
		gap := b.inst.PriceTick.Mul(decimal.NewFromInt(distance))
		qty := b.qty.Mul(decimal.NewFromInt(level))
		quotes = append(quotes, quote{constant.OrderSideBuy, mid.Sub(gap), qty}, quote{constant.OrderSideSell, mid.Add(gap), qty})
	}
	return quotes
}

func (b *Bot) place(id int64, q quote, clientID int64) error {
	amount := q.qty
	if q.side == constant.OrderSideBuy {
		amount = amount.Mul(q.price)
	}
	_, err := b.svc.Spot(id, exchange_api.PlaceSpotOrderReq{
		ClientID: clientID, Symbol: b.inst.Symbol, OrderSide: q.side, OrderType: constant.OrderTypeLimit,
		Price: q.price.String(), Amount: amount.String(), IsSim: false,
	})
	return err
}

// 只管理本策略的委托编号段，其他挂单仍有正常撮合优先级。
func (b *Bot) open(ctx context.Context, id int64) ([]entity.Order, error) {
	orders, err := b.svc.ListOpen(ctx, id, b.inst.Symbol, false)
	if err != nil {
		return nil, err
	}
	own := orders[:0]
	for _, o := range orders {
		if o.InstrumentType == constant.InstrumentTypeSpot && o.ClientID >= constant.TradebotClientBase && o.ClientID < constant.TradebotClientEnd {
			own = append(own, o)
		}
	}
	return own, nil
}

func (b *Bot) Step(ctx context.Context, now time.Time) error {
	round := now.UnixMilli() / constant.TradebotInterval.Milliseconds()
	firstID := constant.TradebotClientBase + round*constant.TradebotIDsPerRound
	quotes := b.ladder(round)
	open, err := b.open(ctx, b.maker)
	if err != nil {
		return err
	}
	var keep [constant.TradebotLevels * 2]bool
	pendingCancel := false
	for _, o := range open {
		found := false
		if now.Sub(time.UnixMilli(o.CreatedAt)) < constant.TradebotOrderLifetime {
			for i, q := range quotes {
				if !keep[i] && o.OrderSide == q.side && o.Price.Equal(q.price) {
					keep[i] = true
					found = true
					break
				}
			}
		}
		if !found {
			pendingCancel = true
			if err := b.svc.CancelOrder(b.maker, o.OrderID); err != nil {
				return err
			}
		}
	}
	leftovers, err := b.open(ctx, b.taker)
	if err != nil {
		return err
	}
	for _, o := range leftovers {
		if err := b.svc.CancelOrder(b.taker, o.OrderID); err != nil {
			return err
		}
	}
	// 等撤单完成再替换报价，避免新旧挂单同时冻结或机器人相互成交。
	if pendingCancel || len(leftovers) > 0 {
		return nil
	}
	for i, q := range quotes {
		if !keep[i] {
			if err := b.place(b.maker, q, firstID+int64(i)); err != nil {
				return err
			}
		}
	}
	// 每次最优档变化后的下一轮才放主动单。
	if round%constant.TradebotRoundsPerTick != 1 {
		return nil
	}
	// Stay one tick inside the maker quotes. Only better opposing prices can fill.
	q := quotes[1]
	q.side = constant.OrderSideBuy
	q.price = q.price.Sub(b.inst.PriceTick)
	if round%2 != 0 {
		q = quotes[0]
		q.side = constant.OrderSideSell
		q.price = q.price.Add(b.inst.PriceTick)
	}
	q.qty = q.qty.Div(decimal.NewFromInt(constant.TradebotTakerDivisor))
	return b.place(b.taker, q, firstID+constant.TradebotTakerOffset)
}

func (b *Bot) Run(ctx context.Context) {
	timer := time.NewTicker(constant.TradebotInterval)
	defer timer.Stop()
	for ctx.Err() == nil {
		if err := b.Step(ctx, time.Now()); err != nil {
			log.Printf("tradebot: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
	}
	if err := b.CancelOpen(); err != nil {
		log.Printf("tradebot shutdown: %v", err)
	}
}

// CancelOpen also supports cleanup after a process was stopped on Windows.
func (b *Bot) CancelOpen() error {
	var errs []error
	for _, id := range []int64{b.maker, b.taker} {
		orders, err := b.open(context.Background(), id)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, o := range orders {
			if err := b.svc.CancelOrder(id, o.OrderID); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, id := range []int64{b.maker, b.taker} {
		for {
			orders, err := b.open(ctx, id)
			if err != nil || len(orders) == 0 {
				if err != nil {
					return err
				}
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	return nil
}
