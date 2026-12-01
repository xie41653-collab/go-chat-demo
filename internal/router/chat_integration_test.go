package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	accountmodel "example.com/base/internal/auth/model"
	chatmodel "example.com/base/internal/chat/model"
	"example.com/base/internal/chat/realtime"
	"example.com/base/internal/common/auth"
	"example.com/base/internal/common/config"
	"example.com/base/pkg/gormx"
	"example.com/base/pkg/types"
)

type chatFixture struct {
	server *httptest.Server
	db     *gorm.DB
}
type envelope struct {
	Code string          `json:"code"`
	Data json.RawMessage `json:"data"`
}

func newChatFixture(t *testing.T) *chatFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:chat_%d?mode=memory&cache=shared&_busy_timeout=5000", time.Now().UnixNano())), &gorm.Config{TranslateError: true, Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&accountmodel.User{}, &chatmodel.Conversation{}, &chatmodel.Member{}, &chatmodel.Message{}); err != nil {
		t.Fatal(err)
	}
	if err := gormx.RegisterAudit(db); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Server: config.Server{Mode: "test", MaxBodyBytes: 1 << 20}, Security: config.Security{Mode: "jwt", Secret: "chat-test-secret-0123456789abcdef", Issuer: "test", Audience: "test-api", TTL: time.Hour}}
	tokens, err := auth.NewTokenManager(cfg.Security, nil)
	if err != nil {
		t.Fatal(err)
	}
	hub := realtime.NewHub(zap.NewNop())
	engine, err := New(Dependencies{Config: cfg, Log: zap.NewNop(), DB: db, Pool: pool, Tokens: tokens, ChatHub: hub})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(engine)
	t.Cleanup(func() { hub.Close(); server.Close(); _ = pool.Close() })
	return &chatFixture{server: server, db: db}
}
func (f *chatFixture) request(method, path, token string, body any) (int, envelope, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, envelope{}, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, f.server.URL+path, reader)
	if err != nil {
		return 0, envelope{}, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := f.server.Client().Do(req)
	if err != nil {
		return 0, envelope{}, err
	}
	defer response.Body.Close()
	var out envelope
	err = json.NewDecoder(response.Body).Decode(&out)
	return response.StatusCode, out, err
}
func (f *chatFixture) call(t *testing.T, method, path, token string, body any, status int) json.RawMessage {
	t.Helper()
	got, out, err := f.request(method, path, token, body)
	if err != nil {
		t.Fatal(err)
	}
	if got != status {
		t.Fatalf("%s %s: status=%d expected=%d code=%s data=%s", method, path, got, status, out.Code, out.Data)
	}
	return out.Data
}
func decodeChat[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func (f *chatFixture) account(t *testing.T, name string) (types.BigInt, string) {
	t.Helper()
	raw := f.call(t, "POST", "/api/v1/auth/register", "", map[string]string{"username": name, "nickname": name, "password": "Password123!"}, 200)
	user := decodeChat[accountmodel.UserVO](t, raw)
	return user.ID, f.login(t, name)
}
func (f *chatFixture) login(t *testing.T, name string) string {
	t.Helper()
	raw := f.call(t, "POST", "/api/v1/auth/login", "", map[string]string{"username": name, "password": "Password123!"}, 200)
	return decodeChat[accountmodel.LoginVO](t, raw).AccessToken
}
func (f *chatFixture) ticket(t *testing.T, token string) string {
	t.Helper()
	raw := f.call(t, "POST", "/api/v1/chat/ws-tickets", token, nil, 200)
	return decodeChat[chatmodel.TicketVO](t, raw).Ticket
}
func (f *chatFixture) connect(t *testing.T, token string) *websocket.Conn {
	t.Helper()
	ticket := f.ticket(t, token)
	conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.server.URL, "http")+"/api/v1/chat/ws?ticket="+ticket, nil)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}
func readEvent(t *testing.T, conn *websocket.Conn) chatmodel.Event {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var event chatmodel.Event
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "message" {
		t.Fatalf("unexpected event: %+v", event)
	}
	return event
}

