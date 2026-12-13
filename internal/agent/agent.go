package agent

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/panehop/panehop/internal/capture"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/input"
	"github.com/panehop/panehop/internal/protocol"
	"github.com/panehop/panehop/internal/screen"
	"github.com/panehop/panehop/internal/signaling"
	"github.com/pion/webrtc/v4/pkg/media"
)

// StatusSnapshot reports live agent state to UIs or CLIs.
type StatusSnapshot struct {
	Connected     bool   `json:"connected"`
	SignalingURL  string `json:"signaling_url"`
	DeviceID      string `json:"device_id"`
	ActiveViewers int    `json:"active_viewers"`
	LastError     string `json:"last_error,omitempty"`
}

// Options configures a PaneHop host agent.
type Options struct {
	DeviceID         string
	PIN              string
	SignalingURL     string
	HostMeta         protocol.HostMeta
	ICEOptions       ice.Options
	CaptureCfg       capture.Config
	ReadOnly         bool
	KeepAwake        bool
	PrivacyScreen    bool
	DisconnectAction string // "keep" (default) | "lock" | "sleep_display"

	// Optional dependency overrides (used by tests or custom backends).
	VideoSourceFactory func() capture.VideoSource
	InputInjector      input.Injector
	OnStatus           func(StatusSnapshot)
}

// Agent hosts a machine for remote desktop control over WebRTC.
type Agent struct {
	opts Options

	mu            sync.Mutex
	sigClient     *signaling.Client
	sessions      map[string]*viewerSession
	videoSrc      capture.VideoSource
	captureCancel context.CancelFunc
	connected     bool
	lastErr       string
}

func New(opts Options) *Agent {
	if opts.DeviceID == "" {
		opts.DeviceID = protocol.GenerateDeviceID()
	}
	opts.DeviceID = protocol.NormalizeRoomID(opts.DeviceID)
	if opts.PIN == "" {
		opts.PIN = protocol.GeneratePIN()
	}
	if opts.CaptureCfg.FPS <= 0 {
		opts.CaptureCfg = capture.DefaultConfig()
	}
	if opts.VideoSourceFactory == nil {
		opts.VideoSourceFactory = capture.NewPlatformSource
	}
	if opts.InputInjector == nil {
		opts.InputInjector = input.NewPlatformInjector()
	}
	return &Agent{
		opts:     opts,
		sessions: make(map[string]*viewerSession),
	}
}

// Run connects to the signaling server and keeps reconnecting until ctx is cancelled.
// Signaling disconnects NEVER tear down already-established WebRTC P2P/TURN sessions.
func (a *Agent) Run(ctx context.Context) error {
	backoff := time.Second
	for {
		wasConnected, err := a.runOnce(ctx)
		if ctx.Err() != nil {
			a.stopAllSessions()
			return ctx.Err()
		}
		if wasConnected {
			backoff = time.Second
		}
		a.setStatus(false, errString(err))
		log.Printf("[panehop] signaling disconnected (%v), retrying in %s (keeping active WebRTC sessions alive)", err, backoff)

		select {
		case <-ctx.Done():
			a.stopAllSessions()
			return ctx.Err()
		case <-time.After(backoff):
		}
		if backoff < 15*time.Second {
			backoff *= 2
		}
	}
}

func (a *Agent) runOnce(ctx context.Context) (bool, error) {
	client, err := signaling.Dial(ctx, a.opts.SignalingURL)
	if err != nil {
		return false, err
	}

	a.mu.Lock()
	a.sigClient = client
	a.mu.Unlock()
	defer func() {
		_ = client.Close()
		a.mu.Lock()
		if a.sigClient == client {
			a.sigClient = nil
		}
		a.mu.Unlock()
	}()

	var metaPayload json.RawMessage
	if b, err := json.Marshal(a.opts.HostMeta); err == nil {
		metaPayload = b
	}

	err = client.Send(protocol.SignalingMessage{
		Type:    protocol.TypeHostRegister,
		RoomID:  a.opts.DeviceID,
		PinHash: protocol.HashPin(a.opts.DeviceID, a.opts.PIN),
		Payload: metaPayload,
	})
	if err != nil {
		return false, err
	}

	registered := false
	err = client.ReadLoop(ctx, func(msg protocol.SignalingMessage) {
		if msg.Type == protocol.TypeRegistered {
			registered = true
		}
		a.handleSignaling(ctx, client, msg)
	})
	return registered, err
}

