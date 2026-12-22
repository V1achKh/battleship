package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fleet/internal/game"
	"fleet/internal/protocol"
	"github.com/gorilla/websocket"
)

func TestPingSyncsMissedRoomUpdate(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	engine := httptest.NewServer(game.NewHandler(ctx))
	defer engine.Close()
	handler, err := New(engine.URL, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(web.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteJSON(protocol.Command{Type: "create"}); err != nil {
		t.Fatal(err)
	}
	var initial protocol.Event
	if err := conn.ReadJSON(&initial); err != nil {
		t.Fatal(err)
	}
	if initial.State.Status != protocol.Waiting {
		t.Fatalf("expected a waiting room, got %+v", initial.State)
	}

	// Join directly on the engine: the gateway cannot broadcast this change.
	response, err := http.Post(engine.URL+"/rooms/"+initial.State.Code+"/join", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("join returned %s", response.Status)
	}

	var updated protocol.Event
	if err := conn.ReadJSON(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Type != "state" || updated.State.Status != protocol.Playing ||
		updated.State.Version != initial.State.Version+1 || updated.State.You != 1 {
		t.Fatalf("expected the creator's updated view, got %+v", updated.State)
	}
}
