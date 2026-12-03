package signaling

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/protocol"
)

type clientConn struct {
	id     string
	role   string // "host" or "viewer"
	roomID string
	conn   *websocket.Conn
	writeM sync.Mutex
}

func (c *clientConn) send(msg protocol.SignalingMessage) error {
	c.writeM.Lock()
	defer c.writeM.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteJSON(msg)
}

type room struct {
	id      string
	pinHash string
	host    *clientConn
	viewers map[string]*clientConn
}

// Server is a lightweight, zero-dependency WebSocket signaling hub for PaneHop.
type Server struct {
	mu        sync.RWMutex
	rooms     map[string]*room
	upgrader  websocket.Upgrader
	iceOpts   ice.Options
	accessKey string
}

// NewServer creates a signaling server with optional TURN credential minting.
func NewServer(iceOpts ice.Options) *Server {
	return &Server{
		rooms:     make(map[string]*room),
		iceOpts:   iceOpts,
		accessKey: strings.TrimSpace(iceOpts.AccessKey),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (s *Server) isAuthorized(r *http.Request) bool {
	if s.accessKey == "" {
		return true
	}
	if q := strings.TrimSpace(r.URL.Query().Get("key")); subtle.ConstantTimeCompare([]byte(q), []byte(s.accessKey)) == 1 {
		return true
	}
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.accessKey)) == 1 {
			return true
		}
	}
	return false
}

// Handler returns an http.Handler exposing /ws, /api/ice-servers, and /healthz.
func (s *Server) Handler(staticFS http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.HandleWS)
	mux.HandleFunc("/api/ice-servers", s.HandleICEServers)
	mux.HandleFunc("/api/presence", s.HandlePresence)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"panehop-signal"}`))
	})
	if staticFS != nil {
		mux.Handle("/", staticFS)
	}
	return corsMiddleware(mux)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// HandleICEServers returns free STUN + optional Cloudflare/custom TURN servers.
func (s *Server) HandleICEServers(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthorized(r) {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	servers := ice.Resolve(ctx, s.iceOpts)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"iceServers": servers,
	})
}

// HandlePresence reports online status for a comma-separated list of device IDs.
func (s *Server) HandlePresence(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthorized(r) {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	rawIDs := strings.Split(r.URL.Query().Get("ids"), ",")
	online := make(map[string]bool, len(rawIDs))
	s.mu.RLock()
	for _, raw := range rawIDs {
		id := protocol.NormalizeRoomID(raw)
		if id == "" {
			continue
		}
		rm, ok := s.rooms[id]
		online[id] = ok && rm.host != nil
	}
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"online": online})
}

// HandleWS upgrades and manages a single host or viewer WebSocket session.
func (s *Server) HandleWS(w http.ResponseWriter, r *http.Request) {
	if !s.isAuthorized(r) {
		http.Error(w, "unauthorized: invalid or missing access key", http.StatusUnauthorized)
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &clientConn{
		id:   uuid.NewString(),
		conn: ws,
	}
	defer s.cleanupClient(c)

	for {
		var msg protocol.SignalingMessage
		if err := ws.ReadJSON(&msg); err != nil {
			return
		}
		s.dispatch(c, msg)
	}
}

func (s *Server) dispatch(c *clientConn, msg protocol.SignalingMessage) {
	switch msg.Type {
	case protocol.TypePing:
		_ = c.send(protocol.SignalingMessage{Type: protocol.TypePong})

	case protocol.TypeHostRegister:
		roomID := protocol.NormalizeRoomID(msg.RoomID)
		if roomID == "" || msg.PinHash == "" {
			_ = c.send(protocol.SignalingMessage{Type: protocol.TypeError, Error: "room_id and pin_hash are required"})
			return
		}
		s.mu.Lock()
		if existing, ok := s.rooms[roomID]; ok && existing.host != nil && existing.host != c {
			_ = existing.host.conn.Close()
		}
		s.rooms[roomID] = &room{
			id:      roomID,
			pinHash: msg.PinHash,
			host:    c,
			viewers: make(map[string]*clientConn),
		}
		c.role = "host"
		c.roomID = roomID
		s.mu.Unlock()

		_ = c.send(protocol.SignalingMessage{
			Type:   protocol.TypeRegistered,
			RoomID: roomID,
			PeerID: c.id,
		})

	case protocol.TypeViewerJoin:
		roomID := protocol.NormalizeRoomID(msg.RoomID)
		s.mu.Lock()
		rm, ok := s.rooms[roomID]
		if !ok || rm.host == nil {
			s.mu.Unlock()
			_ = c.send(protocol.SignalingMessage{Type: protocol.TypeError, Error: "device offline or not found"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(rm.pinHash), []byte(msg.PinHash)) != 1 {
			s.mu.Unlock()
			_ = c.send(protocol.SignalingMessage{Type: protocol.TypeError, Error: "invalid access PIN"})
			return
		}
		c.role = "viewer"
		c.roomID = roomID
		rm.viewers[c.id] = c
		host := rm.host
		s.mu.Unlock()

		// Notify viewer of its assigned peer_id, and notify host to initiate WebRTC offer.
		_ = c.send(protocol.SignalingMessage{
			Type:   protocol.TypeViewerJoined,
			RoomID: roomID,
			PeerID: c.id,
		})
		_ = host.send(protocol.SignalingMessage{
			Type:   protocol.TypeViewerJoined,
			RoomID: roomID,
			PeerID: c.id,
		})

	case protocol.TypeOffer, protocol.TypeAnswer, protocol.TypeICECandidate:
		s.forward(c, msg)

	default:
		_ = c.send(protocol.SignalingMessage{Type: protocol.TypeError, Error: "unknown message type"})
	}
}

func (s *Server) forward(sender *clientConn, msg protocol.SignalingMessage) {
	if sender.roomID == "" {
		_ = sender.send(protocol.SignalingMessage{Type: protocol.TypeError, Error: "not joined to any room"})
		return
	}
	s.mu.RLock()
	rm, ok := s.rooms[sender.roomID]
	if !ok {
		s.mu.RUnlock()
		return
	}

	var target *clientConn
	if sender.role == "host" {
		target = rm.viewers[msg.TargetID]
	} else {
		target = rm.host
	}
	s.mu.RUnlock()

	if target == nil {
		return
	}
	msg.RoomID = sender.roomID
	msg.PeerID = sender.id
	_ = target.send(msg)
}

func (s *Server) cleanupClient(c *clientConn) {
	_ = c.conn.Close()
	if c.roomID == "" {
		return
	}

	s.mu.Lock()
	rm, ok := s.rooms[c.roomID]
	if !ok {
		s.mu.Unlock()
		return
	}

	if c.role == "host" && rm.host == c {
		viewers := make([]*clientConn, 0, len(rm.viewers))
		for _, v := range rm.viewers {
			viewers = append(viewers, v)
		}
		delete(s.rooms, c.roomID)
		s.mu.Unlock()

		for _, v := range viewers {
			_ = v.send(protocol.SignalingMessage{
				Type:   protocol.TypePeerLeft,
				RoomID: c.roomID,
				PeerID: c.id,
			})
		}
		return
	}

	if c.role == "viewer" {
		delete(rm.viewers, c.id)
		host := rm.host
		s.mu.Unlock()

		if host != nil {
			_ = host.send(protocol.SignalingMessage{
				Type:   protocol.TypePeerLeft,
				RoomID: c.roomID,
				PeerID: c.id,
			})
		}
		return
	}

	s.mu.Unlock()
}
