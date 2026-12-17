package util

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/coder/websocket"
)

// DeadRelayURL points at a port nobody listens on, so the connection is bound to fail - used by the "Relay publish fails entirely" case.
const DeadRelayURL = "ws://127.0.0.1:1"

// MockRelay is a minimal in-process nostr relay: it replies OK to each EVENT it receives and records it, so that "published" can be asserted.
type MockRelay struct {
	server *httptest.Server
	mu     sync.Mutex
	events []json.RawMessage
}

func NewMockRelay() *MockRelay {
	mr := &MockRelay{}
	mr.server = httptest.NewServer(http.HandlerFunc(mr.handle))
	return mr
}

// URL returns the address in ws:// form (go-nostr needs a ws/wss scheme).
func (mr *MockRelay) URL() string {
	return strings.Replace(mr.server.URL, "http://", "ws://", 1)
}

func (mr *MockRelay) Close() { mr.server.Close() }

// Events returns a snapshot of the raw JSON of the EVENTs received.
func (mr *MockRelay) Events() []json.RawMessage {
	mr.mu.Lock()
	defer mr.mu.Unlock()
	out := make([]json.RawMessage, len(mr.events))
	copy(out, mr.events)
	return out
}

func (mr *MockRelay) Reset() {
	mr.mu.Lock()
	defer mr.mu.Unlock()
	mr.events = nil
}

func (mr *MockRelay) handle(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer c.Close(websocket.StatusNormalClosure, "")

	ctx := context.Background()
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		var msg []json.RawMessage
		if err := json.Unmarshal(data, &msg); err != nil || len(msg) < 2 {
			continue
		}
		var typ string
		_ = json.Unmarshal(msg[0], &typ)
		if typ != "EVENT" {
			continue
		}
		var ev map[string]json.RawMessage
		_ = json.Unmarshal(msg[1], &ev)
		var id string
		_ = json.Unmarshal(ev["id"], &id)

		mr.mu.Lock()
		mr.events = append(mr.events, msg[1])
		mr.mu.Unlock()

		ok, _ := json.Marshal([]any{"OK", id, true, ""})
		_ = c.Write(ctx, websocket.MessageText, ok)
	}
}
