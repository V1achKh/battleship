// Package gateway serves the browser and relays authenticated game commands.
package gateway

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"fleet/internal/protocol"
	"github.com/gorilla/websocket"
)

const (
	readTimeout  = 60 * time.Second
	pingInterval = time.Second
	writeTimeout = 5 * time.Second
)

type gateway struct {
	game     gameClient
	upgrader websocket.Upgrader
	mu       sync.Mutex
	rooms    map[string]*room
}

type room struct {
	code string
	refs int // Protected by gateway.mu.
	mu   sync.Mutex
	// Hold mu across a game operation and its publication to preserve ordering.
	clients map[*peer]int
}

type peer struct {
	conn     *websocket.Conn
	out      chan any
	done     chan struct{}
	stopOnce sync.Once
	// The read loop owns the authenticated room and token.
	room  *room
	token string
	// Protected by the room mutex, just like publication to this peer.
	lastVersion int
}

// New returns the web server handler. Static files are served from staticDir.
func New(gameURL, staticDir string) (http.Handler, error) {
	base, err := url.Parse(gameURL)
	if err != nil || base.Hostname() == "" || (base.Scheme != "http" && base.Scheme != "https") ||
		base.User != nil || base.ForceQuery || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("GAME_URL must be an absolute HTTP or HTTPS base URL")
	}
	g := &gateway{
		game: gameClient{
			baseURL: strings.TrimRight(base.String(), "/"),
			http: &http.Client{
				Timeout: 5 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error {
					return http.ErrUseLastResponse
				},
			},
		},
		upgrader: websocket.Upgrader{HandshakeTimeout: 5 * time.Second},
		rooms:    make(map[string]*room),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", g.serveWebSocket)
	mux.Handle("/", http.FileServer(http.Dir(staticDir)))
	return mux, nil
}

func (g *gateway) serveWebSocket(w http.ResponseWriter, req *http.Request) {
	conn, err := g.upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	p := &peer{conn: conn, out: make(chan any, 16), done: make(chan struct{})}
	defer g.detach(p)
	defer p.stop()
	go p.writeLoop()

	conn.SetReadLimit(4096)
	if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return
	}
	conn.SetPongHandler(func(string) error {
		if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
			return err
		}
		g.syncState(p)
		return nil
	})
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var cmd protocol.Command
		if kind != websocket.TextMessage || json.Unmarshal(data, &cmd) != nil {
			p.send(problem("invalid_command", "Ожидается текстовая команда в формате JSON."))
			continue
		}
		switch cmd.Type {
		case "create", "join", "resume":
			g.attach(p, cmd)
		case "shot":
			g.shoot(p, cmd)
		default:
			p.send(problem("invalid_command", "Неизвестная команда."))
		}
	}
}

func (g *gateway) attach(p *peer, cmd protocol.Command) {
	if p.room != nil {
		p.send(problem("already_connected", "Это соединение уже привязано к комнате."))
		return
	}
	if cmd.Type == "create" {
		g.create(p)
		return
	}
	code := strings.ToUpper(strings.TrimSpace(cmd.Code))
	if !validCode(code) {
		p.send(problem("room_not_found", "Комната с таким кодом не найдена."))
		return
	}
	if cmd.Type == "resume" && cmd.Token == "" {
		p.send(problem("unauthorized", "Для восстановления нужен токен игрока."))
		return
	}
	r := g.retainRoom(code)
	r.mu.Lock()
	defer g.finishAttach(p, r)

	if cmd.Type == "resume" {
		result, failure := g.game.request(http.MethodGet, "/rooms/"+code+"/state", cmd.Token, nil)
		if failure != nil {
			p.send(failure)
			return
		}
		state, ok := playerState(result, code, result.Player)
		if !ok {
			p.send(unavailable())
			return
		}
		r.attach(p, result.Player, cmd.Token)
		p.sendState(state, "")
		return
	}

	result, failure := g.game.request(http.MethodPost, "/rooms/"+code+"/join", "", nil)
	if failure != nil {
		p.send(failure)
		return
	}
	if _, ok := playerState(result, code, result.Player); !ok || result.Token == "" {
		p.send(unavailable())
		return
	}
	r.attach(p, result.Player, result.Token)
	r.publish(result, p, result.Token)
}

