package signaling

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/panehop/panehop/internal/netutil"
	"github.com/panehop/panehop/internal/protocol"
)

// RedactURL strips sensitive query parameters (such as key/token/secret) from a signaling URL
// so they are never exposed in UI error banners or logs.
func RedactURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		if idx := strings.IndexByte(raw, '?'); idx >= 0 {
			return raw[:idx]
		}
		return raw
	}
	q := u.Query()
	for k := range q {
		switch strings.ToLower(k) {
		case "key", "token", "secret", "access_key", "apikey", "api_key":
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Client manages a persistent WebSocket connection to a PaneHop signaling server.
type Client struct {
	url    string
	conn   *websocket.Conn
	writeM sync.Mutex
	closed chan struct{}
	once   sync.Once
}

func hasEnvProxy(wsURL string) bool {
	u, err := url.Parse(strings.TrimSpace(wsURL))
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "wss":
		u.Scheme = "https"
	case "ws":
		u.Scheme = "http"
	}
	p, err := http.ProxyFromEnvironment(&http.Request{URL: u})
	return err == nil && p != nil
}

// Dial connects to the given WebSocket signaling endpoint.
// If an environment proxy is configured (e.g. local Clash/VPN port) but unreachable,
// it automatically falls back to a direct connection.
func Dial(ctx context.Context, wsURL string) (*Client, error) {
	dialer := websocket.Dialer{
		Proxy:            http.ProxyFromEnvironment,
		NetDialContext:   netutil.DialWithDNSFallback,
		HandshakeTimeout: 12 * time.Second,
	}
	conn, _, err := dialer.DialContext(ctx, wsURL, nil)
	if err != nil && ctx.Err() == nil && hasEnvProxy(wsURL) {
		directDialer := websocket.Dialer{
			Proxy:            nil,
			NetDialContext:   netutil.DialWithDNSFallback,
			HandshakeTimeout: 12 * time.Second,
		}
		if directConn, _, directErr := directDialer.DialContext(ctx, wsURL, nil); directErr == nil {
			conn = directConn
			err = nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("dial signaling %s: %w", RedactURL(wsURL), err)
	}
	c := &Client{
		url:    RedactURL(wsURL),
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
		ticker := time.NewTicker(15 * time.Second)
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
		_ = c.conn.SetReadDeadline(time.Now().Add(35 * time.Second))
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
