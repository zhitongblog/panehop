package agent

import (
	"encoding/json"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/panehop/panehop/internal/clipboard"
	"github.com/panehop/panehop/internal/input"
	"github.com/panehop/panehop/internal/protocol"
	"github.com/panehop/panehop/internal/screen"
	"github.com/panehop/panehop/internal/signaling"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

func shouldUseICEInterface(name string) bool {
	lower := strings.ToLower(name)
	for _, prefix := range []string{"awdl", "llw", "anpi", "bridge", "ap", "gif", "stf", "docker", "veth", "virbr", "vmnet", "vboxnet"} {
		if strings.HasPrefix(lower, prefix) {
			return false
		}
	}
	return true
}

// shouldUseICEIP filters out proxy fake-IP ranges (198.18.0.0/15 used by Clash/Surge TUN)
// and link-local addresses while preserving real LAN and Tailscale/WireGuard IPs.
func shouldUseICEIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		// 198.18.0.0/15 (RFC 2544 benchmarking / proxy TUN fake-IP)
		if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
			return false
		}
	}
	return true
}

type viewerSession struct {
	peerID     string
	pc         *webrtc.PeerConnection
	videoTrack *webrtc.TrackLocalStaticSample
	controlDC  *webrtc.DataChannel

	mu         sync.Mutex
	closed     bool
	remoteDesc bool
	pendingICE []webrtc.ICECandidateInit
	lastClip   string
	clipStop   chan struct{}
}

func newViewerSession(
	peerID string,
	iceServers []webrtc.ICEServer,
	sigClient *signaling.Client,
	injector input.Injector,
	readOnly bool,
	onKeyframe func(),
	onSetResolution func(w, h int, restore bool),
	onSetQuality func(bitrateKbps, fps, maxW, maxH int),
	onClosed func(peerID string),
) (*viewerSession, error) {
	se := webrtc.SettingEngine{}
	se.SetInterfaceFilter(shouldUseICEInterface)
	se.SetIPFilter(shouldUseICEIP)
	se.SetICETimeouts(15*time.Second, 30*time.Second, 2*time.Second)

	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	pc, err := api.NewPeerConnection(webrtc.Configuration{
		ICEServers: iceServers,
	})
	if err != nil {
		return nil, err
	}

	videoTrack, err := webrtc.NewTrackLocalStaticSample(
		webrtc.RTPCodecCapability{
			MimeType:    webrtc.MimeTypeH264,
			ClockRate:   90000,
			SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
		},
		"panehop-video",
		"panehop-screen",
	)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	rtpSender, err := pc.AddTrack(videoTrack)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	// Read incoming RTCP packets so PLI/FIR immediately triggers a keyframe.
	go func() {
		rtcpBuf := make([]byte, 1500)
		for {
			n, _, rtcpErr := rtpSender.Read(rtcpBuf)
			if rtcpErr != nil {
				return
			}
			pkts, parseErr := rtcp.Unmarshal(rtcpBuf[:n])
			if parseErr != nil {
				continue
			}
			for _, p := range pkts {
				switch p.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					if onKeyframe != nil {
						onKeyframe()
					}
				}
			}
		}
	}()

	dc, err := pc.CreateDataChannel("control", nil)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	vs := &viewerSession{
		peerID:     peerID,
		pc:         pc,
		videoTrack: videoTrack,
		controlDC:  dc,
		clipStop:   make(chan struct{}),
	}

	dc.OnOpen(func() {
		if onKeyframe != nil {
			onKeyframe()
		}
		if !readOnly {
			go vs.watchHostClipboard()
		}
	})

	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		var ctrl protocol.ControlMessage
		if err := json.Unmarshal(msg.Data, &ctrl); err != nil {
			return
		}
		switch ctrl.Type {
		case protocol.ControlPing:
			resp, _ := json.Marshal(protocol.ControlMessage{
				Type:      protocol.ControlPong,
				Timestamp: ctrl.Timestamp,
			})
			_ = dc.SendText(string(resp))
		case protocol.ControlRequestKeyframe:
			if onKeyframe != nil {
				onKeyframe()
			}
		case protocol.ControlPrivacyScreen:
			if !readOnly {
				screen.SetPrivacyScreen(ctrl.Enabled)
			}
		case protocol.ControlSetResolution:
			if !readOnly && onSetResolution != nil {
				go onSetResolution(ctrl.Width, ctrl.Height, ctrl.Restore)
			}
		case protocol.ControlSetQuality:
			if onSetQuality != nil {
				go onSetQuality(ctrl.BitrateKbps, ctrl.FPS, ctrl.Width, ctrl.Height)
			}
		case protocol.ControlReleaseKeys:
			if !readOnly && injector != nil {
				input.ReleaseAll(injector)
			}
		case protocol.ControlClipboardSet:
			if !readOnly && ctrl.Text != "" {
				vs.mu.Lock()
				vs.lastClip = ctrl.Text
				vs.mu.Unlock()
				_ = clipboard.WriteText(ctrl.Text)
			}
		default:
			if !readOnly && injector != nil {
				_ = injector.Handle(ctrl)
			}
		}
	})

	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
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
		_ = sigClient.Send(protocol.SignalingMessage{
			Type:     protocol.TypeICECandidate,
			TargetID: peerID,
			Payload:  payload,
		})
	})

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("[panehop] viewer %s connection state: %s", peerID, state.String())
		if state == webrtc.PeerConnectionStateConnected && onKeyframe != nil {
			onKeyframe()
		}
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			vs.Close()
			if onClosed != nil {
				onClosed(peerID)
			}
		}
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		_ = pc.Close()
		return nil, err
	}

	offerPayload, _ := json.Marshal(protocol.SDPPayload{
		Type: offer.Type.String(),
		SDP:  offer.SDP,
	})
	if err := sigClient.Send(protocol.SignalingMessage{
		Type:     protocol.TypeOffer,
		TargetID: peerID,
		Payload:  offerPayload,
	}); err != nil {
		_ = pc.Close()
		return nil, err
	}

	return vs, nil
}

