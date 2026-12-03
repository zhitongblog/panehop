package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/panehop/panehop/internal/protocol"
)

// RecentPeer represents a saved remote device for one-click reconnection.
type RecentPeer struct {
	RoomID          string `json:"room_id"`
	Name            string `json:"name"`
	OS              string `json:"os,omitempty"`    // "windows" | "macos" | "linux"
	Group           string `json:"group,omitempty"` // e.g. "办公室", "家里", "服务器"
	Pinned          bool   `json:"pinned,omitempty"`
	Pin             string `json:"pin,omitempty"`
	SignalingURL    string `json:"signaling_url,omitempty"`
	AccessKey       string `json:"access_key,omitempty"`
	LastConnectedAt int64  `json:"last_connected_at"`
}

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
	FixedPIN    string       `json:"fixed_pin"`   // Optional fixed unattended access password (persists across reboots)
	AutoStart   bool         `json:"auto_start"`  // Launch PaneHop automatically at login
	ReadOnly    bool         `json:"read_only"`
	TargetFPS   int          `json:"target_fps"`
	BitrateKbps int          `json:"bitrate_kbps"`
	RecentPeers []RecentPeer `json:"recent_peers,omitempty"`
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

func sanitizeConfig(cfg AppConfig) AppConfig {
	cfg.DeviceID = protocol.NormalizeRoomID(cfg.DeviceID)
	cfg.SignalingURL = strings.TrimSpace(cfg.SignalingURL)
	cfg.AccessKey = strings.TrimSpace(cfg.AccessKey)
	cfg.CustomTURNURL = strings.TrimSpace(cfg.CustomTURNURL)
	cfg.CustomTURNUser = strings.TrimSpace(cfg.CustomTURNUser)
	cfg.CustomTURNPass = strings.TrimSpace(cfg.CustomTURNPass)
	cfg.CFTurnKeyID = strings.TrimSpace(cfg.CFTurnKeyID)
	cfg.CFTurnAPIToken = strings.TrimSpace(cfg.CFTurnAPIToken)
	cfg.FixedPIN = strings.TrimSpace(cfg.FixedPIN)
	if cfg.LocalPort <= 0 {
		cfg.LocalPort = 8080
	}
	if cfg.TargetFPS <= 0 {
		cfg.TargetFPS = 30
	}
	if cfg.BitrateKbps <= 0 {
		cfg.BitrateKbps = 4500
	}
	return cfg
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
			loaded = sanitizeConfig(loaded)
			if loaded.DeviceID == "" {
				loaded.DeviceID = protocol.GenerateDeviceID()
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

	cfg = sanitizeConfig(cfg)
	if cfg.DeviceID == "" {
		cfg.DeviceID = s.cfg.DeviceID
		if cfg.DeviceID == "" {
			cfg.DeviceID = protocol.GenerateDeviceID()
		}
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
