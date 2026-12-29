package market

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func TestStreamAccess(t *testing.T) {
	cfg := &config.Config{}
	cfg.JWTConfig.Secret = "websocket-test-only"
	hub := NewHub()
	router := gin.New()
	NewApi(cfg, nil, hub).RegisterRoutes(router)
	server := httptest.NewServer(router)
	defer server.Close()
	address := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/market/ws"
	dial := func(headers http.Header) *websocket.Conn {
		conn, _, err := websocket.DefaultDialer.Dial(address, headers)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		return conn
	}
	send := func(c *websocket.Conn, req websocketReq, want string) {
		t.Helper()
		if err := c.WriteJSON(req); err != nil {
			t.Fatal(err)
		}
		var got websocketReq
		if err := c.ReadJSON(&got); err != nil || got.Op != want || got.Token != "" {
			t.Fatalf("want %s, got %s (%v)", want, got.Op, err)
		}
	}
	token := func(id int64, ttl time.Duration) string {
		raw, err := auth.GenerateToken(cfg.JWTConfig.Secret, id, constant.RoleUser, ttl)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	sub := func(topic string) websocketReq { return websocketReq{Op: "subscribe", Args: []string{topic}} }
	if _, resp, err := websocket.DefaultDialer.Dial(address, http.Header{"Origin": {"https://unrelated.invalid"}}); err == nil || resp == nil || resp.StatusCode != 403 {
		t.Fatal("foreign origin accepted")
	}
	anonymous := dial(http.Header{"Origin": {server.URL}})
	send(anonymous, sub("ticker:BTC/USDT"), "subscribed")
	hub.Broadcast("ticker:BTC/USDT", 123)
	var event struct {
		Topic string
		Data  int
	}
	if err := anonymous.ReadJSON(&event); err != nil || event.Data != 123 || event.Topic != "ticker:BTC/USDT" {
		t.Fatal(event, err)
	}
	for _, topic := range []string{"order:0", "order:7", "order:x", "kline:BTC/USDT:5m", "other:any"} {
		send(anonymous, sub(topic), "denied")
	}
	send(anonymous, websocketReq{Op: "auth", Token: token(7, -time.Minute)}, "unauthorized")
	send(anonymous, websocketReq{Op: "auth", Token: token(7, time.Minute)}, "authenticated")
	send(anonymous, sub("order:7"), "subscribed")
	send(anonymous, sub("order:8"), "denied")
	send(anonymous, websocketReq{Op: "auth", Token: token(8, time.Minute)}, "unauthorized")
	peer := dial(http.Header{"Authorization": {"Bearer " + token(8, time.Minute)}})
	send(peer, sub("order:8"), "subscribed")
	send(peer, sub("order:7"), "denied")
	hub.Broadcast("order:7", 777)
	if err := anonymous.ReadJSON(&event); err != nil || event.Topic != "order:7" || event.Data != 777 {
		t.Fatal(event, err)
	}
	send(peer, websocketReq{Op: "ping"}, "pong")
	send(anonymous, websocketReq{Op: "unsubscribe", Args: []string{"order:7"}}, "unsubscribed")
	hub.Broadcast("order:7", 888)
	send(anonymous, websocketReq{Op: "ping"}, "pong")
	short := dial(nil)
	send(short, websocketReq{Op: "auth", Token: token(9, 2*time.Second)}, "authenticated")
	if _, _, err := short.ReadMessage(); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Fatalf("connection survived expiry: %v", err)
	}
}