func (vs *viewerSession) SetAnswer(sdp protocol.SDPPayload) error {
	vs.mu.Lock()
	defer vs.mu.Unlock()
	if vs.closed {
		return nil
	}
	err := vs.pc.SetRemoteDescription(webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  sdp.SDP,
	})
	if err != nil {
		return err
	}
	vs.remoteDesc = true
	for _, c := range vs.pendingICE {
		_ = vs.pc.AddICECandidate(c)
	}
	vs.pendingICE = nil
	return nil
}

func (vs *viewerSession) AddICECandidate(c protocol.ICECandidatePayload) error {
	init := webrtc.ICECandidateInit{
		Candidate:        c.Candidate,
		SDPMid:           c.SDPMid,
		SDPMLineIndex:    c.SDPMLineIndex,
		UsernameFragment: c.UsernameFragment,
	}
	vs.mu.Lock()
	defer vs.mu.Unlock()
	if vs.closed {
		return nil
	}
	if !vs.remoteDesc {
		vs.pendingICE = append(vs.pendingICE, init)
		return nil
	}
	return vs.pc.AddICECandidate(init)
}

func (vs *viewerSession) WriteSample(s media.Sample) error {
	vs.mu.Lock()
	closed := vs.closed
	vs.mu.Unlock()
	if closed {
		return nil
	}
	return vs.videoTrack.WriteSample(s)
}

func (vs *viewerSession) IsConnected() bool {
	vs.mu.Lock()
	closed := vs.closed
	vs.mu.Unlock()
	if closed || vs.pc == nil {
		return false
	}
	return vs.pc.ConnectionState() == webrtc.PeerConnectionStateConnected
}

func (vs *viewerSession) watchHostClipboard() {
	if initText, err := clipboard.ReadText(); err == nil {
		vs.mu.Lock()
		vs.lastClip = initText
		vs.mu.Unlock()
	}

	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-vs.clipStop:
			return
		case <-ticker.C:
			text, err := clipboard.ReadText()
			if err != nil || text == "" {
				continue
			}
			vs.mu.Lock()
			if vs.closed {
				vs.mu.Unlock()
				return
			}
			if text == vs.lastClip {
				vs.mu.Unlock()
				continue
			}
			vs.lastClip = text
			vs.mu.Unlock()

			msg, _ := json.Marshal(protocol.ControlMessage{
				Type: protocol.ControlClipboardSet,
				Text: text,
			})
			_ = vs.controlDC.SendText(string(msg))
		}
	}
}

func (vs *viewerSession) Close() {
	vs.mu.Lock()
	if vs.closed {
		vs.mu.Unlock()
		return
	}
	vs.closed = true
	if vs.clipStop != nil {
		close(vs.clipStop)
	}
	vs.mu.Unlock()
	_ = vs.pc.Close()
}
