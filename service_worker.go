package main

import (
	"context"
	"log"
	"net/url"
	"os"
	"os/signal"
	goruntime "runtime"
	"strings"
	"syscall"
	"time"

	"github.com/panehop/panehop/internal/agent"
	"github.com/panehop/panehop/internal/capture"
	"github.com/panehop/panehop/internal/config"
	"github.com/panehop/panehop/internal/ice"
	"github.com/panehop/panehop/internal/input"
	"github.com/panehop/panehop/internal/protocol"
	"github.com/panehop/panehop/internal/winservice"
)

// handleServiceCLI processes --install-service, --uninstall-service, --session-worker,
// and Windows SCM startup before the Wails GUI starts. Returns true if the process should exit.
func handleServiceCLI() bool {
	var installSvc, uninstallSvc, sessionWorker bool
	var configPath string

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--install-service" || a == "-install-service":
			installSvc = true
		case a == "--uninstall-service" || a == "-uninstall-service":
			uninstallSvc = true
		case a == "--session-worker" || a == "-session-worker":
			sessionWorker = true
		case a == "--config" || a == "-config":
			if i+1 < len(args) {
				i++
				configPath = args[i]
			}
		case strings.HasPrefix(a, "--config="):
			configPath = strings.TrimPrefix(a, "--config=")
		}
	}

	if installSvc {
		var svcArgs []string
		if configPath == "" {
			if p, err := config.DefaultConfigPath(); err == nil && p != "" {
				configPath = p
			}
		}
		if configPath != "" {
			svcArgs = append(svcArgs, "--config", configPath)
		}
		if err := winservice.Install(svcArgs); err != nil {
			log.Printf("[panehop] install windows service failed: %v", err)
			os.Exit(1)
		}
		return true
	}

	if uninstallSvc {
		if err := winservice.Uninstall(); err != nil {
			log.Printf("[panehop] uninstall windows service failed: %v", err)
			os.Exit(1)
		}
		return true
	}

	if winservice.IsWindowsService() && !sessionWorker {
		if err := winservice.RunSessionSupervisor(args); err != nil {
			log.Printf("[panehop] windows service supervisor exited: %v", err)
			os.Exit(1)
		}
		return true
	}

	if sessionWorker {
		runHeadlessSystemWorker(configPath)
		return true
	}

	return false
}

// runHeadlessSystemWorker runs the host agent inside the active interactive Windows session
// with LocalSystem privileges (so UAC Secure Desktop & lock screen work seamlessly),
// and reloads automatically whenever the GUI saves config.json.
func runHeadlessSystemWorker(configPath string) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	hostOS := goruntime.GOOS
	if hostOS == "darwin" {
		hostOS = "macos"
	}

	var lastMod time.Time
	var agentCancel context.CancelFunc

	startFromDisk := func() {
		if agentCancel != nil {
			agentCancel()
			agentCancel = nil
		}
		store, err := config.OpenStore(configPath)
		if err != nil {
			log.Printf("[panehop-worker] open config %q failed: %v", configPath, err)
			return
		}
		cfg := store.Get()
		if cfg.SignalingURL == "" || cfg.UseLocalMode {
			log.Printf("[panehop-worker] waiting for signaling_url in %s", store.Path())
			return
		}

		pin := cfg.FixedPIN
		if pin == "" {
			pin = protocol.GeneratePIN()
		}

		dialURL := cfg.SignalingURL
		if cfg.AccessKey != "" {
			if u, err := url.Parse(cfg.SignalingURL); err == nil {
				q := u.Query()
				q.Set("key", cfg.AccessKey)
				u.RawQuery = q.Encode()
				dialURL = u.String()
			}
		}

		var inj input.Injector
		if cfg.ReadOnly {
			inj = input.NewNoopInjector(false)
		} else {
			inj = input.NewPlatformInjector()
		}

		iceOpts := ice.Options{
			CustomTURNURL:  cfg.CustomTURNURL,
			CustomTURNUser: cfg.CustomTURNUser,
			CustomTURNPass: cfg.CustomTURNPass,
			CFTurnKeyID:    cfg.CFTurnKeyID,
			CFTurnAPIToken: cfg.CFTurnAPIToken,
			AccessKey:      cfg.AccessKey,
		}

		runCtx, cancel := context.WithCancel(ctx)
		agentCancel = cancel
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
		})
		go func() {
			_ = ag.Run(runCtx)
		}()
	}

	resolvedPath := configPath
	if resolvedPath == "" {
		resolvedPath, _ = config.DefaultConfigPath()
	}
	if st, err := os.Stat(resolvedPath); err == nil {
		lastMod = st.ModTime()
	}
	startFromDisk()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			if agentCancel != nil {
				agentCancel()
			}
			return
		case <-ticker.C:
			if resolvedPath == "" {
				continue
			}
			if st, err := os.Stat(resolvedPath); err == nil && st.ModTime().After(lastMod) {
				lastMod = st.ModTime()
				log.Printf("[panehop-worker] config changed, reloading SYSTEM agent")
				startFromDisk()
			}
		}
	}
}
