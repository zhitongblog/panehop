package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/panehop/panehop/internal/protocol"
)

// AppConfig stores persistent user preferences and the stable device ID.
type AppConfig struct {
	DeviceID     string `json:"device_id"`
	SignalingURL string `json:"signaling_url"` // e.g. wss://your-worker.workers.dev/ws
	AccessKey    string `json:"access_key"`    // Optional signaling server access key to prevent quota abuse
	LocalPort    int    `json:"local_port"`    // Embedded local signaling/web port for LAN/self-test
	UseLocalMode bool   `json:"use_local_mode"`

	// Optional custom TURN server (BYO-Relay / coturn)
	CustomTURNURL  string `json:"custom_turn_url"`
	CustomTURNUser string `json:"custom_turn_user"`
	CustomTURNPass string `json:"custom_turn_pass"`

	// Optional BYO Cloudflare Realtime TURN credentials (1TB/month free per account)
	CFTurnKeyID    string `json:"cf_turn_key_id"`
	CFTurnAPIToken string `json:"cf_turn_api_token"`

	// Security & capture settings
	FixedPIN    string `json:"fixed_pin"`   // Optional fixed unattended access password (persists across reboots)
	AutoStart   bool   `json:"auto_start"`  // Launch PaneHop automatically at login
	ReadOnly    bool   `json:"read_only"`
	TargetFPS   int    `json:"target_fps"`
	BitrateKbps int    `json:"bitrate_kbps"`
}

// DefaultConfig returns sensible, privacy-safe out-of-the-box settings for open-source users.
func DefaultConfig() AppConfig {
	return AppConfig{
		DeviceID:     protocol.GenerateDeviceID(),
		SignalingURL: "",
		AccessKey:    "",
		LocalPort:    8080,
		UseLocalMode: true,
		ReadOnly:     false,
		TargetFPS:    30,
		BitrateKbps:  4500,
	}
}

// Store manages atomic load/save of AppConfig.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  AppConfig
}

// DefaultConfigPath returns the OS-appropriate config file path.
func DefaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "PaneHop", "config.json"), nil
}

// OpenStore loads existing configuration or initializes a new one.
func OpenStore(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = DefaultConfigPath()
		if err != nil {
			return nil, err
		}
	}

	s := &Store{
		path: path,
		cfg:  DefaultConfig(),
	}

	data, err := os.ReadFile(path)
	if err == nil {
		var loaded AppConfig
		if jsonErr := json.Unmarshal(data, &loaded); jsonErr == nil {
			if protocol.NormalizeRoomID(loaded.DeviceID) == "" {
				loaded.DeviceID = protocol.GenerateDeviceID()
			}
			if loaded.LocalPort <= 0 {
				loaded.LocalPort = 8080
			}
			if loaded.TargetFPS <= 0 {
				loaded.TargetFPS = 30
			}
			if loaded.BitrateKbps <= 0 {
				loaded.BitrateKbps = 2500
			}
			s.cfg = loaded
			return s, nil
		}
	}

	// Persist newly generated defaults so DeviceID stays stable across restarts.
	_ = s.Save(s.cfg)
	return s, nil
}

// Get returns a copy of the current configuration.
func (s *Store) Get() AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Save updates and persists configuration to disk.
func (s *Store) Save(cfg AppConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if protocol.NormalizeRoomID(cfg.DeviceID) == "" {
		cfg.DeviceID = s.cfg.DeviceID
		if cfg.DeviceID == "" {
			cfg.DeviceID = protocol.GenerateDeviceID()
		}
	}
	if cfg.LocalPort <= 0 {
		cfg.LocalPort = 8080
	}
	if cfg.TargetFPS <= 0 {
		cfg.TargetFPS = 30
	}
	if cfg.BitrateKbps <= 0 {
		cfg.BitrateKbps = 2500
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return err
	}
	s.cfg = cfg
	return nil
}
