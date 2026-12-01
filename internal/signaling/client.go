package signaling

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/panehop/panehop/internal/protocol"
)

// Client manages a persistent WebSocket connection to a PaneHop signaling server.
type Client struct {
	url    string
	conn   *websocket.Conn
	writeM sync.Mutex
	closed chan struct{}
	once   sync.Once
}

// Dial connects to the given WebSocket signaling endpoint.
func Dial(ctx context.Context, wsURL string) (*Client, error) {
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("dial signaling %s: %w", wsURL, err)
	}
	c := &Client{
		url:    wsURL,
		conn:   conn,
		closed: make(chan struct{}),
	}
	return c, nil
}

// Send writes a signaling message safely across goroutines.
func (c *Client) Send(msg protocol.SignalingMessage) error {
	c.writeM.Lock()
	defer c.writeM.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteJSON(msg)
}

// ReadLoop reads incoming signaling messages until context cancellation or disconnect.
func (c *Client) ReadLoop(ctx context.Context, onMessage func(protocol.SignalingMessage)) error {
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				_ = c.Close()
				return
			case <-c.closed:
				return
			case <-ticker.C:
				_ = c.Send(protocol.SignalingMessage{Type: protocol.TypePing})
			}
		}
	}()

	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		var msg protocol.SignalingMessage
		if err := c.conn.ReadJSON(&msg); err != nil {
			_ = c.Close()
			return err
		}
		if msg.Type == protocol.TypePong {
			continue
		}
		onMessage(msg)
	}
}

// Close closes the underlying WebSocket connection.
func (c *Client) Close() error {
	var err error
	c.once.Do(func() {
		close(c.closed)
		err = c.conn.Close()
	})
	return err
}
