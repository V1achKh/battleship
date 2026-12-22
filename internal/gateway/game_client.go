package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"fleet/internal/protocol"
)

type gameClient struct {
	baseURL string
	http    *http.Client
}

func (g gameClient) request(method, path, token string, shot *protocol.Shot) (protocol.Result, *protocol.Error) {
	var result protocol.Result
	var body io.Reader
	if shot != nil {
		encoded, err := json.Marshal(shot)
		if err != nil {
			return result, unavailable()
		}
		body = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, g.baseURL+path, body)
	if err != nil {
		return result, unavailable()
	}
	if shot != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := g.http.Do(req)
	if err != nil {
		return result, unavailable()
	}
	defer res.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		if err := decoder.Decode(&result); err != nil {
			return result, unavailable()
		}
		return result, nil
	}
	var failure protocol.Error
	if decoder.Decode(&failure) == nil && failure.Type == "error" && failure.Error != "" {
		return result, &failure
	}
	return result, unavailable()
}

func problem(code, message string) *protocol.Error {
	return &protocol.Error{Type: "error", Error: code, Message: message}
}

func unavailable() *protocol.Error {
	return problem("game_unavailable", "Игровой сервер временно недоступен.")
}
