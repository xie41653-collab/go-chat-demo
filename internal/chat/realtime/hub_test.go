package realtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"example.com/base/pkg/types"
)

func TestTicketExpiryAndSingleUse(t *testing.T) {
	hub := NewHub(zap.NewNop())
	defer hub.Close()
	issued, err := hub.IssueTicket(1, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	value, err := hub.consume(issued.Ticket)
	if err != nil || value.user != 1 {
		t.Fatal("valid ticket rejected")
	}
	if _, err := hub.consume(issued.Ticket); err == nil {
		t.Fatal("ticket replay accepted")
	}
	issued, err = hub.IssueTicket(1, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	hub.mu.Lock()
	value = hub.tickets[issued.Ticket]
	value.expires = time.Now().Add(-time.Second)
	hub.tickets[issued.Ticket] = value
	hub.mu.Unlock()
	if _, err := hub.consume(issued.Ticket); err == nil {
		t.Fatal("expired ticket accepted")
	}
	hub.Close()
	if _, err := hub.IssueTicket(1, "test-token"); err == nil {
		t.Fatal("ticket issued after shutdown")
	}
}

func TestCloseDisconnectsWebSocket(t *testing.T) {
	hub := NewHub(zap.NewNop())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = hub.Serve(w, r, func(context.Context, string) (types.BigInt, error) { return 1, nil })
	}))
	defer server.Close()
	defer hub.Close()
	issued, err := hub.IssueTicket(1, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"?ticket="+issued.Ticket, nil)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		t.Fatal(err)
	}
	defer conn.Close()
	done := make(chan struct{})
	go func() { hub.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("hub shutdown blocked")
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("connection remained open after shutdown")
	}
}
