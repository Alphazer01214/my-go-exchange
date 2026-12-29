package tradebot

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"my-go-exchange/internal/constant"
)

type object = map[string]any
type apiError struct {
	code int
	msg  string
}

func (e *apiError) Error() string { return fmt.Sprintf("%d %s", e.code, e.msg) }

func status(err error) int {
	var e *apiError
	if errors.As(err, &e) {
		return e.code
	}
	return 0
}

type limiter struct {
	sync.Mutex
	next time.Time
	rate int
}

func (l *limiter) wait(ctx context.Context) error {
	l.Lock()
	start := l.next
	l.next = maxTime(time.Now(), start).Add(time.Second / time.Duration(l.rate))
	l.Unlock()
	if d := time.Until(start); d > 0 {
		return pause(ctx, d)
	}
	return ctx.Err()
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

type session struct {
	Token   string
	Refresh string `json:"refresh_token"`
	TTL     int64  `json:"expires_in_ms"`
	Renew   time.Time
	Member  struct {
		ID       int64
		Username string
	}
}

func (u *user) credentials() string {
	h := hmac.New(sha256.New, u.b.seed)
	h.Write([]byte(u.name))
	return fmt.Sprintf("%x", h.Sum(nil))
}

func (u *user) auth(ctx context.Context, create bool) error {
	var next session
	file := stateDir + "/" + u.name + ".json"
	if u.s.Refresh != "" {
		if err := u.b.request(ctx, "", "/member/refresh", object{"refresh_token": u.s.Refresh}, &next); err == nil {
			next.Member = u.s.Member
		} else if status(err) != 401 {
			return err
		}
	}
	if next.Token == "" {
		password := u.credentials()
		if create && u.s.Member.ID == 0 {
			err := u.b.request(ctx, "", "/member/register", object{"username": u.name, "email": u.name + "@example.test", "password": password}, &next)
			if err != nil && status(err) != 409 {
				return err
			}
		}
		if next.Token == "" {
			if err := u.b.request(ctx, "", "/member/login", object{"account": u.name, "password": password}, &next); err != nil {
				return err
			}
		}
	}
	if next.Member.Username != u.name || next.Member.ID < 1 || next.Token == "" || next.Refresh == "" || next.TTL <= 0 {
		return errors.New("invalid session")
	}
	next.Renew = time.Now().Add(time.Duration(next.TTL) * time.Millisecond * time.Duration(80+u.id%10) / 100)
	u.s = next
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0600)
}

func (u *user) call(ctx context.Context, path string, in, out any) error {
	if time.Now().After(u.s.Renew) {
		if err := u.auth(ctx, false); err != nil {
			return err
		}
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	path += sep + "is_sim=false"
	for i := 0; i < 3; i++ {
		err := u.b.request(ctx, u.s.Token, path, in, out)
		if err == nil || ctx.Err() != nil {
			return err
		}
		code := status(err)
		if i == 2 {
			return err
		}
		if code == 401 {
			if err = u.auth(ctx, false); err != nil {
				return err
			}
			continue
		}
		if code != 0 && code != 429 && code != 500 && code != 502 && code != 504 {
			return err
		}
		if err = pause(ctx, time.Duration(100<<i)*time.Millisecond); err != nil {
			return err
		}
	}
	return errors.New("retry exhausted")
}

func (b *bot) url(path string) string {
	port := constant.PortMarket
	route, _, _ := strings.Cut(path, "?")
	switch strings.Split(route, "/")[1] {
	case "member":
		port = constant.PortMember
	case "accounts":
		port = constant.PortAccount
	case "exchange":
		port = constant.PortExchangeAPI
	}
	return "http://" + b.c.Host + ":" + port + constant.APIPrefix + path
}

func (b *bot) request(ctx context.Context, token, path string, in, out any) (err error) {
	method := "GET"
	var body []byte
	if in != nil {
		method = "POST"
		body, err = json.Marshal(in)
		if err != nil {
			return err
		}
	}
	if strings.HasPrefix(path, "/exchange/order/place/") {
		if err = b.orders.wait(ctx); err != nil {
			return err
		}
	}
	if err = b.requests.wait(ctx); err != nil {
		return err
	}
	select {
	case b.pool <- struct{}{}:
		defer func() { <-b.pool }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Stop scheduling immediately, but allow already dispatched writes to
	// return their acknowledgement before the final report and cleanup.
	// The HTTP client's timeout still bounds this wait.
	if method == "POST" && strings.HasPrefix(path, "/exchange/order/") {
		ctx = context.WithoutCancel(ctx)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.url(path), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if strings.HasPrefix(path, "/accounts/test/fund?") {
		req.Header.Set("X-Test-Fund-Key", b.key)
	}
	start := time.Now()
	defer func() {
		if ctx.Err() == nil {
			b.metrics.record(path, time.Since(start), err)
		}
	}()
	res, err := b.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != 200 || !strings.HasPrefix(path, "/market/") {
		var r struct {
			Code    int
			Message string
			Data    json.RawMessage
		}
		if err = json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if res.StatusCode != 200 || r.Code != 0 {
			return &apiError{res.StatusCode, r.Message}
		}
		raw = r.Data
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}
