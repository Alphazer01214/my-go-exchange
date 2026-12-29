package settlement

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/position"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The existing quote feed contains the receive time before Kafka transport.
// Never advance the mark with stale data, an empty book or an older snapshot.
func (s *Service) handleMark(ctx context.Context, _, value any) error {
	var q entity.Quote
	if err := json.Unmarshal(value.([]byte), &q); err != nil {
		return err
	}
	age := time.Now().UnixMilli() - q.Timestamp
	if q.Source != constant.MarketSourceBinance || q.Seq <= 0 ||
		age > constant.QuoteMaxAge.Milliseconds() || age < -constant.QuoteClockSkew.Milliseconds() ||
		!q.BidPrice.IsPositive() ||
		!q.BidAmount.IsPositive() || !q.AskAmount.IsPositive() || !q.AskPrice.GreaterThan(q.BidPrice) {
		return nil
	}
	for symbol, index := range s.cfg.Exchange.Indexes {
		if q.Symbol != index || s.cfg.Internal(index) {
			continue
		}
		mark := q.BidPrice.Add(q.AskPrice).DivRound(decimal.NewFromInt(2), constant.DecimalScale)
		if err := s.db.WithContext(ctx).Model(&entity.Instrument{}).Where("symbol=? AND type=? AND mark_at<?", symbol, constant.InstrumentTypePerpetual, q.Timestamp).
			UpdateColumns(map[string]any{"mark_price": mark, "mark_at": q.Timestamp}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) runRisk(ctx context.Context) {
	timer := time.NewTicker(constant.RiskScanInterval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := s.db.WithContext(ctx).Transaction(s.riskCycle); err != nil {
				log.Printf("perpetual risk cycle: %v", err)
			}
		}
	}
}

// One consistent snapshot of settled positions. Locking the instrument rows
// serializes funding epochs across workers, including restarts.
func (s *Service) riskCycle(tx *gorm.DB) error {
	var rules []entity.Instrument
	lock := clause.Locking{Strength: "UPDATE"}
	if err := tx.Clauses(lock).Where("type=? AND symbol IN ?", constant.InstrumentTypePerpetual, s.cfg.Exchange.Symbols).Order("symbol").Find(&rules).Error; err != nil {
		return err
	}
	insts := make(map[string]*entity.Instrument)
	for i := range rules {
		r := &rules[i]
		if s.cfg.Perpetual(r.Symbol) {
			insts[r.Symbol] = r
		}
	}
	if len(insts) == 0 {
		return nil
	}
	var open []entity.Order
	if err := tx.Clauses(lock).Where("instrument_type=? AND NOT is_simulation AND fee_rate IS NOT NULL AND status IN ?",
		constant.InstrumentTypePerpetual, []string{constant.OrderStatusNew, constant.OrderStatusPartial}).Order("id").Find(&open).Error; err != nil {
		return err
	}
	var accounts []entity.Account
	if err := tx.Clauses(lock).Where("type=? AND NOT is_simulation", constant.AccountTypeContract).Order("id").Find(&accounts).Error; err != nil {
		return err
	}
	byID := map[int64]*entity.Account{}
	for i := range accounts {
		byID[accounts[i].ID] = &accounts[i]
	}
	var positions []entity.Position
	if err := tx.Clauses(lock).Where("amount<>0").Order("account_id,id").Find(&positions).Error; err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, inst := range insts {
		if !position.Fresh(inst, now) {
			continue
		}
		if err := fund(tx, inst, positions, byID, now); err != nil {
			return err
		}
	}
	// Group once while holding the risk snapshot instead of rescanning the
	// entire order book for every account.
	positionsByAccount := make(map[int64][]entity.Position)
	ordersByAccount := make(map[int64][]entity.Order)
	for _, p := range positions {
		positionsByAccount[p.AccountID] = append(positionsByAccount[p.AccountID], p)
	}
	for _, o := range open {
		ordersByAccount[o.AccountID] = append(ordersByAccount[o.AccountID], o)
	}
	for i := range accounts {
		a := &accounts[i]
		owned, orders := positionsByAccount[a.ID], ordersByAccount[a.ID]
		stale := false
		for _, p := range owned {
			if !position.Fresh(insts[p.Symbol], now) {
				stale = true
				break
			}
		}
		if stale {
			for _, o := range orders {
				if !position.IsReduce(&o) {
					if err := cancelRisk(tx, &o); err != nil {
						return err
					}
				}
			}
			continue
		}
		risk := position.Assess(a, owned, insts)
		crossBreach := risk.Equity.LessThanOrEqual(risk.Maintenance)
		for j := range owned {
			p := &owned[j]
			inst := insts[p.Symbol]
			breach := crossBreach
			if p.MarginMode == constant.MarginModeIsolated {
				maintenance := position.Revalue(p, inst)
				breach = p.Margin.Add(p.UnrealizedPnl).LessThanOrEqual(maintenance)
			}
			p.Liquidating = p.Liquidating || breach
			if err := tx.Model(p).Select("mark_price", "liquidation_price", "unrealized_pnl", "liquidating", "margin").UpdateColumns(p).Error; err != nil {
				return err
			}
		}
		for _, o := range orders {
			if !position.IsReduce(&o) && (!position.Fresh(insts[o.Symbol], now) || crossBreach || a.Deficit.IsPositive()) {
				if err := cancelRisk(tx, &o); err != nil {
					return err
				}
			}
		}
		for j := range owned {
			p := &owned[j]
			if !p.Liquidating {
				continue
			}
			waiting := false
			for _, o := range orders {
				// Opposite-side user orders could otherwise block a forced close via self-trade prevention.
				same := o.Symbol == p.Symbol && o.PositionSide == p.PositionSide
				if o.OrderType == constant.OrderTypeLiquidation {
					if same {
						waiting = true
					}
					continue
				}
				if o.Symbol != p.Symbol && (p.MarginMode != constant.MarginModeCross || o.PositionMarginMode != constant.MarginModeCross) {
					continue
				}
				waiting = true
				if err := cancelRisk(tx, &o); err != nil {
					return err
				}
			}
			if !waiting {
				if err := liquidate(tx, a, p, insts[p.Symbol], now); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Use the first fresh mark and the settled positions at the period boundary.
// No historical charges are reconstructed from a later position snapshot.
func fund(tx *gorm.DB, inst *entity.Instrument, positions []entity.Position, accounts map[int64]*entity.Account, now int64) error {
	interval := int64(inst.FundingInterval) * time.Second.Milliseconds()
	if interval <= 0 {
		return fmt.Errorf("invalid funding interval for %s", inst.Symbol)
	}
	epoch := now / interval * interval
	if epoch <= inst.LastFundingAt {
		return nil
	}
	previous := inst.LastFundingAt
	if err := tx.Model(inst).UpdateColumn("last_funding_at", epoch).Error; err != nil {
		return err
	}
	if previous == 0 || epoch-previous != interval || now-epoch > constant.FundingGracePeriod.Milliseconds() {
		if previous != 0 {
			log.Printf("funding gap %s %d -> %d; reconcile before backfill", inst.Symbol, previous, epoch)
		}
		return nil
	}
	if inst.FundingFeeRate.IsZero() {
		return nil
	}
	// Round cumulative signed amounts so the final transfer sums exactly to zero.
	sum, posted := decimal.Zero, decimal.Zero
	for i := range positions {
		p := &positions[i]
		if p.Symbol != inst.Symbol {
			continue
		}
		a := accounts[p.AccountID]
		if a == nil || a.Asset != inst.SettleAsset {
			return constant.ErrSettlementInconsistent
		}
		sum = sum.Sub(p.Amount.Mul(inst.MarkPrice).Mul(inst.FundingFeeRate))
		delta := sum.Round(constant.DecimalScale).Sub(posted)
		posted = posted.Add(delta)
		oldDeficit := a.Deficit
		if p.MarginMode == constant.MarginModeIsolated {
			applied := decimal.Max(p.Margin.Neg(), delta)
			p.Margin = p.Margin.Add(applied)
			a.Margin = a.Margin.Add(applied)
			a.Deficit = a.Deficit.Add(applied.Sub(delta))
		} else {
			a.Available = a.Available.Add(delta)
			if a.Available.IsNegative() {
				take := decimal.Min(a.Available.Neg(), p.Margin)
				a.Available = a.Available.Add(take)
				a.Margin = a.Margin.Sub(take)
				p.Margin = p.Margin.Sub(take)
			}
		}
		if err := tx.Model(p).UpdateColumn("margin", p.Margin).Error; err != nil {
			return err
		}
		key := fmt.Sprintf("%s:%s:%d", inst.Symbol, p.PositionSide, epoch)
		if err := postContract(tx, a, constant.TxTypeFunding, key, delta, decimal.Zero, oldDeficit, epoch); err != nil {
			return err
		}
	}
	if !sum.IsZero() {
		return fmt.Errorf("unbalanced open interest %s: %w", inst.Symbol, constant.ErrSettlementInconsistent)
	}
	return nil
}

func cancelRisk(tx *gorm.DB, o *entity.Order) error {
	if o.OrderType == constant.OrderTypeLiquidation || o.CancelRemainAmount != nil {
		return nil
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entity.OrderCommand{Topic: constant.TopicCancelOrder, OrderID: o.OrderID}).Error
}

func liquidate(tx *gorm.DB, a *entity.Account, p *entity.Position, inst *entity.Instrument, now int64) error {
	var recent int64
	if err := tx.Model(&entity.Order{}).Where("account_id=? AND symbol=? AND position_side=? AND order_type=? AND created_at>?", a.ID, p.Symbol, p.PositionSide, constant.OrderTypeLiquidation, now-constant.LiquidationRetryInterval.Milliseconds()).Count(&recent).Error; err != nil {
		return err
	}
	if recent > 0 {
		return nil
	}
	if !inst.PriceTick.IsPositive() || !inst.MaxVolume.IsPositive() {
		return constant.ErrSettlementInconsistent
	}
	// Protected IOC: keep the position flagged and retry on the next cycle
	// if there is no real counterparty within five percent of the mark.
	price := inst.MarkPrice.Mul(decimal.New(constant.LiquidationSellPercent, constant.PercentExponent))
	side, rate := constant.OrderSideSell, inst.SellFeeRate
	if p.Amount.IsNegative() {
		side, rate = constant.OrderSideBuy, inst.BuyFeeRate
		price = inst.MarkPrice.Mul(decimal.New(constant.LiquidationBuyPercent, constant.PercentExponent))
		price = price.Sub(price.Mod(inst.PriceTick))
	} else if rem := price.Mod(inst.PriceTick); rem.IsPositive() {
		price = price.Sub(rem).Add(inst.PriceTick)
	}
	qty := decimal.Min(p.Amount.Abs(), inst.MaxVolume)
	if !price.IsPositive() || rate.IsNegative() || !rate.LessThan(decimal.NewFromInt(1)) {
		return constant.ErrSettlementInconsistent
	}
	o := entity.Order{OrderID: uuid.NewString(), AccountID: a.ID, MemberID: a.MemberID, Symbol: p.Symbol,
		InstrumentType: constant.InstrumentTypePerpetual, OrderType: constant.OrderTypeLiquidation, OrderSide: side, PositionSide: p.PositionSide,
		PositionMarginMode: p.MarginMode, Leverage: p.Leverage, Price: price, BaseAmount: qty, QuoteAmount: qty.Mul(price).Round(constant.DecimalScale),
		RemainAmount: qty, Status: constant.OrderStatusNew, FeeRate: &rate, CreatedAt: now, UpdatedAt: now}
	if err := tx.Create(&o).Error; err != nil {
		return err
	}
	return tx.Create(&entity.OrderCommand{OrderID: o.OrderID, Topic: constant.TopicPlaceOrder}).Error
}

// Price discovery follows the matching engine independently of ledger lag.
// A replay cannot extend the original print's lifetime.
func (s *Service) handleInternalMark(ctx context.Context, key, value any) error {
	source := string(key.([]byte))
	if !s.cfg.SupportsSpot(source, false) {
		return nil
	}
	var trades []entity.TradeEvent
	if err := json.Unmarshal(value.([]byte), &trades); err != nil {
		return nil
	} // legacy cancel
	tr := latestPrint(trades, source, time.Now().UnixMilli())
	if tr == nil {
		return nil
	}
	for sym, index := range s.cfg.Exchange.Indexes {
		if index == source {
			if err := s.db.WithContext(ctx).Model(&entity.Instrument{}).Where("symbol=? AND type=? AND mark_at<?", sym, constant.InstrumentTypePerpetual, tr.CreatedAt).UpdateColumns(map[string]any{"mark_price": tr.Price, "mark_at": tr.CreatedAt}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func latestPrint(trades []entity.TradeEvent, source string, now int64) *entity.TradeEvent {
	var latest *entity.TradeEvent
	for i := range trades {
		t := &trades[i]
		age := now - t.CreatedAt
		if t.Symbol != source || t.TradeID == "" || t.BuyOrderID == "" || t.SellOrderID == "" || t.BuyOrderID == t.SellOrderID ||
			age > constant.QuoteMaxAge.Milliseconds() || age < -constant.QuoteClockSkew.Milliseconds() ||
			!t.Price.IsPositive() || !t.Amount.IsPositive() || !t.Turnover.IsPositive() || !t.Price.Mul(t.Amount).Round(constant.DecimalScale).Equal(t.Turnover) {
			continue
		}
		if latest == nil || t.CreatedAt >= latest.CreatedAt {
			latest = t
		}
	}
	return latest
}
