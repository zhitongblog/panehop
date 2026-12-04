package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"

	"github.com/panehop/panehop/internal/agent"
	"github.com/panehop/panehop/internal/autostart"
	"github.com/panehop/panehop/internal/capture"
	"github.com/panehop/panehop/internal/config"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/input"
	"github.com/panehop/panehop/internal/protocol"
	"github.com/panehop/panehop/internal/signaling"
	"github.com/panehop/panehop/internal/tray"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// AppVersion is the current PaneHop desktop application version shown in the UI.
var AppVersion = "0.4.4"

// HostState is returned to the Wails desktop frontend.
type HostState struct {
	Version         string                 `json:"version"`
	DeviceID        string                 `json:"device_id"`
	PIN             string                 `json:"pin"`
	Connected       bool                   `json:"connected"`
	SignalingURL    string                 `json:"signaling_url"`
	LocalBrowserURL string                 `json:"local_browser_url"`
	ActiveViewers   int                    `json:"active_viewers"`
	LastError       string                 `json:"last_error"`
	Permissions     input.PermissionStatus `json:"permissions"`
	Config          config.AppConfig       `json:"config"`
}

// App binds Go backend capabilities into the Wails v2 desktop window.
type App struct {
	ctx        context.Context
	webFS      fs.FS
	store      *config.Store
	mu         sync.Mutex
	pin        string
	status     agent.StatusSnapshot
	localURL   string
	agentStop  context.CancelFunc
	localSrv   *http.Server
}

