package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	goruntime "runtime"
	"strings"
	"sync"

	"github.com/panehop/panehop/internal/agent"
	"github.com/panehop/panehop/internal/autostart"
	"github.com/panehop/panehop/internal/capture"
	"github.com/panehop/panehop/internal/clipboard"
	"github.com/panehop/panehop/internal/config"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/input"
	"github.com/panehop/panehop/internal/protocol"
	"github.com/panehop/panehop/internal/signaling"
	"github.com/panehop/panehop/internal/tray"
	"github.com/panehop/panehop/internal/winservice"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// AppVersion is the current PaneHop desktop application version shown in the UI.
var AppVersion = "0.6.6"

// HostState is returned to the Wails desktop frontend.
type HostState struct {
	Version                string                 `json:"version"`
	DeviceID               string                 `json:"device_id"`
	PIN                    string                 `json:"pin"`
	Connected              bool                   `json:"connected"`
	SignalingURL           string                 `json:"signaling_url"`
	LocalBrowserURL        string                 `json:"local_browser_url"`
	ActiveViewers          int                    `json:"active_viewers"`
	LastError              string                 `json:"last_error"`
	Permissions            input.PermissionStatus `json:"permissions"`
	SystemServiceInstalled bool                   `json:"system_service_installed"`
	SystemServiceRunning   bool                   `json:"system_service_running"`
	Config                 config.AppConfig       `json:"config"`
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
	// When the LocalSystem PaneHopAgent service is running on Windows, let it own the host
	// signaling registration exclusively so it never collides with this unprivileged GUI process.
	if winservice.IsRunning() && !cfg.UseLocalMode && wsURL != "" {
		a.localURL = ice.WebSocketToHTTP(wsURL)
		a.status = agent.StatusSnapshot{
			Connected:    true,
			SignalingURL: wsURL,
			DeviceID:     protocol.FormatRoomID(cfg.DeviceID),
			LastError:    "",
		}
		a.mu.Unlock()
		return
	}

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

	hostOS := goruntime.GOOS
	if hostOS == "darwin" {
		hostOS = "macos"
	}

	ag := agent.New(agent.Options{
		DeviceID:     cfg.DeviceID,
		PIN:          pin,
		SignalingURL: dialURL,
		HostMeta: protocol.HostMeta{
			Name:    cfg.DeviceName,
			OS:      hostOS,
			Group:   cfg.DeviceGroup,
			Version: AppVersion,
			LocalIP: detectLANIP(),
		},
		ICEOptions: iceOpts,
		CaptureCfg: capture.Config{
			FPS:         cfg.TargetFPS,
			BitrateKbps: cfg.BitrateKbps,
			MaxWidth:    1920,
			MaxHeight:   1080,
		},
		ReadOnly:         cfg.ReadOnly,
		KeepAwake:        cfg.KeepAwake,
		PrivacyScreen:    cfg.PrivacyScreen,
		DisconnectAction: cfg.DisconnectAction,
		InputInjector:    inj,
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

	svcInstalled := winservice.IsInstalled()
	svcRunning := winservice.IsRunning()
	connected := a.status.Connected
	if svcRunning {
		connected = true
	}

	return HostState{
		Version:                AppVersion,
		DeviceID:               protocol.FormatRoomID(cfg.DeviceID),
		PIN:                    a.pin,
		Connected:              connected,
		SignalingURL:           a.status.SignalingURL,
		LocalBrowserURL:        a.localURL,
		ActiveViewers:          a.status.ActiveViewers,
		LastError:              a.status.LastError,
		Permissions:            input.CheckPermissions(),
		SystemServiceInstalled: svcInstalled,
		SystemServiceRunning:   svcRunning,
		Config:                 cfg,
	}
}

// InstallSystemService triggers a one-time Windows UAC elevation to install and start
// PaneHop.exe as a LocalSystem service (enabling UAC Secure Desktop & lock screen control).
func (a *App) InstallSystemService() (HostState, error) {
	a.mu.Lock()
	if a.agentStop != nil {
		a.agentStop()
		a.agentStop = nil
	}
	cfgPath := ""
	if a.store != nil {
		cfgPath = a.store.Path()
	}
	a.mu.Unlock()

	var args []string
	if cfgPath != "" {
		args = append(args, "--config", cfgPath)
	}
	if err := winservice.InstallElevated(args); err != nil {
		a.restartAgent()
		return a.GetHostState(), err
	}
	a.restartAgent()
	return a.GetHostState(), nil
}

// UninstallSystemService removes the LocalSystem Windows service and falls back to the GUI agent.
func (a *App) UninstallSystemService() (HostState, error) {
	if err := winservice.UninstallElevated(); err != nil {
		return a.GetHostState(), err
	}
	a.restartAgent()
	return a.GetHostState(), nil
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

type fleetJoinPayload struct {
	SignalingURL string `json:"s"`
	AccessKey    string `json:"k,omitempty"`
	DeviceGroup  string `json:"g,omitempty"`
	FixedPIN     string `json:"p,omitempty"`
}

// ExportJoinLink generates a compact panehop://join?c=... onboarding link to enroll new devices into this private mesh.
func (a *App) ExportJoinLink() string {
	if a.store == nil {
		return ""
	}
	cfg := a.store.Get()
	if strings.TrimSpace(cfg.SignalingURL) == "" {
		return ""
	}
	b, err := json.Marshal(fleetJoinPayload{
		SignalingURL: cfg.SignalingURL,
		AccessKey:    cfg.AccessKey,
		DeviceGroup:  cfg.DeviceGroup,
		FixedPIN:     cfg.FixedPIN,
	})
	if err != nil {
		return ""
	}
	return "panehop://join?c=" + base64.RawURLEncoding.EncodeToString(b)
}

// ApplyJoinLink imports a panehop://join?c=... link to join an existing private fleet in one click.
func (a *App) ApplyJoinLink(raw string) (HostState, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return a.GetHostState(), fmt.Errorf("入网码不能为空")
	}

	var encoded string
	if strings.HasPrefix(trimmed, "panehop://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return a.GetHostState(), fmt.Errorf("入网码格式无效: %w", err)
		}
		encoded = u.Query().Get("c")
	} else {
		encoded = trimmed
	}

	rawJSON, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		// Also accept raw JSON directly.
		rawJSON = []byte(trimmed)
	}

	var payload fleetJoinPayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil || strings.TrimSpace(payload.SignalingURL) == "" {
		return a.GetHostState(), fmt.Errorf("无法解析入网码，请确认完整复制了 panehop://join?... 链接")
	}

	cfg := config.DefaultConfig()
	if a.store != nil {
		cfg = a.store.Get()
	}
	cfg.UseLocalMode = false
	cfg.SignalingURL = strings.TrimSpace(payload.SignalingURL)
	cfg.AccessKey = strings.TrimSpace(payload.AccessKey)
	if strings.TrimSpace(payload.DeviceGroup) != "" {
		cfg.DeviceGroup = strings.TrimSpace(payload.DeviceGroup)
	}
	if strings.TrimSpace(payload.FixedPIN) != "" {
		cfg.FixedPIN = strings.TrimSpace(payload.FixedPIN)
	}
	return a.SaveConfig(cfg), nil
}

// OpenPrivacySettings opens macOS Privacy Settings for Screen Recording or Accessibility.
func (a *App) OpenPrivacySettings(kind string) error {
	return input.OpenPrivacySettings(kind)
}

// CheckPermissions queries current OS capture and input permissions.
func (a *App) CheckPermissions() input.PermissionStatus {
	return input.CheckPermissions()
}

// ReadClipboard reads plain text from the local OS clipboard for seamless cross-device sync.
func (a *App) ReadClipboard() (string, error) {
	return clipboard.ReadText()
}

// WriteClipboard writes plain text received from a remote host into the local OS clipboard.
func (a *App) WriteClipboard(text string) error {
	return clipboard.WriteText(text)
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
