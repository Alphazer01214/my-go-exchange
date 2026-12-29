package tradebot

import (
	"log"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type metrics struct {
	sync.Mutex
	times                                     []int64
	counts                                    map[string]int
	prints, active, outstanding, participants atomic.Int64
	slow                                      atomic.Bool
}

func (m *metrics) record(path string, d time.Duration, err error) {
	m.Lock()
	defer m.Unlock()
	if m.counts == nil {
		m.counts = map[string]int{}
	}
	m.times = append(m.times, d.Milliseconds())
	place := strings.HasPrefix(path, "/exchange/order/place/")
	if place {
		m.counts["submitted"]++
	}
	if err != nil {
		m.counts["errors"]++
		if e, ok := err.(*apiError); ok {
			m.counts[strings.Split(path, "?")[0]+" "+e.Error()]++
		} else {
			m.counts["transport/decode"]++
		}
		if status(err) == 0 || status(err) >= 500 || status(err) == 429 {
			m.counts["overload"]++
		}
	} else if place {
		m.counts["accepted"]++
		m.counts[strings.Split(strings.TrimPrefix(path, "/exchange/order/place/"), "?")[0]]++
	} else if strings.HasPrefix(path, "/exchange/order/cancel?") {
		m.counts["cancel"]++
	}
}

func (m *metrics) report(from time.Time) {
	m.Lock()
	times, c := m.times, m.counts
	m.times = nil
	m.counts = nil
	m.Unlock()
	if len(times) == 0 {
		return
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	n := len(times)
	sec := time.Since(from).Seconds()
	m.slow.Store(c["overload"]*100 > n*3 || times[n*95/100] > 1000)
	log.Printf("window=%.2fs active=%d http/s=%.1f submit/s=%.1f accepted/s=%.1f participants=%d open_estimate=%d market_prints=%d p50/p95/p99=%d/%d/%dms errors=%.2f%% counts=%v", sec, m.active.Load(), float64(n)/sec, float64(c["submitted"])/sec, float64(c["accepted"])/sec, m.participants.Load(), m.outstanding.Load(), m.prints.Swap(0), times[n/2], times[n*95/100], times[n*99/100], 100*float64(c["errors"])/float64(n), c)
}