func NewApp(webFS fs.FS) *App {
	store, err := config.OpenStore("")
	if err != nil {
		log.Printf("[panehop] config load warning: %v", err)
	}
	pin := protocol.GeneratePIN()
	if store != nil {
		if fixed := store.Get().FixedPIN; fixed != "" {
			pin = fixed
		}
	}
	return &App{
		webFS: webFS,
		store: store,
		pin:   pin,
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	tray.Start(tray.Callbacks{
		OnShow: func() {
			a.ShowWindow()
		},
		OnQuit: func() {
			a.QuitApp()
		},
	})
	a.restartAgent()
}

func (a *App) ShowWindow() {
	if a.ctx == nil {
		return
	}
	runtime.WindowUnminimise(a.ctx)
	runtime.WindowShow(a.ctx)
}

func (a *App) QuitApp() {
	tray.Stop()
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

func (a *App) shutdown(_ context.Context) {
	tray.Stop()
	a.mu.Lock()
	if a.agentStop != nil {
		a.agentStop()
	}
	if a.localSrv != nil {
		_ = a.localSrv.Close()
	}
	a.mu.Unlock()
}

func (a *App) restartAgent() {
	a.mu.Lock()
	if a.agentStop != nil {
		a.agentStop()
		a.agentStop = nil
	}
	if a.localSrv != nil {
		_ = a.localSrv.Close()
		a.localSrv = nil
	}

	cfg := config.DefaultConfig()
	if a.store != nil {
		cfg = a.store.Get()
	}
	pin := a.pin
	a.localURL = ""

	iceOpts := ice.Options{
		CustomTURNURL:  cfg.CustomTURNURL,
		CustomTURNUser: cfg.CustomTURNUser,
		CustomTURNPass: cfg.CustomTURNPass,
		CFTurnKeyID:    cfg.CFTurnKeyID,
		CFTurnAPIToken: cfg.CFTurnAPIToken,
		AccessKey:      cfg.AccessKey,
	}

	wsURL := cfg.SignalingURL
	if cfg.UseLocalMode || wsURL == "" {
		port := cfg.LocalPort
		if port <= 0 {
			port = 8080
		}
		srv := signaling.NewServer(iceOpts)
		var staticHandler http.Handler
		if a.webFS != nil {
			if sub, err := fs.Sub(a.webFS, "frontend/dist"); err == nil {
				staticHandler = http.FileServer(http.FS(sub))
			}
		}

		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err != nil {
			// Fallback to random available port if default port is occupied.
			ln, err = net.Listen("tcp", ":0")
		}
		if err == nil {
			actualPort := ln.Addr().(*net.TCPAddr).Port
			httpSrv := &http.Server{Handler: srv.Handler(staticHandler)}
			a.localSrv = httpSrv
			go func() {
				_ = httpSrv.Serve(ln)
			}()
			wsURL = fmt.Sprintf("ws://127.0.0.1:%d/ws", actualPort)
			a.localURL = fmt.Sprintf("http://%s:%d", detectLANIP(), actualPort)
		}
	} else {
		a.localURL = ice.WebSocketToHTTP(wsURL)
	}

	dialURL := wsURL
	if cfg.AccessKey != "" {
		if u, err := url.Parse(wsURL); err == nil {
			q := u.Query()
			q.Set("key", cfg.AccessKey)
			u.RawQuery = q.Encode()
			dialURL = u.String()
		}
	}

	runCtx, cancel := context.WithCancel(a.ctx)
	a.agentStop = cancel
	a.status = agent.StatusSnapshot{
		Connected:    false,
		SignalingURL: wsURL,
		DeviceID:     protocol.FormatRoomID(cfg.DeviceID),
	}
	a.mu.Unlock()

	var inj input.Injector
	if cfg.ReadOnly {
		inj = input.NewNoopInjector(false)
	} else {
		inj = input.NewPlatformInjector()
	}

	ag := agent.New(agent.Options{
		DeviceID:     cfg.DeviceID,
		PIN:          pin,
		SignalingURL: dialURL,
		ICEOptions:   iceOpts,
		CaptureCfg: capture.Config{
			FPS:         cfg.TargetFPS,
			BitrateKbps: cfg.BitrateKbps,
			MaxWidth:    1920,
			MaxHeight:   1080,
		},
		ReadOnly:      cfg.ReadOnly,
		InputInjector: inj,
		OnStatus: func(snap agent.StatusSnapshot) {
			snap.SignalingURL = wsURL // never display ?key= secret on the main card
			a.mu.Lock()
			a.status = snap
			a.mu.Unlock()
		},
	})

	go func() {
		_ = ag.Run(runCtx)
	}()
}

// GetHostState returns live host device ID, PIN, connection status, permissions, and config.
func (a *App) GetHostState() HostState {
	a.mu.Lock()
	defer a.mu.Unlock()

	cfg := config.DefaultConfig()
	if a.store != nil {
		cfg = a.store.Get()
	}

	return HostState{
		Version:         AppVersion,
		DeviceID:        protocol.FormatRoomID(cfg.DeviceID),
		PIN:             a.pin,
		Connected:       a.status.Connected,
		SignalingURL:    a.status.SignalingURL,
		LocalBrowserURL: a.localURL,
		ActiveViewers:   a.status.ActiveViewers,
		LastError:       a.status.LastError,
		Permissions:     input.CheckPermissions(),
		Config:          cfg,
	}
}

// RefreshPIN rotates the 6-digit access PIN and re-registers with signaling.
func (a *App) RefreshPIN() HostState {
	a.mu.Lock()
	a.pin = protocol.GeneratePIN()
	a.mu.Unlock()
	a.restartAgent()
	return a.GetHostState()
}

// SaveConfig persists new settings and restarts the background host agent.
func (a *App) SaveConfig(cfg config.AppConfig) HostState {
	if a.store != nil {
		// Preserve saved recent peers when saving settings from modal.
		if cfg.RecentPeers == nil {
			cfg.RecentPeers = a.store.Get().RecentPeers
		}
		_ = a.store.Save(cfg)
	}
	_ = autostart.SetEnabled(cfg.AutoStart)
	a.mu.Lock()
	if cfg.FixedPIN != "" {
		a.pin = cfg.FixedPIN
	}
	a.mu.Unlock()
	a.restartAgent()
	return a.GetHostState()
}

// SaveRecentPeers updates saved connection history without restarting the background agent.
func (a *App) SaveRecentPeers(peers []config.RecentPeer) HostState {
	if a.store != nil {
		cfg := a.store.Get()
		cfg.RecentPeers = peers
		_ = a.store.Save(cfg)
	}
	return a.GetHostState()
}

// OpenPrivacySettings opens macOS Privacy Settings for Screen Recording or Accessibility.
func (a *App) OpenPrivacySettings(kind string) error {
	return input.OpenPrivacySettings(kind)
}

// CheckPermissions queries current OS capture and input permissions.
func (a *App) CheckPermissions() input.PermissionStatus {
	return input.CheckPermissions()
}

func detectLANIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "localhost"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
				return ipNet.IP.String()
			}
		}
	}
	return "localhost"
}
