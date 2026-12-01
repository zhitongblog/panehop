package signaling

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/protocol"
)

func TestSignalingAuthAndRelay(t *testing.T) {
	srv := NewServer(ice.Options{})
	ts := httptest.NewServer(srv.Handler(nil))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	hostConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("host dial: %v", err)
	}
	defer hostConn.Close()

	roomID := "482-910-374"
	pin := "654321"
	pinHash := protocol.HashPin(roomID, pin)

	if err := hostConn.WriteJSON(protocol.SignalingMessage{
		Type:    protocol.TypeHostRegister,
		RoomID:  roomID,
		PinHash: pinHash,
	}); err != nil {
		t.Fatalf("host register write: %v", err)
	}

	var regResp protocol.SignalingMessage
	if err := hostConn.ReadJSON(&regResp); err != nil {
		t.Fatalf("host register read: %v", err)
	}
	if regResp.Type != protocol.TypeRegistered || regResp.RoomID != "482910374" {
		t.Fatalf("unexpected register response: %+v", regResp)
	}

	// Viewer with WRONG PIN must be rejected.
	badViewer, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("bad viewer dial: %v", err)
	}
	defer badViewer.Close()

	_ = badViewer.WriteJSON(protocol.SignalingMessage{
		Type:    protocol.TypeViewerJoin,
		RoomID:  roomID,
		PinHash: protocol.HashPin(roomID, "000000"),
	})
	var errResp protocol.SignalingMessage
	if err := badViewer.ReadJSON(&errResp); err != nil {
		t.Fatalf("bad viewer read: %v", err)
	}
	if errResp.Type != protocol.TypeError {
		t.Fatalf("expected error for wrong PIN, got %+v", errResp)
	}

	// Viewer with CORRECT PIN succeeds and exchanges Offer/Answer.
	viewerConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("viewer dial: %v", err)
	}
	defer viewerConn.Close()

	_ = viewerConn.WriteJSON(protocol.SignalingMessage{
		Type:    protocol.TypeViewerJoin,
		RoomID:  roomID,
		PinHash: pinHash,
	})

	_ = viewerConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var vJoined protocol.SignalingMessage
	if err := viewerConn.ReadJSON(&vJoined); err != nil {
		t.Fatalf("viewer join read: %v", err)
	}
	if vJoined.Type != protocol.TypeViewerJoined || vJoined.PeerID == "" {
		t.Fatalf("unexpected viewer join resp: %+v", vJoined)
	}

	_ = hostConn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hJoined protocol.SignalingMessage
	if err := hostConn.ReadJSON(&hJoined); err != nil {
		t.Fatalf("host join notification read: %v", err)
	}
	if hJoined.Type != protocol.TypeViewerJoined || hJoined.PeerID != vJoined.PeerID {
		t.Fatalf("host did not receive matching viewer peer id: %+v", hJoined)
	}

	// Forward an offer from host to viewer.
	payload, _ := json.Marshal(protocol.SDPPayload{Type: "offer", SDP: "v=0\r\n"})
	_ = hostConn.WriteJSON(protocol.SignalingMessage{
		Type:     protocol.TypeOffer,
		TargetID: vJoined.PeerID,
		Payload:  payload,
	})

	var offerMsg protocol.SignalingMessage
	if err := viewerConn.ReadJSON(&offerMsg); err != nil {
		t.Fatalf("viewer offer read: %v", err)
	}
	if offerMsg.Type != protocol.TypeOffer {
		t.Fatalf("expected offer, got %+v", offerMsg)
	}
}

func TestSignalingAccessKeyProtection(t *testing.T) {
	srv := NewServer(ice.Options{AccessKey: "super-secret-key"})
	ts := httptest.NewServer(srv.Handler(nil))
	defer ts.Close()

	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	// Missing key must fail with 401.
	if _, resp, err := websocket.DefaultDialer.Dial(wsBase, nil); err == nil || (resp != nil && resp.StatusCode != 401) {
		t.Fatalf("expected 401 without access key, got err=%v resp=%v", err, resp)
	}

	// Wrong key must fail with 401.
	if _, resp, err := websocket.DefaultDialer.Dial(wsBase+"?key=wrong", nil); err == nil || (resp != nil && resp.StatusCode != 401) {
		t.Fatalf("expected 401 with wrong access key, got err=%v resp=%v", err, resp)
	}

	// Correct key succeeds.
	conn, _, err := websocket.DefaultDialer.Dial(wsBase+"?key=super-secret-key", nil)
	if err != nil {
		t.Fatalf("expected dial success with valid key, got %v", err)
	}
	_ = conn.Close()
}
