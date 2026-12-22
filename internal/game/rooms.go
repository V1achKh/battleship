package game

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log"
	"net/http"
	"strings"
	"sync"

	"fleet/internal/protocol"
)

type rooms struct {
	lifetime context.Context
	mu       sync.RWMutex
	byCode   map[string]*room
}

type room struct {
	commands chan command
	done     chan struct{}
}

type action func(*match) (protocol.Result, *failure)

type command struct {
	ctx   context.Context
	run   action
	reply chan response
}

type response struct {
	result  protocol.Result
	failure *failure
}

func (r *rooms) create(ctx context.Context) (protocol.Result, *failure) {
	token, err := randomToken()
	if err != nil {
		return protocol.Result{}, randomFailure(err)
	}
	for {
		code, err := randomCode()
		if err != nil {
			return protocol.Result{}, randomFailure(err)
		}
		initial := newMatch(code, token)
		result := protocol.Result{
			Token:  token,
			Player: 1,
			States: []protocol.State{initial.snapshot(1)},
		}

		r.mu.Lock()
		if ctx.Err() != nil || r.lifetime.Err() != nil {
			r.mu.Unlock()
			return protocol.Result{}, canceled()
		}
		if r.byCode[code] != nil {
			r.mu.Unlock()
			continue
		}
		room := &room{commands: make(chan command), done: make(chan struct{})}
		r.byCode[code] = room
		r.mu.Unlock()

		go room.serve(r.lifetime, initial)
		return result, nil
	}
}

func (r *rooms) lookup(code string) *room {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byCode[strings.ToUpper(code)]
}

func (r *room) serve(ctx context.Context, state match) {
	defer close(r.done)
	for {
		select {
		case <-ctx.Done():
			return
		case command := <-r.commands:
			if command.ctx.Err() != nil || ctx.Err() != nil {
				command.reply <- response{failure: canceled()}
				continue
			}
			result, err := command.run(&state)
			command.reply <- response{result: result, failure: err}
		}
	}
}

func (r *room) call(ctx context.Context, run action) (protocol.Result, *failure) {
	if r == nil {
		return protocol.Result{}, fail(http.StatusNotFound, "room_not_found", "Комната с таким кодом не найдена.")
	}
	command := command{ctx: ctx, run: run, reply: make(chan response, 1)}
	select {
	case r.commands <- command:
	case <-ctx.Done():
		return protocol.Result{}, canceled()
	case <-r.done:
		return protocol.Result{}, canceled()
	}

	select {
	case answer := <-command.reply:
		return answer.result, answer.failure
	case <-ctx.Done():
		return protocol.Result{}, canceled()
	}
}

func canceled() *failure {
	return fail(http.StatusRequestTimeout, "request_canceled", "Запрос отменён.")
}

func randomFailure(err error) *failure {
	log.Printf("game: generate random credential: %v", err)
	return fail(http.StatusInternalServerError, "internal_error", "Не удалось выполнить запрос.")
}

func randomToken() (string, error) {
	var bytes [32]byte
	_, err := rand.Read(bytes[:])
	return base64.RawURLEncoding.EncodeToString(bytes[:]), err
}

func randomCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var bytes [6]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	for i, value := range bytes {
		bytes[i] = alphabet[int(value)%len(alphabet)]
	}
	return string(bytes[:]), nil
}
