// Package realtime 管理单实例 WebSocket 连接，持久化消息仍通过业务服务发送。
package realtime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"example.com/base/internal/chat/model"
	"example.com/base/pkg/errs"
	"example.com/base/pkg/types"
)

type ticket struct {
	user    types.BigInt
	token   string
	expires time.Time
}
type client struct {
	user types.BigInt
	conn *websocket.Conn
	send chan []byte
	done chan struct{}
	once sync.Once
}

func (c *client) stop() { c.once.Do(func() { close(c.done); _ = c.conn.Close() }) }

// Validator 重新检查令牌与当前账户状态。
type Validator func(context.Context, string) (types.BigInt, error)

// Hub 使用有界队列与单独写协程，隔离慢连接并避免并发写帧。
type Hub struct {
	mu      sync.Mutex
	clients map[types.BigInt]map[*client]struct{}
	tickets map[string]ticket
	closed  bool
	count   int
	wg      sync.WaitGroup
	log     *zap.Logger
}

// NewHub 创建可容纳 100 个连接、每个用户最多 4 个连接的单实例管理器。
func NewHub(log *zap.Logger) *Hub {
	return &Hub{clients: make(map[types.BigInt]map[*client]struct{}), tickets: make(map[string]ticket), log: log}
}

// IssueTicket 避免将长期 Bearer 令牌暴露在浏览器 WebSocket URL 中。
func (h *Hub) IssueTicket(user types.BigInt, token string) (*model.TicketVO, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	key := hex.EncodeToString(b[:])
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, errs.Unavailable()
	}
	for k, t := range h.tickets {
		if !now.Before(t.expires) {
			delete(h.tickets, k)
		}
	}
	if len(h.tickets) >= 1024 {
		return nil, errs.Unavailable()
	}
	h.tickets[key] = ticket{user: user, token: token, expires: now.Add(30 * time.Second)}
	return &model.TicketVO{Ticket: key, ExpiresIn: 30}, nil
}
func (h *Hub) consume(key string) (ticket, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.tickets[key]
	delete(h.tickets, key)
	if h.closed || !ok || !time.Now().Before(t.expires) {
		return ticket{}, errs.Unauthorized("连接凭证无效或已过期")
	}
	return t, nil
}
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.RawQuery == "" && u.Fragment == "" && u.Path == "" && strings.EqualFold(u.Host, r.Host)
}

// Serve 校验一次性凭证与 Origin 后运行读写循环；浏览器使用同源部署。
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, validate Validator) error {
	if !sameOrigin(r) {
		return errs.Forbidden()
	}
	t, err := h.consume(r.URL.Query().Get("ticket"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	id, err := validate(ctx, t.token)
	cancel()
	if err != nil || id != t.user {
		return errs.Unauthorized("登录状态已失效")
	}
	var handshakeError error
	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second, CheckOrigin: sameOrigin, Error: func(w http.ResponseWriter, r *http.Request, status int, reason error) {
		handshakeError = &errs.AppError{Code: "A0400", Msg: "WebSocket 握手失败", HTTPStatus: status}
	}}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		if handshakeError != nil {
			return handshakeError
		}
		return err
	}
	c := &client{user: t.user, conn: conn, send: make(chan []byte, 64), done: make(chan struct{})}
	h.mu.Lock()
	if h.closed || h.count >= 100 || len(h.clients[c.user]) >= 4 {
		h.mu.Unlock()
		c.stop()
		return nil
	}
	if h.clients[c.user] == nil {
		h.clients[c.user] = make(map[*client]struct{})
	}
	h.clients[c.user][c] = struct{}{}
	h.count++
	h.wg.Add(1)
	h.mu.Unlock()
	defer h.wg.Done()
	defer func() {
		c.stop()
		h.mu.Lock()
		delete(h.clients[c.user], c)
		if len(h.clients[c.user]) == 0 {
			delete(h.clients, c.user)
		}
		h.count--
		h.mu.Unlock()
	}()
	writerDone := make(chan struct{})
	go func() { defer close(writerDone); h.write(c, t.token, validate) }()
	conn.SetReadLimit(1024)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			break
		}
		// 业务消息统一使用 HTTP 幂等发送接口；长连接只接收服务端推送。
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "send messages via HTTP"), time.Now().Add(time.Second))
		break
	}
	c.stop()
	<-writerDone
	return nil
}
func (h *Hub) write(c *client, raw string, validate Validator) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	defer c.stop()
	for {
		select {
		case <-c.done:
			return
		case payload := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			id, err := validate(ctx, raw)
			cancel()
			if err != nil || id != c.user {
				return
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Publish 对在线接收者做尽力推送；队列满时断开连接，由游标补拉恢复。
func (h *Hub) Publish(users []types.BigInt, event model.Event) {
	payload, err := json.Marshal(event)
	if err != nil {
		h.log.Error("encode chat event", zap.Error(err))
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, id := range users {
		for c := range h.clients[id] {
			select {
			case <-c.done:
			case c.send <- payload:
			default:
				c.stop()
			}
		}
	}
}

// Close 在关闭数据库前结束所有升级连接与写协程。
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	clear(h.tickets)
	for _, clients := range h.clients {
		for c := range clients {
			c.stop()
		}
	}
	h.mu.Unlock()
	h.wg.Wait()
}

// HTTPError 将升级前的内部错误转为统一错误，升级后的网络错误不另写响应。
func HTTPError(err error) error {
	var ae *errs.AppError
	if errors.As(err, &ae) {
		return ae
	}
	return errs.Internal(err)
}
