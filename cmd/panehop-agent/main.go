package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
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
	"github.com/panehop/panehop/internal/winservice"
)

func main() {
	var (
		signalURL        = flag.String("signal", "", "Signaling WebSocket URL (e.g. wss://your-worker.workers.dev/ws)")
		localMode        = flag.Bool("local", false, "Start an embedded local signaling server on --port")
		localPort        = flag.Int("port", 8080, "Port for embedded local signaling server")
		webDir           = flag.String("web", "frontend/dist", "Static directory to serve Web UI in --local mode")
		deviceID         = flag.String("id", "", "Override 9-digit device ID")
		pin              = flag.String("pin", "", "Override access PIN (default: fixed_pin or random)")
		readOnly         = flag.Bool("readonly", false, "View-only mode (disable remote mouse/keyboard)")
		mockVideo        = flag.Bool("mock", false, "Use synthetic H.264 test frames instead of OS capture")
		fps              = flag.Int("fps", 30, "Target capture FPS")
		bitrate          = flag.Int("bitrate", 4500, "Target video bitrate in kbps")
		turnURL          = flag.String("turn-url", "", "Optional custom TURN server URL")
		turnUser         = flag.String("turn-user", "", "Optional custom TURN username")
		turnPass         = flag.String("turn-pass", "", "Optional custom TURN password")
		cfKeyID          = flag.String("cf-turn-key", os.Getenv("CF_TURN_KEY_ID"), "Optional Cloudflare Realtime TURN Key ID")
		cfToken          = flag.String("cf-turn-token", os.Getenv("CF_TURN_API_TOKEN"), "Optional Cloudflare Realtime TURN API Token")
		accessKey        = flag.String("access-key", os.Getenv("ACCESS_KEY"), "Optional signaling server access key")
		configPath       = flag.String("config", "", "Optional path to PaneHop config.json")
		sessionWorker    = flag.Bool("session-worker", false, "Internal: run as interactive-session SYSTEM worker spawned by PaneHopAgent service")
		installService   = flag.Bool("install-service", false, "Install PaneHopAgent as an automatic Windows Service (Administrator required)")
		uninstallService = flag.Bool("uninstall-service", false, "Uninstall PaneHopAgent Windows Service (Administrator required)")
	)
	flag.Parse()

	if *installService {
		var svcArgs []string
		hasConfig := false
		for _, arg := range os.Args[1:] {
			if arg == "--install-service" || arg == "-install-service" {
				continue
			}
			if arg == "--config" || arg == "-config" || len(arg) > 9 && arg[:9] == "--config=" {
				hasConfig = true
			}
			svcArgs = append(svcArgs, arg)
		}
		if !hasConfig {
			if defPath, pathErr := config.DefaultConfigPath(); pathErr == nil && defPath != "" {
				svcArgs = append(svcArgs, "--config", defPath)
			}
		}
		if err := winservice.Install(svcArgs); err != nil {
			log.Fatalf("install windows service failed: %v", err)
		}
		fmt.Println("PaneHopAgent Windows Service installed and started successfully (SYSTEM session mode with UAC Secure Desktop support).")
		return
	}
	if *uninstallService {
		if err := winservice.Uninstall(); err != nil {
			log.Fatalf("uninstall windows service failed: %v", err)
		}
		fmt.Println("PaneHopAgent Windows Service uninstalled.")
		return
	}

	if winservice.IsWindowsService() && !*sessionWorker {
		if err := winservice.RunSessionSupervisor(os.Args[1:]); err != nil {
			log.Fatalf("windows service supervisor failed: %v", err)
		}
		return
	}

	store, err := config.OpenStore(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	cfg := store.Get()

	id := cfg.DeviceID
	if *deviceID != "" {
		id = protocol.NormalizeRoomID(*deviceID)
	}
	accessPIN := firstNonEmpty(*pin, cfg.FixedPIN)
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
	actualPort := *localPort
	if *localMode || wsURL == "" {
		srv := signaling.NewServer(iceOpts)
		var staticHandler http.Handler
		if info, statErr := os.Stat(*webDir); statErr == nil && info.IsDir() {
			staticHandler = http.FileServer(http.Dir(*webDir))
		}
		ln, listenErr := net.Listen("tcp", fmt.Sprintf(":%d", *localPort))
		if listenErr != nil {
			log.Printf("[panehop] port %d is busy (%v), picking a free port automatically", *localPort, listenErr)
			ln, listenErr = net.Listen("tcp", ":0")
			if listenErr != nil {
				log.Fatalf("listen local server: %v", listenErr)
			}
		}
		actualPort = ln.Addr().(*net.TCPAddr).Port
		go func() {
			log.Printf("[panehop] local signaling & web server listening on http://localhost:%d", actualPort)
			if err := http.Serve(ln, srv.Handler(staticHandler)); err != nil {
				log.Printf("[panehop] local server stopped: %v", err)
			}
		}()
		wsURL = fmt.Sprintf("ws://127.0.0.1:%d/ws", actualPort)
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
		fmt.Printf("  Browser UI: http://localhost:%d\n", actualPort)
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

	ag := agent.New(agent.Options{
		DeviceID:           id,
		PIN:                accessPIN,
		SignalingURL:       dialURL,
		ICEOptions:         iceOpts,
		CaptureCfg:         capture.Config{FPS: *fps, BitrateKbps: *bitrate, MaxWidth: 2560, MaxHeight: 1440},
		ReadOnly:           *readOnly,
		VideoSourceFactory: videoFactory,
		InputInjector:      inj,
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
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
