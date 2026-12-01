package agent

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/panehop/panehop/internal/capture"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/input"
	"github.com/panehop/panehop/internal/protocol"
	"github.com/panehop/panehop/internal/signaling"
	"github.com/pion/webrtc/v4"
)

func TestEndToEndWebRTCStreamAndControl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 1. Start in-memory signaling server.
	sigSrv := signaling.NewServer(ice.Options{})
	ts := httptest.NewServer(sigSrv.Handler(nil))
	defer ts.Close()
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	// 2. Start PaneHop Agent with MockVideoSource & recording NoopInjector.
	recorder := input.NewNoopInjector(true)
	registeredCh := make(chan struct{}, 1)
	roomID := "777888999"
	pin := "246810"

	ag := New(Options{
		DeviceID:     roomID,
		PIN:          pin,
		SignalingURL: wsURL,
		CaptureCfg:   capture.Config{FPS: 20},
		VideoSourceFactory: func() capture.VideoSource {
			return capture.NewMockVideoSource()
		},
		InputInjector: recorder,
		OnStatus: func(s StatusSnapshot) {
			if s.Connected {
				select {
				case registeredCh <- struct{}{}:
				default:
				}
			}
		},
	})

	go func() {
		_ = ag.Run(ctx)
	}()

	select {
	case <-registeredCh:
	case <-ctx.Done():
		t.Fatalf("agent did not register in time")
	}

	// 3. Connect a simulated Pion WebRTC viewer.
	viewerWS, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("viewer ws dial: %v", err)
	}
	defer viewerWS.Close()
	var viewerWSMu sync.Mutex
	writeViewerWS := func(v any) error {
		viewerWSMu.Lock()
		defer viewerWSMu.Unlock()
		return viewerWS.WriteJSON(v)
	}

	viewerPC, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("viewer pc: %v", err)
	}
	defer viewerPC.Close()

	gotRTP := make(chan struct{}, 1)
	viewerPC.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		buf := make([]byte, 1500)
		if _, _, readErr := track.Read(buf); readErr == nil {
			select {
			case gotRTP <- struct{}{}:
			default:
			}
		}
	})

	dcReady := make(chan *webrtc.DataChannel, 1)
	viewerPC.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnOpen(func() {
			select {
			case dcReady <- dc:
			default:
			}
		})
	})

	viewerPC.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		payload, _ := json.Marshal(protocol.ICECandidatePayload{
			Candidate:        init.Candidate,
			SDPMid:           init.SDPMid,
			SDPMLineIndex:    init.SDPMLineIndex,
			UsernameFragment: init.UsernameFragment,
		})
		_ = writeViewerWS(protocol.SignalingMessage{
			Type:    protocol.TypeICECandidate,
			Payload: payload,
		})
	})

	// Join room.
	if err := writeViewerWS(protocol.SignalingMessage{
		Type:    protocol.TypeViewerJoin,
		RoomID:  roomID,
		PinHash: protocol.HashPin(roomID, pin),
	}); err != nil {
		t.Fatalf("viewer join write: %v", err)
	}

	// Pump viewer signaling messages.
	go func() {
		for {
			var msg protocol.SignalingMessage
			if err := viewerWS.ReadJSON(&msg); err != nil {
				return
			}
			switch msg.Type {
			case protocol.TypeOffer:
				var sdp protocol.SDPPayload
				_ = json.Unmarshal(msg.Payload, &sdp)
				_ = viewerPC.SetRemoteDescription(webrtc.SessionDescription{
					Type: webrtc.SDPTypeOffer,
					SDP:  sdp.SDP,
				})
				ans, err := viewerPC.CreateAnswer(nil)
				if err != nil {
					return
				}
				_ = viewerPC.SetLocalDescription(ans)
				ansPayload, _ := json.Marshal(protocol.SDPPayload{
					Type: ans.Type.String(),
					SDP:  ans.SDP,
				})
				_ = writeViewerWS(protocol.SignalingMessage{
					Type:    protocol.TypeAnswer,
					Payload: ansPayload,
				})
			case protocol.TypeICECandidate:
				var cand protocol.ICECandidatePayload
				_ = json.Unmarshal(msg.Payload, &cand)
				_ = viewerPC.AddICECandidate(webrtc.ICECandidateInit{
					Candidate:        cand.Candidate,
					SDPMid:           cand.SDPMid,
					SDPMLineIndex:    cand.SDPMLineIndex,
					UsernameFragment: cand.UsernameFragment,
				})
			}
		}
	}()

	// 4. Verify H.264 RTP video arrives.
	select {
	case <-gotRTP:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for H.264 RTP packet from agent")
	}

	// 5. Verify DataChannel mouse/key control reaches host injector.
	var dc *webrtc.DataChannel
	select {
	case dc = <-dcReady:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for control DataChannel")
	}

	moveMsg, _ := json.Marshal(protocol.ControlMessage{
		Type: protocol.ControlMouseMove,
		X:    0.42,
		Y:    0.73,
	})
	if err := dc.SendText(string(moveMsg)); err != nil {
		t.Fatalf("send mouse move: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		evts := recorder.Events()
		if len(evts) > 0 && evts[0].Type == protocol.ControlMouseMove && evts[0].X == 0.42 {
			return // Success!
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("host injector never received mouse_move event")
}