func TestChatEndToEnd(t *testing.T) {
	f := newChatFixture(t)
	f.call(t, "GET", "/readyz", "", nil, 200)
	aliceID, alice := f.account(t, "alice")
	bobID, bob := f.account(t, "bob")
	eveID, eve := f.account(t, "eve")
	f.call(t, "POST", "/api/v1/auth/register", "", map[string]string{"username": "ALICE", "nickname": "other", "password": "Password123!"}, 409)
	f.call(t, "POST", "/api/v1/auth/login", "", map[string]string{"username": "alice", "password": "wrong"}, 401)
	f.call(t, "POST", "/api/v1/auth/login", "", map[string]string{"username": "unknown", "password": "wrong"}, 401)
	f.call(t, "GET", "/api/v1/chat/conversations", "", nil, 401)
	f.call(t, "GET", "/api/v1/auth/me", alice, nil, 200)
	var stored accountmodel.User
	if err := f.db.First(&stored, aliceID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.PasswordHash == "Password123!" || bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte("Password123!")) != nil {
		t.Fatal("password not securely hashed")
	}
	room := decodeChat[chatmodel.ConversationVO](t, f.call(t, "POST", "/api/v1/chat/direct-conversations", alice, map[string]any{"peerId": bobID}, 200))
	reverse := decodeChat[chatmodel.ConversationVO](t, f.call(t, "POST", "/api/v1/chat/direct-conversations", bob, map[string]any{"peerId": aliceID}, 200))
	if room.ID != reverse.ID {
		t.Fatal("direct conversation duplicated")
	}
	f.call(t, "POST", "/api/v1/chat/direct-conversations", alice, map[string]any{"peerId": aliceID}, 400)
	path := fmt.Sprintf("/api/v1/chat/conversations/%d", room.ID)
	f.call(t, "GET", path+"/messages", eve, nil, 403)
	f.call(t, "POST", path+"/messages", eve, map[string]string{"clientId": "intruder", "content": "bad"}, 403)
	conn := f.connect(t, bob)
	msg := decodeChat[chatmodel.MessageVO](t, f.call(t, "POST", path+"/messages", alice, map[string]string{"clientId": "message-1", "content": "你好"}, 200))
	event := readEvent(t, conn)
	if event.Data.ID != msg.ID || event.Data.SenderID != aliceID {
		t.Fatalf("wrong push: %+v", event)
	}
	retry := decodeChat[chatmodel.MessageVO](t, f.call(t, "POST", path+"/messages", alice, map[string]string{"clientId": "message-1", "content": "你好"}, 200))
	if retry.ID != msg.ID {
		t.Fatal("idempotent retry created new message")
	}
	var n int64
	f.db.Model(&chatmodel.Message{}).Count(&n)
	if n != 1 {
		t.Fatalf("expected 1 persisted message, got %d", n)
	}
	f.call(t, "POST", path+"/messages", alice, map[string]string{"clientId": "message-1", "content": "changed"}, 409)
	f.call(t, "POST", path+"/messages", alice, map[string]string{"clientId": "unicode-编号", "content": "test"}, 400)
	f.call(t, "POST", path+"/messages", alice, map[string]string{"clientId": "empty", "content": "  "}, 400)
	f.call(t, "DELETE", path+"/members/me", bob, nil, 400)
	for i := 2; i <= 3; i++ {
		f.call(t, "POST", path+"/messages", alice, map[string]string{"clientId": fmt.Sprintf("message-%d", i), "content": fmt.Sprintf("消息%d", i)}, 200)
	}
	second := readEvent(t, conn)
	third := readEvent(t, conn)
	if second.Data.ID <= msg.ID || third.Data.ID <= second.Data.ID {
		t.Fatal("retry was broadcast again or messages arrived out of order")
	}
	history := decodeChat[chatmodel.HistoryVO](t, f.call(t, "GET", path+"/messages?limit=2", bob, nil, 200))
	if !history.HasMore || len(history.List) != 2 || history.List[0].ID <= history.List[1].ID {
		t.Fatalf("history order: %+v", history)
	}
	older := decodeChat[chatmodel.HistoryVO](t, f.call(t, "GET", fmt.Sprintf("%s/messages?beforeId=%d", path, history.NextCursor), bob, nil, 200))
	if len(older.List) != 1 || older.List[0].ID != msg.ID {
		t.Fatal("history cursor lost message")
	}
	newer := decodeChat[chatmodel.HistoryVO](t, f.call(t, "GET", fmt.Sprintf("%s/messages?afterId=%d", path, msg.ID), bob, nil, 200))
	if len(newer.List) != 2 || newer.List[0].ID >= newer.List[1].ID {
		t.Fatal("catch-up order incorrect")
	}
	empty := decodeChat[chatmodel.HistoryVO](t, f.call(t, "GET", fmt.Sprintf("%s/messages?afterId=%d", path, newer.NextCursor), bob, nil, 200))
	if len(empty.List) != 0 || empty.NextCursor != newer.NextCursor {
		t.Fatal("empty catch-up reset the checkpoint")
	}
	f.call(t, "GET", path+"/messages?beforeId=1&afterId=2", bob, nil, 400)
	group := decodeChat[chatmodel.ConversationVO](t, f.call(t, "POST", "/api/v1/chat/group-conversations", alice, map[string]any{"name": "测试群", "memberIds": []types.BigInt{bobID}}, 200))
	groupPath := fmt.Sprintf("/api/v1/chat/conversations/%d", group.ID)
	f.call(t, "POST", groupPath+"/members", bob, map[string]any{"userIds": []types.BigInt{eveID}}, 403)
	f.call(t, "POST", groupPath+"/members", alice, map[string]any{"userIds": []types.BigInt{eveID, eveID}}, 200)
	members := decodeChat[[]accountmodel.UserVO](t, f.call(t, "GET", groupPath+"/members", eve, nil, 200))
	if len(members) != 3 {
		t.Fatalf("member count=%d", len(members))
	}
	eveConn := f.connect(t, eve)
	f.call(t, "POST", groupPath+"/messages", bob, map[string]string{"clientId": "group-msg", "content": "群消息"}, 200)
	groupEvent := readEvent(t, eveConn)
	if groupEvent.Data.ConversationID != group.ID {
		t.Fatal("group event delivered to wrong room")
	}
	f.call(t, "DELETE", groupPath+"/members/me", alice, nil, 400)
	f.call(t, "DELETE", groupPath+"/members/me", bob, nil, 200)
	f.call(t, "POST", groupPath+"/messages", bob, map[string]string{"clientId": "after-leave", "content": "禁止"}, 403)
	f.call(t, "GET", groupPath+"/messages", bob, nil, 403)
	// A committed pre-leave message may already be queued; new messages must exclude the departed member.
	f.call(t, "POST", groupPath+"/members", alice, map[string]any{"userIds": []types.BigInt{bobID}}, 200)
	f.call(t, "GET", groupPath+"/messages", bob, nil, 200)
	// A ticket is valid once, and cross-origin attempts fail before consuming it.
	ticket := f.ticket(t, alice)
	wsURL := "ws" + strings.TrimPrefix(f.server.URL, "http") + "/api/v1/chat/ws?ticket=" + ticket
	bad, response, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": []string{"https://attacker.example"}})
	if bad != nil {
		bad.Close()
	}
	if err == nil || response == nil || response.StatusCode != 403 {
		t.Fatal("cross-origin upgrade accepted")
	}
	response.Body.Close()
	valid, response, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	valid.Close()
	replay, response, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if replay != nil {
		replay.Close()
	}
	if err == nil || response == nil || response.StatusCode != 401 {
		t.Fatal("ticket replay accepted")
	}
	response.Body.Close()
	disabledTicket := f.ticket(t, bob)
	if err := f.db.Model(&accountmodel.User{}).Where("id = ?", bobID).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	f.call(t, "GET", "/api/v1/auth/me", bob, nil, 401)
	disabled, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.server.URL, "http")+"/api/v1/chat/ws?ticket="+disabledTicket, nil)
	if disabled != nil {
		disabled.Close()
	}
	if err == nil || response == nil || response.StatusCode != 401 {
		t.Fatal("disabled account connected")
	}
	response.Body.Close()
}

