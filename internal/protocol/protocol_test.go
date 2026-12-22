package protocol

import (
	"strings"
	"testing"
)

func TestDecodeShotAtOrigin(t *testing.T) {
	got, err := DecodeShot(strings.NewReader(`{"x":0,"y":0,"version":1} `))
	if err != nil {
		t.Fatal(err)
	}
	if got != (Shot{X: 0, Y: 0, Version: 1}) {
		t.Fatalf("unexpected shot: %+v", got)
	}
}

func TestDecodeShotRejectsMalformedRequests(t *testing.T) {
	for _, body := range []string{
		`{"y":0,"version":1}`,
		`{"x":0,"version":1}`,
		`{"x":0,"y":0}`,
		`{"x":null,"y":0,"version":1}`,
		`{"x":0,"y":0.5,"version":1}`,
		`{"x":0,"y":0,"version":1,"player":2}`,
		`{"x":0,"y":0,"version":1}{}`,
		`{"x":0,"y":0,"version":1}!`,
	} {
		if _, err := DecodeShot(strings.NewReader(body)); err == nil {
			t.Errorf("accepted malformed shot %s", body)
		}
	}
}
