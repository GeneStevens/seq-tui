//go:build js

package client

import (
	"context"
	"crypto/tls"

	"github.com/coder/websocket"
)

// dialSide opens a connection of the client's own, beside the toolkit's
// (region.go): the browser's WebSocket, which keeps TLS to itself.
func dialSide(ctx context.Context, url string, _ *tls.Config) (*websocket.Conn, error) {
	conn, _, err := websocket.Dial(ctx, url, nil)
	return conn, err
}