func (g *gateway) create(p *peer) {
	result, failure := g.game.request(http.MethodPost, "/rooms", "", nil)
	if failure != nil {
		p.send(failure)
		return
	}
	if len(result.States) != 1 || !validCode(result.States[0].Code) || result.Token == "" {
		p.send(unavailable())
		return
	}
	code := result.States[0].Code
	state, ok := playerState(result, code, result.Player)
	if !ok {
		p.send(unavailable())
		return
	}
	r := g.retainRoom(code)
	r.mu.Lock()
	defer g.finishAttach(p, r)

	// A join could have reached the engine before registration of the creator.
	current, failure := g.game.request(http.MethodGet, "/rooms/"+code+"/state", result.Token, nil)
	if failure == nil {
		if latest, ok := playerState(current, code, result.Player); ok {
			state = latest
		}
	}
	r.attach(p, result.Player, result.Token)
	p.sendState(state, result.Token)
}

// A pong also checks for state changes missed by immediate broadcasts.
func (g *gateway) syncState(p *peer) {
	r := p.room
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	current, failure := g.game.request(http.MethodGet, "/rooms/"+r.code+"/state", p.token, nil)
	if failure != nil {
		if failure.Error == "unauthorized" || failure.Error == "room_not_found" {
			p.send(failure)
		}
		return
	}
	if state, ok := playerState(current, r.code, r.clients[p]); ok && state.Version > p.lastVersion {
		p.sendState(state, "")
	}
}

func (g *gateway) shoot(p *peer, cmd protocol.Command) {
	r := p.room
	if r == nil {
		p.send(problem("unauthorized", "Сначала подключитесь к комнате."))
		return
	}
	if cmd.X == nil || cmd.Y == nil || cmd.Version < 1 {
		p.send(problem("invalid_shot", "Для выстрела нужны координаты и версия поля."))
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	shot := protocol.Shot{X: *cmd.X, Y: *cmd.Y, Version: cmd.Version}
	result, failure := g.game.request(http.MethodPost, "/rooms/"+r.code+"/shots", p.token, &shot)
	if failure != nil {
		p.send(failure)
		if failure.Error == "stale_version" {
			current, failure := g.game.request(http.MethodGet, "/rooms/"+r.code+"/state", p.token, nil)
			if failure == nil {
				if state, ok := playerState(current, r.code, r.clients[p]); ok {
					p.sendState(state, "")
				}
			}
		}
		return
	}
	if _, ok := playerState(result, r.code, r.clients[p]); !ok {
		p.send(unavailable())
		return
	}
	r.publish(result, nil, "")
}

func (g *gateway) retainRoom(code string) *room {
	g.mu.Lock()
	defer g.mu.Unlock()
	r := g.rooms[code]
	if r == nil {
		r = &room{code: code, clients: make(map[*peer]int)}
		g.rooms[code] = r
	}
	r.refs++
	return r
}

func (g *gateway) releaseRoom(r *room) {
	g.mu.Lock()
	defer g.mu.Unlock()
	r.refs--
	if r.refs == 0 {
		delete(g.rooms, r.code)
	}
}

func (g *gateway) finishAttach(p *peer, r *room) {
	r.mu.Unlock()
	if p.room == nil {
		g.releaseRoom(r)
	}
}

func (g *gateway) detach(p *peer) {
	if r := p.room; r != nil {
		r.mu.Lock()
		delete(r.clients, p)
		r.mu.Unlock()
		g.releaseRoom(r)
	}
}

func (r *room) attach(p *peer, player int, token string) {
	p.room = r
	p.token = token
	r.clients[p] = player
}

func (r *room) publish(result protocol.Result, recipient *peer, token string) {
	for p, player := range r.clients {
		state, ok := playerState(result, r.code, player)
		if !ok {
			continue
		}
		playerToken := ""
		if p == recipient {
			playerToken = token
		}
		p.sendState(state, playerToken)
	}
}

func playerState(result protocol.Result, code string, player int) (protocol.State, bool) {
	if player == 1 || player == 2 {
		for _, state := range result.States {
			if state.Code == code && state.You == player {
				return state, true
			}
		}
	}
	return protocol.State{}, false
}

func validCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, char := range code {
		if !strings.ContainsRune("ABCDEFGHJKLMNPQRSTUVWXYZ23456789", char) {
			return false
		}
	}
	return true
}

func (p *peer) sendState(state protocol.State, token string) {
	p.lastVersion = state.Version
	p.send(protocol.Event{Type: "state", State: state, Token: token})
}

func (p *peer) send(msg any) {
	select {
	case <-p.done:
	case p.out <- msg:
	default:
		p.stop()
	}
}

func (p *peer) stop() {
	p.stopOnce.Do(func() {
		close(p.done)
		p.conn.Close()
	})
}

func (p *peer) writeLoop() {
	defer p.stop()
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-p.done:
			return
		case message := <-p.out:
			if err := p.conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
				return
			}
			if err := p.conn.WriteJSON(message); err != nil {
				return
			}
		case <-ticker.C:
			if err := p.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeTimeout)); err != nil {
				return
			}
		}
	}
}
