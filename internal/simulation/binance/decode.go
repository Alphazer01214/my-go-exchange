package binance

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"github.com/shopspring/decimal"
)

func parseDepth(symbol string, p packet) (int64, entity.Plate, entity.Plate, error) {
	var d struct {
		Seq  int64               `json:"lastUpdateId"`
		Bids [][]decimal.Decimal `json:"bids"`
		Asks [][]decimal.Decimal `json:"asks"`
	}
	bid := entity.Plate{Symbol: symbol, Side: constant.PlateSideBid, Timestamp: p.received}
	ask := entity.Plate{Symbol: symbol, Side: constant.PlateSideAsk, Timestamp: p.received}
	if err := json.Unmarshal(p.Data, &d); err != nil {
		return 0, bid, ask, err
	}
	if d.Seq <= 0 || d.Bids == nil || d.Asks == nil {
		return 0, bid, ask, errors.New("incomplete depth")
	}
	levels := func(plate *entity.Plate, rows [][]decimal.Decimal) error {
		plate.Items = make([]entity.PlateItem, 0, len(rows))
		for i, row := range rows {
			if len(row) != 2 || !row[0].IsPositive() || !row[1].IsPositive() {
				return errors.New("invalid depth level")
			}
			if i > 0 {
				cmp := row[0].Cmp(rows[i-1][0])
				if (plate.Side == constant.PlateSideBid && cmp >= 0) || (plate.Side == constant.PlateSideAsk && cmp <= 0) {
					return errors.New("unsorted depth")
				}
			}
			plate.Items = append(plate.Items, entity.PlateItem{Price: row[0], Amount: row[1]})
		}
		return nil
	}
	if err := levels(&bid, d.Bids); err != nil {
		return 0, bid, ask, err
	}
	if err := levels(&ask, d.Asks); err != nil {
		return 0, bid, ask, err
	}
	if len(d.Bids) > 0 && len(d.Asks) > 0 && d.Bids[0][0].GreaterThanOrEqual(d.Asks[0][0]) {
		return 0, bid, ask, errors.New("crossed depth")
	}
	return d.Seq, bid, ask, nil
}

func parseTrade(local, remote string, data []byte) (entity.TradeEvent, error) {
	var t struct {
		Symbol string          `json:"s"`
		ID     int64           `json:"t"`
		Time   int64           `json:"T"`
		Price  decimal.Decimal `json:"p"`
		Qty    decimal.Decimal `json:"q"`
	}
	if err := json.Unmarshal(data, &t); err != nil {
		return entity.TradeEvent{}, err
	}
	if !strings.EqualFold(t.Symbol, remote) || t.ID <= 0 || t.Time <= 0 || !t.Price.IsPositive() || !t.Qty.IsPositive() {
		return entity.TradeEvent{}, errors.New("invalid Binance trade")
	}
	return entity.TradeEvent{Symbol: local, Seq: t.ID, TradeID: fmt.Sprintf("binance:%s:%d", remote, t.ID), CreatedAt: t.Time, Price: t.Price, Amount: t.Qty, Turnover: t.Price.Mul(t.Qty)}, nil
}

// Binance uses case-sensitive single-letter keys. Map lookup avoids encoding/json
// treating O (open time) as o (open price) and T (close time) as t.
func bar(symbol string, obj map[string]json.RawMessage) (entity.KLine, error) {
	k := entity.KLine{Symbol: symbol, Period: constant.KlinePeriod1m}
	for key, dst := range map[string]*decimal.Decimal{"o": &k.Open, "c": &k.Close, "h": &k.High, "l": &k.Low, "v": &k.Volume, "q": &k.Turnover} {
		if err := json.Unmarshal(obj[key], dst); err != nil {
			return k, err
		}
	}
	if !k.Low.IsPositive() || k.Low.GreaterThan(decimal.Min(k.Open, k.Close)) || k.High.LessThan(decimal.Max(k.Open, k.Close)) || k.Volume.IsNegative() || k.Turnover.IsNegative() {
		return k, errors.New("invalid Binance OHLCV")
	}
	return k, nil
}

func parseTicker(local, remote string, data []byte) (*entity.Ticker, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	var symbol string
	var ts int64
	if json.Unmarshal(obj["s"], &symbol) != nil || !strings.EqualFold(symbol, remote) || json.Unmarshal(obj["E"], &ts) != nil || ts <= 0 {
		return nil, errors.New("invalid ticker")
	}
	k, err := bar(local, obj)
	if err != nil {
		return nil, err
	}
	return &entity.Ticker{Symbol: local, Open: k.Open.InexactFloat64(), Close: k.Close.InexactFloat64(), High: k.High.InexactFloat64(), Low: k.Low.InexactFloat64(), Volume: k.Volume.InexactFloat64(), Turnover: k.Turnover.InexactFloat64(), Change: k.Close.Sub(k.Open).InexactFloat64(), UpdateAt: ts}, nil
}

func parseKLine(local, remote string, data []byte) (*entity.KLine, error) {
	var msg struct {
		Symbol string                     `json:"s"`
		K      map[string]json.RawMessage `json:"k"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	k, err := bar(local, msg.K)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(msg.Symbol, remote) || string(msg.K["i"]) != "\"1m\"" || json.Unmarshal(msg.K["t"], &k.OpenAt) != nil || k.OpenAt <= 0 {
		return nil, errors.New("invalid kline")
	}
	return &k, nil
}
