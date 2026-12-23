//go:build !js

package client

import (
	"context"
	"crypto/tls"
	"net/http"

	"github.com/coder/websocket"
)

// dialSide opens a connection of the client's own, beside the toolkit's
// (region.go), with the session's TLS settings.
func dialSide(ctx context.Context, url string, cfg *tls.Config) (*websocket.Conn, error) {
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}}
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: hc})
	return conn, err
}
