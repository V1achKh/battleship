package game

import (
	"crypto/subtle"
	"net/http"

	"fleet/internal/protocol"
)

type participant struct {
	token string
	board board
}

type match struct {
	code    string
	players [2]participant
	status  string
	turn    int
	winner  int
	version int
}

func newMatch(code, token string) match {
	return match{
		code:    code,
		players: [2]participant{{token: token, board: newBoard()}},
		status:  protocol.Waiting,
		version: 1,
	}
}

func (m *match) join(token string) (protocol.Result, *failure) {
	if m.status != protocol.Waiting {
		return protocol.Result{}, fail(http.StatusConflict, "room_full", "В комнате уже два игрока.")
	}
	m.players[1] = participant{token: token, board: newBoard()}
	m.turn = 1
	m.status = protocol.Playing
	m.version++

	result := m.update(2)
	result.Token = token
	return result, nil
}

func (m *match) player(token string) int {
	if token == "" {
		return 0
	}
	for i := range m.players {
		if subtle.ConstantTimeCompare([]byte(token), []byte(m.players[i].token)) == 1 {
			return i + 1
		}
	}
	return 0
}

func (m *match) state(token string) (protocol.Result, *failure) {
	player := m.player(token)
	if player == 0 {
		return protocol.Result{}, unauthorized()
	}
	return protocol.Result{Player: player, States: []protocol.State{m.snapshot(player)}}, nil
}

func (m *match) shoot(token string, shot protocol.Shot) (protocol.Result, *failure) {
	player := m.player(token)
	if player == 0 {
		return protocol.Result{}, unauthorized()
	}
	if m.status != protocol.Playing {
		return protocol.Result{}, fail(http.StatusConflict, "game_not_playing", "Стрелять можно только во время партии.")
	}
	if shot.Version != m.version {
		return protocol.Result{}, fail(http.StatusConflict, "stale_version", "Игровое поле обновилось.")
	}
	if player != m.turn {
		return protocol.Result{}, fail(http.StatusConflict, "not_your_turn", "Сейчас ход соперника.")
	}
	if shot.X < 0 || shot.X >= protocol.Size || shot.Y < 0 || shot.Y >= protocol.Size {
		return protocol.Result{}, fail(http.StatusBadRequest, "invalid_shot", "Клетка находится за пределами поля.")
	}

	opponent := &m.players[2-player].board
	if opponent.fired[shot.Y][shot.X] {
		return protocol.Result{}, fail(http.StatusConflict, "already_shot", "По этой клетке уже стреляли.")
	}

	hit := opponent.fire(shot.X, shot.Y)
	switch {
	case opponent.afloat == 0:
		m.status = protocol.Finished
		m.winner = player
		m.turn = 0
	case !hit:
		m.turn = 3 - player
	}
	m.version++
	return m.update(player), nil
}

func (m *match) update(player int) protocol.Result {
	return protocol.Result{Player: player, States: []protocol.State{m.snapshot(1), m.snapshot(2)}}
}

func (m *match) snapshot(player int) protocol.State {
	return protocol.State{
		Code:    m.code,
		You:     player,
		Turn:    m.turn,
		Winner:  m.winner,
		Version: m.version,
		Status:  m.status,
		Own:     m.players[player-1].board.rows(true),
		Enemy:   m.players[2-player].board.rows(false),
	}
}

func unauthorized() *failure {
	return fail(http.StatusUnauthorized, "unauthorized", "Нужен действующий ключ игрока.")
}
