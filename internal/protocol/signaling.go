package protocol

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

// MessageType identifies signaling envelopes exchanged over WebSocket.
type MessageType string

const (
	TypeHostRegister MessageType = "host_register"
	TypeRegistered   MessageType = "registered"
	TypeViewerJoin   MessageType = "viewer_join"
	TypeViewerJoined MessageType = "viewer_joined"
	TypeOffer        MessageType = "offer"
	TypeAnswer       MessageType = "answer"
	TypeICECandidate MessageType = "ice_candidate"
	TypePeerLeft     MessageType = "peer_left"
	TypePing         MessageType = "ping"
	TypePong         MessageType = "pong"
	TypeError        MessageType = "error"
)

// SignalingMessage is the top-level JSON envelope for all signaling frames.
type SignalingMessage struct {
	Type     MessageType     `json:"type"`
	RoomID   string          `json:"room_id,omitempty"`
	PeerID   string          `json:"peer_id,omitempty"`
	TargetID string          `json:"target_id,omitempty"`
	PinHash  string          `json:"pin_hash,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
	Error    string          `json:"error,omitempty"`
}

// HostMeta carries optional device metadata reported during host_register for automatic fleet discovery.
type HostMeta struct {
	Name    string `json:"name,omitempty"`
	OS      string `json:"os,omitempty"`      // "windows" | "macos" | "linux"
	Group   string `json:"group,omitempty"`   // e.g. "办公室", "家里"
	Version string `json:"version,omitempty"` // e.g. "0.5.0"
	LocalIP string `json:"local_ip,omitempty"`
}

// SDPPayload carries WebRTC session descriptions.
type SDPPayload struct {
	Type string `json:"type"`
	SDP  string `json:"sdp"`
}

// ICECandidatePayload carries trickle ICE candidates.
type ICECandidatePayload struct {
	Candidate        string  `json:"candidate"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment *string `json:"usernameFragment,omitempty"`
}

// NormalizeRoomID strips whitespace and hyphens so "482-910-374" and "482910374" match.
func NormalizeRoomID(raw string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	return cleaned
}

// FormatRoomID formats a 9-digit device code as "XXX-XXX-XXX".
func FormatRoomID(raw string) string {
	c := NormalizeRoomID(raw)
	if len(c) == 9 {
		return c[0:3] + "-" + c[3:6] + "-" + c[6:9]
	}
	return c
}

// HashPin returns hex(sha256(roomID + ":" + pin)) so raw PINs never traverse the signaling wire.
func HashPin(roomID, pin string) string {
	norm := NormalizeRoomID(roomID)
	sum := sha256.Sum256([]byte(norm + ":" + strings.TrimSpace(pin)))
	return hex.EncodeToString(sum[:])
}

// GenerateDeviceID generates a cryptographically random 9-digit device code.
func GenerateDeviceID() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000000))
	if err != nil {
		return "100000001"
	}
	return fmt.Sprintf("%09d", n.Int64()+100000000)
}

// GeneratePIN generates a cryptographically random 6-digit access PIN.
func GeneratePIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "123456"
	}
	return fmt.Sprintf("%06d", n.Int64()+100000)
}
