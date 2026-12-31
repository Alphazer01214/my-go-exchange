package tradebot

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"
)

const stateDir = ".local/tradebot"

type profile struct{ Users, Orders, Requests, Speed int }

type config struct {
	Profile, Host string
	Profiles      map[string]profile
	Seed          int64
	Workers       int `yaml:"bootstrap_workers"`
	MaxOpen       int `yaml:"max_open"`
	Inflight      int `yaml:"max_inflight"`
	Ramp, Report  time.Duration
	Markets       []marketConfig
	InitialFunds  []allocation `yaml:"initial_funds"`
}

type marketConfig struct {
	Symbol, Type   string
	Anchor, Weight int
}

type bot struct {
	c                config
	users            []*user
	pool             chan struct{}
	http             *http.Client
	seed             []byte
	requests, orders limiter
	metrics          metrics
	marketsLive      []*market
	speed            int
}

type user struct {
	b    *bot
	id   int
	name string
	s    session
	state
}

func Run(ctx context.Context, path, mode, which string, duration, ramp time.Duration) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var c config
	if err = yaml.Unmarshal(data, &c); err != nil {
		return err
	}
	if which == "" {
		which = c.Profile
	}
	p := c.Profiles[which]
	if ramp >= 0 {
		c.Ramp = ramp
	} else if p.Users < 1000 {
		c.Ramp = c.Ramp * time.Duration(p.Users) / 1000
	}
	if p.Users < 1 || p.Users > 1000 || p.Requests < 1 || p.Orders < 1 || c.Inflight < 1 || c.MaxOpen < 1 || c.Workers < 1 || duration < 0 || c.Ramp < 0 || c.Report <= 0 || len(c.Markets) == 0 || (c.Host != "127.0.0.1" && c.Host != "localhost") {
		return errors.New("invalid local profile")
	}
	switch mode {
	case "init", "run", "cancel", "status", "close-positions":
	default:
		return errors.New("unknown mode")
	}
	create := mode == "init" || mode == "run"
	if create {
		if err := validateAllocations(c.InitialFunds); err != nil {
			return err
		}
	}
	if err = os.MkdirAll(stateDir, 0700); err != nil {
		return err
	}
	const secret = stateDir + "/seed"
	seed, err := os.ReadFile(secret)
	if os.IsNotExist(err) {
		// Preserve the identity of installations created before the dist layout.
		seed, err = os.ReadFile(".scratch/tradebot/seed")
		if create && os.IsNotExist(err) {
			seed = make([]byte, 32)
			_, err = rand.Read(seed)
		}
		if err != nil {
			return err
		}
		if err = os.WriteFile(secret, seed, 0600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if len(seed) != 32 {
		return errors.New("invalid credential seed")
	}
	transport := &http.Transport{MaxIdleConns: c.Inflight * 4, MaxIdleConnsPerHost: c.Inflight, IdleConnTimeout: time.Minute}
	defer transport.CloseIdleConnections()
	b := &bot{c: c, seed: seed, pool: make(chan struct{}, c.Inflight), http: &http.Client{Timeout: 15 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	b.speed = max(1, p.Speed)
	b.requests.rate = p.Requests
	b.orders.rate = p.Orders
	for i := 1; i <= p.Users; i++ {
		u := &user{b: b, id: i, name: fmt.Sprintf("tradebot%04d", i)}
		b.users = append(b.users, u)
	}
	log.Printf("mode=%s profile=%s users=%d", mode, which, p.Users)
	var ready, waiting atomic.Int64
	err = b.each(ctx, c.Workers, func(ctx context.Context, u *user) error {
		data, _ := os.ReadFile(stateDir + "/" + u.name + ".json")
		if json.Unmarshal(data, &u.s) != nil || u.s.Member.Username != u.name {
			u.s = session{}
		}
		if u.s.Token == "" || time.Now().After(u.s.Renew) {
			if err := u.auth(ctx, create); err != nil {
				return err
			}
		}
		var me struct {
			ID       int64
			Username string
		}
		if err := u.call(ctx, "/member/me", nil, &me); err != nil {
			return err
		}
		if me.Username != u.name || me.ID != u.s.Member.ID {
			return errors.New("unexpected user")
		}
		if create {
			ok, err := u.prepare(ctx)
			if err != nil {
				return err
			}
			if !ok {
				waiting.Add(1)
				return nil
			}
		}
		if n := ready.Add(1); n%100 == 0 || int(n) == p.Users {
			log.Printf("ready=%d/%d", n, p.Users)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if n := waiting.Load(); n > 0 {
		log.Printf("ready=%d/%d awaiting funding=%d", ready.Load(), p.Users, n)
		if mode == "run" {
			return errors.New("trading not started: review pending deposits and available balances, then retry")
		}
	}
	if mode == "init" {
		return nil
	}
	return b.execute(ctx, mode, duration)
}

func (b *bot) each(parent context.Context, n int, fn func(context.Context, *user) error) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	jobs := make(chan *user, len(b.users))
	for _, u := range b.users {
		jobs <- u
	}
	close(jobs)
	for i := 0; i < n; i++ {
		wg.Go(func() {
			for u := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := fn(ctx, u); err != nil {
					once.Do(func() { first = fmt.Errorf("%s: %w", u.name, err); cancel() })
					return
				}
			}
		})
	}
	wg.Wait()
	if first != nil {
		return first
	}
	return parent.Err()
}
