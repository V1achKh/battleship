// Package protocol defines the JSON exchanged by the game server, gateway and browser.
package protocol

import (
	"encoding/json"
	"errors"
	"io"
)

const (
	Size     = 10
	Waiting  = "waiting"
	Playing  = "playing"
	Finished = "finished"
)

// State is one player's view of a room. Player numbers are 1 and 2, or 0
// when no player applies. Boards are indexed [y][x] from the top left.
// Each row uses . for water or unknown, S for an intact friendly ship,
// o for a miss, X for a hit and # for a sunk ship.
type State struct {
	Code    string   `json:"code"`
	You     int      `json:"you"`
	Turn    int      `json:"turn"`
	Winner  int      `json:"winner"`
	Version int      `json:"version"`
	Status  string   `json:"status"`
	Own     []string `json:"own"`
	Enemy   []string `json:"enemy"`
}

// Result is internal to the HTTP connection between servers. Mutations
// return all players' views, while a state query returns only the caller's.
// Token is issued to Player once, on room creation or join.
type Result struct {
	Token  string  `json:"token,omitempty"`
	Player int     `json:"player"`
	States []State `json:"states"`
}

// Shot references the board version seen by the player before firing.
type Shot struct {
	X       int `json:"x"`
	Y       int `json:"y"`
	Version int `json:"version"`
}

// DecodeShot distinguishes missing coordinates from a shot at (0, 0).
func DecodeShot(r io.Reader) (Shot, error) {
	var request struct {
		X       *int `json:"x"`
		Y       *int `json:"y"`
		Version *int `json:"version"`
	}
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return Shot{}, err
	}
	if request.X == nil || request.Y == nil || request.Version == nil {
		return Shot{}, errors.New("x, y and version are required")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return Shot{}, errors.New("unexpected data after shot")
	}
	return Shot{X: *request.X, Y: *request.Y, Version: *request.Version}, nil
}

// Command is a browser WebSocket request. Join needs a code, resume needs
// a code and token, and shot uses the authenticated connection.
type Command struct {
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
	Token   string `json:"token,omitempty"`
	X       *int   `json:"x,omitempty"`
	Y       *int   `json:"y,omitempty"`
	Version int    `json:"version,omitempty"`
}

// Event carries a single player's state to that player's browser.
type Event struct {
	Type  string `json:"type"`
	State State  `json:"state"`
	Token string `json:"token,omitempty"`
}

// Error is used by both transports with type "error" and a stable error code.
type Error struct {
	Type    string `json:"type"`
	Error   string `json:"error"`
	Message string `json:"message"`
}
