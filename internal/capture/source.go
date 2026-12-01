package capture

import (
	"context"
	"time"
)

// Config controls capture frame rate, resolution cap, and target bitrate.
type Config struct {
	FPS         int
	BitrateKbps int
	MaxWidth    int
	MaxHeight   int
}

// DefaultConfig returns balanced remote desktop defaults (1080p @ 30fps, 2.5 Mbps).
func DefaultConfig() Config {
	return Config{
		FPS:         30,
		BitrateKbps: 2500,
		MaxWidth:    1920,
		MaxHeight:   1080,
	}
}

// Frame represents one encoded H.264 Access Unit in Annex-B format (0x00000001 start codes).
type Frame struct {
	Data       []byte
	Duration   time.Duration
	IsKeyframe bool
}

// VideoSource abstracts platform screen capture + hardware H.264 encoding.
type VideoSource interface {
	Start(ctx context.Context, cfg Config) (<-chan Frame, error)
	RequestKeyframe()
	Close() error
}

// NewPlatformSource returns the native zero-dependency VideoSource for the current OS.
func NewPlatformSource() VideoSource {
	return newPlatformSource()
}
