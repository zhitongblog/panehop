package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/panehop/panehop/internal/agent"
	"github.com/panehop/panehop/internal/capture"
	"github.com/panehop/panehop/internal/config"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/input"
	"github.com/panehop/panehop/internal/protocol"
	"github.com/panehop/panehop/internal/signaling"
)

func main() {
	var (
		signalURL = flag.String("signal", "", "Signaling WebSocket URL (e.g. wss://your-worker.workers.dev/ws)")
		localMode = flag.Bool("local", false, "Start an embedded local signaling server on --port")
		localPort = flag.Int("port", 8080, "Port for embedded local signaling server")
		webDir    = flag.String("web", "frontend/dist", "Static directory to serve Web UI in --local mode")
		deviceID  = flag.String("id", "", "Override 9-digit device ID")
		pin       = flag.String("pin", "", "Override 6-digit access PIN (default: random)")
		readOnly  = flag.Bool("readonly", false, "View-only mode (disable remote mouse/keyboard)")
		mockVideo = flag.Bool("mock", false, "Use synthetic H.264 test frames instead of OS capture")
		fps       = flag.Int("fps", 30, "Target capture FPS")
		bitrate   = flag.Int("bitrate", 2500, "Target video bitrate in kbps")
		turnURL   = flag.String("turn-url", "", "Optional custom TURN server URL")
		turnUser  = flag.String("turn-user", "", "Optional custom TURN username")
		turnPass  = flag.String("turn-pass", "", "Optional custom TURN password")
		cfKeyID   = flag.String("cf-turn-key", os.Getenv("CF_TURN_KEY_ID"), "Optional Cloudflare Realtime TURN Key ID")
		cfToken   = flag.String("cf-turn-token", os.Getenv("CF_TURN_API_TOKEN"), "Optional Cloudflare Realtime TURN API Token")
		accessKey = flag.String("access-key", os.Getenv("ACCESS_KEY"), "Optional signaling server access key")
	)
	flag.Parse()

	store, err := config.OpenStore("")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	cfg := store.Get()

	id := cfg.DeviceID
	if *deviceID != "" {
		id = protocol.NormalizeRoomID(*deviceID)
	}
	accessPIN := *pin
	if accessPIN == "" {
		accessPIN = protocol.GeneratePIN()
	}

	resolvedKey := firstNonEmpty(*accessKey, cfg.AccessKey)
	iceOpts := ice.Options{
		CustomTURNURL:  firstNonEmpty(*turnURL, cfg.CustomTURNURL),
		CustomTURNUser: firstNonEmpty(*turnUser, cfg.CustomTURNUser),
		CustomTURNPass: firstNonEmpty(*turnPass, cfg.CustomTURNPass),
		CFTurnKeyID:    firstNonEmpty(*cfKeyID, cfg.CFTurnKeyID),
		CFTurnAPIToken: firstNonEmpty(*cfToken, cfg.CFTurnAPIToken),
		AccessKey:      resolvedKey,
	}

	wsURL := firstNonEmpty(*signalURL, cfg.SignalingURL)
	if *localMode || wsURL == "" {
		srv := signaling.NewServer(iceOpts)
		var staticHandler http.Handler
		if info, statErr := os.Stat(*webDir); statErr == nil && info.IsDir() {
			staticHandler = http.FileServer(http.Dir(*webDir))
		}
		addr := fmt.Sprintf(":%d", *localPort)
		go func() {
			log.Printf("[panehop] local signaling & web server listening on http://localhost:%d", *localPort)
			if listenErr := http.ListenAndServe(addr, srv.Handler(staticHandler)); listenErr != nil {
				log.Printf("[panehop] local server stopped: %v", listenErr)
			}
		}()
		wsURL = fmt.Sprintf("ws://127.0.0.1:%d/ws", *localPort)
	}
	dialURL := wsURL
	if resolvedKey != "" {
		if u, parseErr := url.Parse(wsURL); parseErr == nil {
			q := u.Query()
			q.Set("key", resolvedKey)
			u.RawQuery = q.Encode()
			dialURL = u.String()
		}
	}

	fmt.Println("==========================================")
	fmt.Println("  PaneHop Host Agent (Open-Source P2P)")
	fmt.Printf("  Device ID : %s\n", protocol.FormatRoomID(id))
	fmt.Printf("  Access PIN: %s\n", accessPIN)
	fmt.Printf("  Signaling : %s\n", wsURL)
	if *localMode || *signalURL == "" {
		fmt.Printf("  Browser UI: http://localhost:%d\n", *localPort)
	}
	fmt.Println("==========================================")

	var videoFactory func() capture.VideoSource
	if *mockVideo {
		videoFactory = func() capture.VideoSource { return capture.NewMockVideoSource() }
	} else {
		videoFactory = capture.NewPlatformSource
	}

	var inj input.Injector
	if *readOnly {
		inj = input.NewNoopInjector(false)
	} else {
		inj = input.NewPlatformInjector()
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ag := agent.New(agent.Options{
		DeviceID:           id,
		PIN:                accessPIN,
		SignalingURL:       dialURL,
		ICEOptions:         iceOpts,
		CaptureCfg:         capture.Config{FPS: *fps, BitrateKbps: *bitrate, MaxWidth: 1920, MaxHeight: 1080},
		ReadOnly:           *readOnly,
		VideoSourceFactory: videoFactory,
		InputInjector:      inj,
	})

	_ = ag.Run(ctx)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
