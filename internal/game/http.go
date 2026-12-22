// Package game runs and serves the authoritative naval game.
package game

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"fleet/internal/protocol"
)

type failure struct {
	status int
	body   protocol.Error
}

func fail(status int, code, message string) *failure {
	return &failure{
		status: status,
		body:   protocol.Error{Type: "error", Error: code, Message: message},
	}
}

// NewHandler creates an in-memory game service. Cancel lifetime to stop its rooms.
func NewHandler(lifetime context.Context) http.Handler {
	rooms := &rooms{lifetime: lifetime, byCode: make(map[string]*room)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /rooms", func(w http.ResponseWriter, r *http.Request) {
		result, failure := rooms.create(r.Context())
		respond(w, result, failure)
	})
	mux.HandleFunc("POST /rooms/{code}/join", func(w http.ResponseWriter, r *http.Request) {
		room := rooms.lookup(r.PathValue("code"))
		result, failure := room.call(r.Context(), func(m *match) (protocol.Result, *failure) {
			token, err := randomToken()
			if err != nil {
				return protocol.Result{}, randomFailure(err)
			}
			return m.join(token)
		})
		respond(w, result, failure)
	})
	mux.HandleFunc("GET /rooms/{code}/state", func(w http.ResponseWriter, r *http.Request) {
		token := bearer(r)
		room := rooms.lookup(r.PathValue("code"))
		result, failure := room.call(r.Context(), func(m *match) (protocol.Result, *failure) {
			return m.state(token)
		})
		respond(w, result, failure)
	})
	mux.HandleFunc("POST /rooms/{code}/shots", func(w http.ResponseWriter, r *http.Request) {
		shot, err := protocol.DecodeShot(http.MaxBytesReader(w, r.Body, 1024))
		if err != nil {
			respond(w, protocol.Result{}, fail(http.StatusBadRequest, "invalid_shot", "Укажите координаты и версию поля."))
			return
		}
		token := bearer(r)
		room := rooms.lookup(r.PathValue("code"))
		result, failure := room.call(r.Context(), func(m *match) (protocol.Result, *failure) {
			return m.shoot(token, shot)
		})
		respond(w, result, failure)
	})
	return mux
}

func bearer(r *http.Request) string {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if strings.EqualFold(scheme, "Bearer") {
		return strings.TrimSpace(token)
	}
	return ""
}

func respond(w http.ResponseWriter, result protocol.Result, failure *failure) {
	if failure == nil {
		writeJSON(w, http.StatusOK, result)
		return
	}
	if failure.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	writeJSON(w, failure.status, failure.body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
