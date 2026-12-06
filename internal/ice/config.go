package ice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/panehop/panehop/internal/netutil"
	"github.com/pion/webrtc/v4"
)

// ServerConfig is a JSON-serializable ICE server description shared with browsers.
type ServerConfig struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// DefaultSTUNServers provides free, unlimited global STUN servers for P2P / IPv6 hole punching.
func DefaultSTUNServers() []ServerConfig {
	return []ServerConfig{
		{URLs: []string{"stun:stun.cloudflare.com:3478"}},
		{URLs: []string{"stun:stun.l.google.com:19302"}},
	}
}

// Options configures optional TURN relays (Cloudflare Realtime TURN or custom coturn).
type Options struct {
	CFTurnKeyID    string
	CFTurnAPIToken string
	CustomTURNURL  string
	CustomTURNUser string
	CustomTURNPass string
	SignalingHTTP  string // Optional signaling server base URL to query /api/ice-servers
	AccessKey      string // Optional access key for protected signaling servers
}

// Resolve builds the merged list of STUN + TURN servers.
func Resolve(ctx context.Context, opts Options) []ServerConfig {
	servers := DefaultSTUNServers()

	// 1. User-supplied custom TURN (e.g. Oracle Free Tier coturn)
	if strings.TrimSpace(opts.CustomTURNURL) != "" {
		servers = append(servers, ServerConfig{
			URLs:       []string{strings.TrimSpace(opts.CustomTURNURL)},
			Username:   strings.TrimSpace(opts.CustomTURNUser),
			Credential: strings.TrimSpace(opts.CustomTURNPass),
		})
	}

	// 2. Direct Cloudflare Realtime TURN (BYO 1TB/mo free tier)
	if strings.TrimSpace(opts.CFTurnKeyID) != "" && strings.TrimSpace(opts.CFTurnAPIToken) != "" {
		if cfServers, err := FetchCloudflareTURN(ctx, opts.CFTurnKeyID, opts.CFTurnAPIToken, 86400); err == nil {
			servers = append(servers, cfServers...)
		}
	} else if strings.TrimSpace(opts.SignalingHTTP) != "" {
		// 3. Otherwise ask signaling server for short-lived TURN credentials if configured there
		if remoteServers, err := FetchFromSignaling(ctx, opts.SignalingHTTP, opts.AccessKey); err == nil && len(remoteServers) > 0 {
			servers = remoteServers
		}
	}

	return servers
}

// ToPion converts ServerConfig entries to Pion WebRTC ICEServer structs.
func ToPion(servers []ServerConfig) []webrtc.ICEServer {
	out := make([]webrtc.ICEServer, 0, len(servers))
	for _, s := range servers {
		if len(s.URLs) == 0 {
			continue
		}
		out = append(out, webrtc.ICEServer{
			URLs:           s.URLs,
			Username:       s.Username,
			Credential:     s.Credential,
			CredentialType: webrtc.ICECredentialTypePassword,
		})
	}
	return out
}

// FetchCloudflareTURN requests short-lived TURN credentials from Cloudflare Realtime API.
func FetchCloudflareTURN(ctx context.Context, keyID, apiToken string, ttlSeconds int) ([]ServerConfig, error) {
	if ttlSeconds <= 0 {
		ttlSeconds = 86400
	}
	endpoint := fmt.Sprintf(
		"https://rtc.live.cloudflare.com/v1/turn/keys/%s/credentials/generate-ice-servers",
		strings.TrimSpace(keyID),
	)
	body, _ := json.Marshal(map[string]int{"ttl": ttlSeconds})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiToken))
	req.Header.Set("Content-Type", "application/json")

	client := netutil.NewHTTPClient(8 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("cloudflare turn api returned %d", resp.StatusCode)
	}

	var parsed struct {
		ICEServers []ServerConfig `json:"iceServers"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	return parsed.ICEServers, nil
}

// FetchFromSignaling queries a PaneHop signaling server's /api/ice-servers endpoint,
// retrying once on transient network/DNS errors so hosts reliably obtain TURN credentials.
func FetchFromSignaling(ctx context.Context, baseURL, accessKey string) ([]ServerConfig, error) {
	u := strings.TrimRight(baseURL, "/") + "/api/ice-servers"
	client := netutil.NewHTTPClient(6 * time.Second)

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(accessKey) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(accessKey))
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		var parsed struct {
			ICEServers []ServerConfig `json:"iceServers"`
		}
		statusCode := resp.StatusCode
		decodeErr := json.NewDecoder(resp.Body).Decode(&parsed)
		_ = resp.Body.Close()
		if statusCode != http.StatusOK {
			lastErr = fmt.Errorf("signaling ice endpoint returned %d", statusCode)
			if statusCode >= 400 && statusCode < 500 {
				return nil, lastErr
			}
			continue
		}
		if decodeErr != nil {
			lastErr = decodeErr
			continue
		}
		return parsed.ICEServers, nil
	}
	return nil, lastErr
}

// WebSocketToHTTP converts ws:// or wss:// signaling URL to its clean http(s):// origin (stripping /ws and query params).
func WebSocketToHTTP(wsURL string) string {
	u := strings.TrimSpace(wsURL)
	if u == "" {
		return ""
	}
	if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
		scheme := parsed.Scheme
		switch scheme {
		case "wss":
			scheme = "https"
		case "ws":
			scheme = "http"
		}
		if scheme == "http" || scheme == "https" {
			return scheme + "://" + parsed.Host
		}
	}
	if strings.HasPrefix(u, "wss://") {
		u = "https://" + strings.TrimPrefix(u, "wss://")
	} else if strings.HasPrefix(u, "ws://") {
		u = "http://" + strings.TrimPrefix(u, "ws://")
	}
	if idx := strings.IndexByte(u, '?'); idx >= 0 {
		u = u[:idx]
	}
	u = strings.TrimSuffix(u, "/ws")
	return strings.TrimRight(u, "/")
}