func (a *Agent) handleSignaling(ctx context.Context, client *signaling.Client, msg protocol.SignalingMessage) {
	switch msg.Type {
	case protocol.TypeRegistered:
		a.setStatus(true, "")
		log.Printf("[panehop] registered device %s on %s", protocol.FormatRoomID(a.opts.DeviceID), signaling.RedactURL(a.opts.SignalingURL))

	case protocol.TypeViewerJoined:
		a.startViewerSession(ctx, client, msg.PeerID)

	case protocol.TypeAnswer:
		var sdp protocol.SDPPayload
		if err := json.Unmarshal(msg.Payload, &sdp); err != nil {
			return
		}
		a.mu.Lock()
		vs := a.sessions[msg.PeerID]
		a.mu.Unlock()
		if vs != nil {
			if err := vs.SetAnswer(sdp); err != nil {
				log.Printf("[panehop] set answer failed for %s: %v", msg.PeerID, err)
			}
		}

	case protocol.TypeICECandidate:
		var cand protocol.ICECandidatePayload
		if err := json.Unmarshal(msg.Payload, &cand); err != nil {
			return
		}
		a.mu.Lock()
		vs := a.sessions[msg.PeerID]
		a.mu.Unlock()
		if vs != nil {
			_ = vs.AddICECandidate(cand)
		}

	case protocol.TypePeerLeft:
		// If WebRTC media/ICE is already connected, ignore transient signaling WS drops;
		// real disconnects are handled by PeerConnectionStateFailed / Closed.
		a.mu.Lock()
		vs := a.sessions[msg.PeerID]
		a.mu.Unlock()
		if vs != nil && vs.IsConnected() {
			log.Printf("[panehop] ignoring signaling peer_left for %s (WebRTC still connected)", msg.PeerID)
			return
		}
		a.removeSession(msg.PeerID)

	case protocol.TypeError:
		log.Printf("[panehop] signaling error: %s", msg.Error)
		a.setStatus(false, msg.Error)
	}
}

func (a *Agent) startViewerSession(ctx context.Context, client *signaling.Client, peerID string) {
	iceOpts := a.opts.ICEOptions
	if iceOpts.SignalingHTTP == "" {
		iceOpts.SignalingHTTP = ice.WebSocketToHTTP(a.opts.SignalingURL)
	}
	iceServers := ice.ToPion(ice.Resolve(ctx, iceOpts))

	vs, err := newViewerSession(
		peerID,
		iceServers,
		client,
		a.opts.InputInjector,
		a.opts.ReadOnly,
		func() { a.requestKeyframe() },
		func(w, h int, restore bool) { a.applyResolution(ctx, w, h, restore) },
		func(bitrateKbps, fps, maxW, maxH int) { a.applyQuality(ctx, bitrateKbps, fps, maxW, maxH) },
		func(id string) { a.removeSession(id) },
	)
	if err != nil {
		log.Printf("[panehop] failed to create viewer session %s: %v", peerID, err)
		return
	}

	a.mu.Lock()
	a.sessions[peerID] = vs
	needCapture := a.videoSrc == nil
	a.mu.Unlock()

	if needCapture {
		if a.opts.KeepAwake {
			screen.SetKeepAwake(true)
		}
		if a.opts.PrivacyScreen {
			screen.SetPrivacyScreen(true)
		}
		a.ensureCaptureStarted(ctx)
	} else {
		a.requestKeyframe()
	}
	a.emitStatus()
}

func (a *Agent) ensureCaptureStarted(parentCtx context.Context) {
	a.mu.Lock()
	if a.videoSrc != nil {
		a.mu.Unlock()
		return
	}
	src := a.opts.VideoSourceFactory()
	capCtx, cancel := context.WithCancel(parentCtx)
	a.videoSrc = src
	a.captureCancel = cancel
	a.mu.Unlock()

	frames, err := src.Start(capCtx, a.opts.CaptureCfg)
	if err != nil {
		log.Printf("[panehop] screen capture start error: %v", err)
		a.setStatus(a.connected, "Screen capture error: "+err.Error())
		a.mu.Lock()
		a.videoSrc = nil
		a.captureCancel = nil
		a.mu.Unlock()
		cancel()
		return
	}

	go func() {
		var frameCount int
		for frame := range frames {
			frameCount++
			if frameCount == 1 {
				log.Printf("[panehop] capture started: first H.264 frame %d bytes (keyframe=%v)", len(frame.Data), frame.IsKeyframe)
			}
			a.mu.Lock()
			list := make([]*viewerSession, 0, len(a.sessions))
			for _, s := range a.sessions {
				list = append(list, s)
			}
			a.mu.Unlock()

			sample := media.Sample{
				Data:     frame.Data,
				Duration: frame.Duration,
			}
			for _, s := range list {
				_ = s.WriteSample(sample)
			}
		}
		log.Printf("[panehop] capture loop ended after %d frames", frameCount)
	}()
}

func (a *Agent) requestKeyframe() {
	a.mu.Lock()
	src := a.videoSrc
	a.mu.Unlock()
	if src != nil {
		src.RequestKeyframe()
	}
}

