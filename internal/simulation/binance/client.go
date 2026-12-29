package binance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/simulation"

	"github.com/gorilla/websocket"
)

type Client struct {
	endpoint string
	sink     simulation.Service
	symbols  map[string]string
}

func New(endpoint string, sink simulation.Service) *Client {
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), sink: sink}
}

var pair = regexp.MustCompile(constant.BinancePairPattern)

// Subscribe configures the local spot symbols before Start.
func (c *Client) Subscribe(ctx context.Context, symbols []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(symbols) == 0 {
		return errors.New("binance: no symbols configured")
	}
	pairs := make(map[string]string)
	for _, symbol := range symbols {
		if !pair.MatchString(symbol) {
			return fmt.Errorf("invalid symbol %q", symbol)
		}
		remote := strings.ToLower(strings.ReplaceAll(symbol, "/", ""))
		if _, exists := pairs[remote]; exists {
			return fmt.Errorf("duplicate Binance symbol %s", remote)
		}
		pairs[remote] = symbol
	}
	c.symbols = pairs
	return nil
}

func (c *Client) Start(ctx context.Context) error {
	u, err := url.Parse(c.endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "wss" && u.Scheme != "ws") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return errors.New("invalid Binance websocket endpoint")
	}
	if len(c.symbols) == 0 || c.sink.Bus == nil {
		return errors.New("binance: missing subscription or publisher")
	}
	var wg sync.WaitGroup
	for remote, local := range c.symbols {
		wg.Go(func() {
			delay := constant.BinanceRetryDelay
			var lastSeq, lastTrade int64
			for ctx.Err() == nil {
				start := time.Now()
				err := c.stream(ctx, remote, local, &lastSeq, &lastTrade)
				if ctx.Err() != nil {
					return
				}
				if time.Since(start) > constant.BinanceRetryResetAfter {
					delay = constant.BinanceRetryDelay
				}
				log.Printf("binance %s: %v, reconnect in %s", local, err, delay)
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
				delay = min(delay*2, constant.BinanceMaxRetryDelay)
			}
		})
	}
	wg.Wait()
	return nil
}

type packet struct {
	Stream   string          `json:"stream"`
	Data     json.RawMessage `json:"data"`
	received int64
}

func (c *Client) stream(ctx context.Context, remote, local string, lastSeq, lastTrade *int64) error {
	prefix := remote + "@"
	streams := []string{prefix + constant.BinanceDepthStream, prefix + constant.BinanceTradeStream, prefix + constant.BinanceTickerStream, prefix + constant.BinanceKlineStream}
	addr := c.endpoint + "/stream?streams=" + strings.Join(streams, "/")
	dial := *websocket.DefaultDialer
	dial.HandshakeTimeout = constant.BinanceHandshakeTimeout
	conn, resp, err := dial.DialContext(ctx, addr, nil)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
			return fmt.Errorf("handshake %s: %w", resp.Status, err)
		}
		return err
	}
	log.Printf("binance spot connected: %s -> %s", remote, local)
	conn.SetReadLimit(constant.BinanceReadLimit)
	// Timestamp at the socket, before Kafka backpressure. Disconnect on overflow
	// instead of treating delayed depth as a fresh executable quote.
	frames := make(chan packet, constant.BinanceQueueSize)
	stopped := make(chan error, 1)
	go func() {
		defer close(frames)
		for {
			var p packet
			conn.SetReadDeadline(time.Now().Add(constant.BinanceReadTimeout))
			if err := conn.ReadJSON(&p); err != nil {
				stopped <- err
				return
			}
			p.received = time.Now().UnixMilli()
			select {
			case frames <- p:
			default:
				stopped <- errors.New("market feed backlog")
				return
			}
		}
	}()
	defer conn.Close()
	ticker := time.NewTicker(constant.BinanceFlushInterval)
	defer ticker.Stop()
	batch := entity.ExternalMarket{Symbol: local}
	flush := func() error {
		if len(batch.Trades) == 0 && batch.Ticker == nil && batch.KLine == nil {
			return nil
		}
		if err := c.sink.Market(ctx, batch); err != nil {
			return err
		}
		if n := len(batch.Trades); n > 0 {
			*lastTrade = batch.Trades[n-1].Seq
		}
		batch = entity.ExternalMarket{Symbol: local}
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := flush(); err != nil {
				return err
			}
		case p, ok := <-frames:
			if !ok {
				if err := flush(); err != nil {
					return err
				}
				return <-stopped
			}
			switch p.Stream {
			case streams[0]:
				seq, bid, ask, err := parseDepth(local, p)
				if err != nil {
					return err
				}
				if seq <= *lastSeq {
					continue
				}
				if time.Now().UnixMilli()-p.received > constant.BinanceMaxBacklog.Milliseconds() {
					return errors.New("stale Binance depth")
				}
				if err := c.sink.Depth(ctx, constant.MarketSourceBinance, seq, bid, ask); err != nil {
					return err
				}
				*lastSeq = seq
			case streams[1]:
				trade, err := parseTrade(local, remote, p.Data)
				if err != nil {
					return err
				}
				prev := *lastTrade
				if n := len(batch.Trades); n > 0 {
					prev = batch.Trades[n-1].Seq
				}
				if trade.Seq <= prev {
					continue
				}
				batch.Trades = append(batch.Trades, trade)
				if len(batch.Trades) >= constant.BinanceTradeBatchSize {
					if err := flush(); err != nil {
						return err
					}
				}
			case streams[2]:
				t, err := parseTicker(local, remote, p.Data)
				if err != nil {
					return err
				}
				batch.Ticker = t
			case streams[3]:
				k, err := parseKLine(local, remote, p.Data)
				if err != nil {
					return err
				}
				if batch.KLine != nil && k.OpenAt != batch.KLine.OpenAt {
					if err := flush(); err != nil {
						return err
					}
				}
				batch.KLine = k
			default:
				return fmt.Errorf("unexpected stream %q", p.Stream)
			}
		}
	}
}
