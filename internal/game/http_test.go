package game

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fleet/internal/protocol"
)

func TestRoomLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	handler := NewHandler(ctx)

	create := readResult(t, request(handler, "POST", "/rooms", "", ""))
	first := create.States[0]
	if create.Player != 1 || create.Token == "" || first.Status != protocol.Waiting || first.Turn != 0 {
		t.Fatalf("unexpected initial room: %+v", first)
	}
	path := "/rooms/" + first.Code
	readError(t, request(handler, "GET", path+"/state", "", ""), http.StatusUnauthorized, "unauthorized")
	join := readResult(t, request(handler, "POST", strings.ToLower(path)+"/join", "", ""))
	if join.Player != 2 || join.Token == "" || join.Token == create.Token || len(join.States) != 2 {
		t.Fatal("join should issue a distinct credential and two personalized views")
	}
	readError(t, request(handler, "POST", path+"/join", "", ""), http.StatusConflict, "room_full")

	first, second := join.States[0], join.States[1]
	if first.Turn != 1 || first.Status != protocol.Playing || first.You != 1 || second.You != 2 {
		t.Fatalf("unexpected room after join: %+v", first)
	}
	for _, row := range first.Enemy {
		if row != ".........." {
			t.Fatal("the enemy fleet must start hidden")
		}
	}
	private := readResult(t, request(handler, "GET", path+"/state", join.Token, ""))
	if len(private.States) != 1 || private.States[0].You != 2 || private.Token != "" {
		t.Fatal("individual state must only return the caller's view")
	}

	shoot := func(token string, x, y, version int) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"x":%d,"y":%d,"version":%d}`, x, y, version)
		return request(handler, "POST", path+"/shots", token, body)
	}
	readError(t, shoot(join.Token, 0, 0, first.Version), http.StatusConflict, "not_your_turn")
	readError(t, shoot(create.Token, 0, 0, first.Version-1), http.StatusConflict, "stale_version")
	readError(t, shoot(create.Token, -1, 0, first.Version), http.StatusBadRequest, "invalid_shot")
	missX, missY := firstCell(second.Own, '.')
	miss := readResult(t, shoot(create.Token, missX, missY, first.Version)).States[0]
	if miss.Turn != 2 || miss.Enemy[missY][missX] != 'o' {
		t.Fatal("a miss should transfer the turn and mark both views")
	}
	replyX, replyY := firstCell(first.Own, '.')
	current := readResult(t, shoot(join.Token, replyX, replyY, miss.Version)).States[0]
	readError(t, shoot(create.Token, missX, missY, current.Version), http.StatusConflict, "already_shot")

	for y, row := range second.Own {
		for x := range row {
			if row[x] != 'S' {
				continue
			}
			current = readResult(t, shoot(create.Token, x, y, current.Version)).States[0]
			if current.Status == protocol.Playing && current.Turn != 1 {
				t.Fatal("a hit should let the shooter play again")
			}
		}
	}
	if current.Status != protocol.Finished || current.Winner != 1 || current.Turn != 0 {
		t.Fatalf("unexpected final state: %+v", current)
	}
	readError(t, shoot(create.Token, 0, 0, current.Version), http.StatusConflict, "game_not_playing")
}

func TestConcurrentShotsUseVersion(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	handler := NewHandler(ctx)

	create := readResult(t, request(handler, "POST", "/rooms", "", ""))
	path := "/rooms/" + create.States[0].Code
	joined := readResult(t, request(handler, "POST", path+"/join", "", ""))
	x, y := firstCell(joined.States[1].Own, 'S')
	body := fmt.Sprintf(`{"x":%d,"y":%d,"version":%d}`, x, y, joined.States[0].Version)
	replies := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { replies <- request(handler, "POST", path+"/shots", create.Token, body) }()
	}
	a, b := <-replies, <-replies
	if a.Code != http.StatusOK {
		a, b = b, a
	}
	result := readResult(t, a)
	if result.States[0].Version != joined.States[0].Version+1 {
		t.Fatal("exactly one shot should advance the version")
	}
	readError(t, b, http.StatusConflict, "stale_version")
}

func request(handler http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func readResult(t *testing.T, recorder *httptest.ResponseRecorder) protocol.Result {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	var result protocol.Result
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func readError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("got status %d, want %d: %s", recorder.Code, status, recorder.Body.String())
	}
	var result protocol.Error
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Type != "error" || result.Error != code {
		t.Fatalf("got error %+v, want %s", result, code)
	}
}

func firstCell(rows []string, marker byte) (x, y int) {
	for y, row := range rows {
		if x := strings.IndexByte(row, marker); x >= 0 {
			return x, y
		}
	}
	panic("test target is absent from the board")
}