func (a *Agent) applyResolution(parentCtx context.Context, w, h int, restore bool) {
	var changed bool
	var err error
	if restore {
		changed, err = screen.RestoreResolution()
		if err != nil {
			log.Printf("[panehop] restore resolution failed: %v", err)
			return
		}
		if changed {
			log.Printf("[panehop] restored original display resolution")
		}
	} else {
		var appliedW, appliedH int
		appliedW, appliedH, changed, err = screen.MatchResolution(w, h)
		if err != nil {
			log.Printf("[panehop] match resolution (%dx%d) failed: %v", w, h, err)
			return
		}
		log.Printf("[panehop] resolution match requested %dx%d -> applied %dx%d (changed=%v)", w, h, appliedW, appliedH, changed)
	}

	if !changed {
		a.requestKeyframe()
		return
	}

	// Give OS display pipeline a moment to settle, then restart capture so new bounds take effect.
	select {
	case <-parentCtx.Done():
		return
	case <-time.After(350 * time.Millisecond):
	}
	a.restartCapture(parentCtx)
}

func (a *Agent) applyQuality(parentCtx context.Context, bitrateKbps, fps, maxW, maxH int) {
	a.mu.Lock()
	cfg := a.opts.CaptureCfg
	if bitrateKbps >= 500 && bitrateKbps <= 12000 {
		cfg.BitrateKbps = bitrateKbps
	}
	if fps >= 10 && fps <= 60 {
		cfg.FPS = fps
	}
	if maxW >= 640 && maxW <= 3840 {
		cfg.MaxWidth = maxW
	}
	if maxH >= 360 && maxH <= 2160 {
		cfg.MaxHeight = maxH
	}
	a.opts.CaptureCfg = cfg
	a.mu.Unlock()

	log.Printf("[panehop] quality updated: %dx%d @ %dfps, %d kbps", cfg.MaxWidth, cfg.MaxHeight, cfg.FPS, cfg.BitrateKbps)
	a.restartCapture(parentCtx)
}

func (a *Agent) restartCapture(parentCtx context.Context) {
	a.mu.Lock()
	if len(a.sessions) == 0 {
		a.mu.Unlock()
		return
	}
	oldSrc := a.videoSrc
	oldCancel := a.captureCancel
	a.videoSrc = nil
	a.captureCancel = nil
	a.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}
	if oldSrc != nil {
		_ = oldSrc.Close()
	}
	a.ensureCaptureStarted(parentCtx)
}

func (a *Agent) removeSession(peerID string) {
	a.mu.Lock()
	vs, ok := a.sessions[peerID]
	if ok {
		delete(a.sessions, peerID)
	}
	empty := len(a.sessions) == 0
	var src capture.VideoSource
	var cancel context.CancelFunc
	if empty && a.videoSrc != nil {
		src = a.videoSrc
		cancel = a.captureCancel
		a.videoSrc = nil
		a.captureCancel = nil
	}
	a.mu.Unlock()

	if ok && vs != nil {
		vs.Close()
	}
	if cancel != nil {
		cancel()
	}
	if src != nil {
		_ = src.Close()
	}
	if empty && ok {
		input.ReleaseAll(a.opts.InputInjector)
		_, _ = screen.RestoreResolution()
		screen.SetPrivacyScreen(false)
		screen.SetKeepAwake(false)
		screen.RunDisconnectAction(a.opts.DisconnectAction)
	}
	a.emitStatus()
}

func (a *Agent) stopAllSessions() {
	input.ReleaseAll(a.opts.InputInjector)
	_, _ = screen.RestoreResolution()
	screen.SetPrivacyScreen(false)
	screen.SetKeepAwake(false)
	a.mu.Lock()
	list := make([]*viewerSession, 0, len(a.sessions))
	for _, s := range a.sessions {
		list = append(list, s)
	}
	a.sessions = make(map[string]*viewerSession)
	src := a.videoSrc
	cancel := a.captureCancel
	a.videoSrc = nil
	a.captureCancel = nil
	a.mu.Unlock()

	for _, s := range list {
		s.Close()
	}
	if cancel != nil {
		cancel()
	}
	if src != nil {
		_ = src.Close()
	}
	a.emitStatus()
}

func (a *Agent) setStatus(connected bool, lastErr string) {
	a.mu.Lock()
	a.connected = connected
	a.lastErr = lastErr
	a.mu.Unlock()
	a.emitStatus()
}

func (a *Agent) emitStatus() {
	if a.opts.OnStatus == nil {
		return
	}
	a.mu.Lock()
	snap := StatusSnapshot{
		Connected:     a.connected,
		SignalingURL:  a.opts.SignalingURL,
		DeviceID:      protocol.FormatRoomID(a.opts.DeviceID),
		ActiveViewers: len(a.sessions),
		LastError:     a.lastErr,
	}
	a.mu.Unlock()
	a.opts.OnStatus(snap)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