func TestTwentyOnlineClients(t *testing.T) {
	f := newChatFixture(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("Password123!"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]types.BigInt, 20)
	tokens := make([]string, 20)
	conns := make([]*websocket.Conn, 20)
	for i := range ids {
		u := accountmodel.User{Username: fmt.Sprintf("user%02d", i), Nickname: fmt.Sprintf("用户%d", i), PasswordHash: string(hash), Enabled: true}
		if err := f.db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		ids[i] = u.ID
		tokens[i] = f.login(t, u.Username)
		conns[i] = f.connect(t, tokens[i])
	}
	group := decodeChat[chatmodel.ConversationVO](t, f.call(t, "POST", "/api/v1/chat/group-conversations", tokens[0], map[string]any{"name": "20 人测试", "memberIds": ids[1:]}, 200))
	path := fmt.Sprintf("/api/v1/chat/conversations/%d/messages", group.ID)
	var wg sync.WaitGroup
	failures := make(chan error, 20)
	for i := range tokens {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			status, _, err := f.request("POST", path, tokens[i], map[string]string{"clientId": fmt.Sprintf("concurrent-%d", i), "content": fmt.Sprintf("来自用户%d", i)})
			if err != nil {
				failures <- err
			} else if status != 200 {
				failures <- fmt.Errorf("send status=%d", status)
			}
		}(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	if t.Failed() {
		return
	}
	for i, conn := range conns {
		seen := make(map[types.BigInt]bool)
		var last types.BigInt
		for j := 0; j < 20; j++ {
			event := readEvent(t, conn)
			if event.Data.ID <= last || seen[event.Data.ID] || event.Data.ConversationID != group.ID {
				t.Fatalf("client %d received unordered or duplicate event", i)
			}
			last = event.Data.ID
			seen[last] = true
		}
	}
	history := decodeChat[chatmodel.HistoryVO](t, f.call(t, "GET", path+"?limit=100", tokens[0], nil, 200))
	if len(history.List) != 20 {
		t.Fatalf("persisted messages=%d", len(history.List))
	}
	t.Log("20 authenticated WebSocket clients each received all 20 concurrent messages in order")
}
