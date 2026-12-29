package market

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// The reverse proxy must preserve Host. Native clients may omit Origin.
var upgrader = websocket.Upgrader{
	ReadBufferSize: constant.WSBufferSize, WriteBufferSize: constant.WSBufferSize,
	CheckOrigin: func(r *http.Request) bool {
		if len(r.Header.Values("Origin")) == 0 {
			return true
		}
		origin, err := url.Parse(r.Header.Get("Origin"))
		return err == nil && (origin.Scheme == "http" || origin.Scheme == "https") && strings.EqualFold(origin.Host, r.Host)
	},
}

type Client struct {
	conn *websocket.Conn
	send chan []byte
	done chan struct{}
	// The reader owns identity and subscriptions. Authentication is one-way:
	// switching members requires a fresh connection, with a fresh send queue.
	memberID int64
	expiry   *time.Timer
	topics   map[string]struct{}
}

func (c *Client) bind(claim *auth.Claim) {
	c.memberID = claim.Subject
	c.expiry = time.AfterFunc(time.Until(claim.ExpiresAt.Time), func() { c.conn.Close() })
}

func (c *Client) enqueue(msg []byte) {
	select {
	case c.send <- msg:
	default:
		// Force a resync instead of silently dropping order changes for a slow reader.
		c.conn.Close()
	}
}
func (c *Client) reply(op string, args []string) {
	b, _ := json.Marshal(websocketReq{Op: op, Args: args})
	c.enqueue(b)
}
func (c *Client) read(h *Hub, secret string) {
	c.conn.SetReadLimit(constant.WSReadLimit)
	c.conn.SetReadDeadline(time.Now().Add(constant.WSPongWait))
	c.conn.SetPongHandler(func(string) error { return c.conn.SetReadDeadline(time.Now().Add(constant.WSPongWait)) })
	for {
		var req websocketReq
		if err := c.conn.ReadJSON(&req); err != nil {
			return
		}
		switch req.Op {
		case constant.WSAuth:
			claim, err := auth.ParseToken(req.Token, secret)
			if err != nil || claim.Role != constant.RoleUser || c.memberID != 0 {
				c.reply(constant.WSUnauthorized, nil)
				continue
			}
			c.bind(claim)
			c.reply(constant.WSAuthenticated, nil)
		case constant.WSSub, constant.WSSubscribe:
			if h.Subscribe(c, req.Args) {
				c.reply(constant.WSSubscribed, req.Args)
			} else {
				c.reply(constant.WSDenied, req.Args)
			}
		case constant.WSUnsub, constant.WSUnsubscribe:
			h.Unsubscribe(c, req.Args)
			c.reply(constant.WSUnsubscribed, req.Args)
		case constant.WSPing:
			c.reply(constant.WSPong, nil)
		default:
			c.reply(constant.WSUnsupported, nil)
		}
	}
}
func (c *Client) write() {
	ticker := time.NewTicker(constant.WSPingInterval)
	defer ticker.Stop()
	defer c.conn.Close()
	for {
		select {
		case <-c.done:
			return
		case msg := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(constant.WSWriteWait))
			if c.conn.WriteMessage(websocket.TextMessage, msg) != nil {
				return
			}
		case <-ticker.C:
			if c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(constant.WSWriteWait)) != nil {
				return
			}
		}
	}
}

type Hub struct {
	mu     sync.RWMutex
	topics map[string]map[*Client]struct{}
}

func NewHub() *Hub { return &Hub{topics: make(map[string]map[*Client]struct{})} }

func allowedTopic(topic string, memberID int64) bool {
	kind, symbol, ok := strings.Cut(topic, ":")
	if !ok {
		return false
	}
	switch kind {
	case constant.WSOrder:
		return memberID > 0 && symbol == strconv.FormatInt(memberID, 10)
	case constant.WSKline:
		var valid bool
		symbol, valid = strings.CutSuffix(symbol, constant.WSKlineSuffix)
		if !valid {
			return false
		}
	case constant.WSTicker, constant.WSPlate, constant.WSTrade, constant.WSMark:
	default:
		return false
	}
	return len(symbol) <= constant.MaxSymbolLength && marketSymbol.MatchString(symbol)
}

// Reject the entire batch if any topic is invalid or forbidden.
func (h *Hub) Subscribe(c *Client, topics []string) bool {
	if len(topics) == 0 || len(topics) > constant.WSMaxTopics {
		return false
	}
	added := make(map[string]struct{})
	for _, topic := range topics {
		if !allowedTopic(topic, c.memberID) {
			return false
		}
		if _, ok := c.topics[topic]; !ok {
			added[topic] = struct{}{}
		}
	}
	if len(c.topics)+len(added) > constant.WSMaxTopics {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for topic := range added {
		if h.topics[topic] == nil {
			h.topics[topic] = make(map[*Client]struct{})
		}
		h.topics[topic][c] = struct{}{}
		c.topics[topic] = struct{}{}
	}
	return true
}
func (h *Hub) Unsubscribe(c *Client, topics []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, topic := range topics {
		delete(h.topics[topic], c)
		if len(h.topics[topic]) == 0 {
			delete(h.topics, topic)
		}
		delete(c.topics, topic)
	}
}
func (h *Hub) Broadcast(topic string, data any) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if len(h.topics[topic]) == 0 {
		return
	}
	payload, err := json.Marshal(gin.H{"topic": topic, "data": data})
	if err != nil {
		return
	}
	for client := range h.topics[topic] {
		client.enqueue(payload)
	}
}

func (a *Api) websocket(ctx *gin.Context) {
	secret := a.cfg.JWTConfig.Secret
	c := &Client{send: make(chan []byte, constant.WSSendQueueSize), done: make(chan struct{}), topics: make(map[string]struct{})}
	// Preserve Bearer authentication for existing non-browser clients.
	var claim *auth.Claim
	var err error
	if ctx.GetHeader(constant.AuthorizationHeader) != "" {
		claim, err = auth.ParseToken(httpx.GetToken(ctx), secret)
		if err != nil || claim.Role != constant.RoleUser {
			httpx.Fail(ctx, constant.CodeUnauthorized, "invalid credentials")
			return
		}
	}
	c.conn, err = upgrader.Upgrade(ctx.Writer, ctx.Request, nil)
	if err != nil {
		return
	}
	defer c.conn.Close()
	if claim != nil {
		c.bind(claim)
	}
	go c.write()
	c.read(a.hub, secret)
	if c.expiry != nil {
		c.expiry.Stop()
	}
	close(c.done)
	topics := make([]string, 0, len(c.topics))
	for topic := range c.topics {
		topics = append(topics, topic)
	}
	a.hub.Unsubscribe(c, topics)
}
