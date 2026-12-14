package market

import (
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/httpx"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize: 4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(*http.Request) bool {
		return true
	},
}

type websocketReq struct {
	Op string `json:"op"`
	Args []string `json:"args"`
}

type Client struct {
	conn *websocket.Conn
	send chan []byte
	topics map[string]struct{}
	mu sync.Mutex
	memberID int64
}

func newClient(conn *websocket.Conn, memberID int64) *Client {
	return &Client{
		conn:conn,
		send: make(chan []byte, 256),
		topics: make(map[string]struct{}),
		memberID: memberID,
	}
}

// func (c *Client)

type Hub struct {
	mu sync.RWMutex
	topics map[string]map[*Client]struct{}    // topic -> multiple clients，表示这些 clients 都订阅了这个 topic
}

func NewHub() *Hub {
	return &Hub{
		topics: make(map[string]map[*Client]struct{}),
	}
}

// Subscribe 
func (h *Hub) Subscribe(client *Client, topics []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, topic := range topics {
		if strings.HasPrefix(topic, "order:") {
			// order 需要鉴权。若不是该用户的 client 就跳过
			id, _ := strconv.ParseInt(strings.TrimPrefix(topic, "order:"), 10, 64)
			if id != client.memberID {
				continue
			}
		}
		subs := h.topics[topic]
		if subs == nil {
			subs = make(map[*Client]struct{})
			h.topics[topic] = subs
		}
		subs[client] = struct{}{}
		client.mu.Lock()
		client.topics[topic] = struct{}{}
		client.mu.Unlock()
	}
}

func (h *Hub) Unsubscribe(client *Client, topics []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, topic := range topics {
		if subs := h.topics[topic]; subs != nil {
			delete(subs, client)
			if len(subs) == 0 {
				delete(h.topics, topic)
			}
		}
		client.mu.Lock()
		delete(client.topics, topic)
		client.mu.Unlock()
	}
}

func (a *Api) websocket(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	token := httpx.GetToken(c)
	claim, err := auth.ParseToken(token, a.cfg.JWTConfig.Secret)
	if err != nil {
		httpx.Fail(c, 0, "auth failed in market websocket")
		return
	}
	memberId := claim.Subject
	client := newClient(conn, memberId)

}
