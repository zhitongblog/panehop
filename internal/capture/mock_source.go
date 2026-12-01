package capture

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// Minimal valid H.264 Baseline 16x16 SPS + PPS + IDR Annex-B frame for headless testing.
var syntheticH264Keyframe = []byte{
	// SPS (NAL type 7)
	0x00, 0x00, 0x00, 0x01, 0x67, 0x42, 0xc0, 0x0a, 0xd9, 0x00, 0x44, 0x45, 0x53, 0x50,
	// PPS (NAL type 8)
	0x00, 0x00, 0x00, 0x01, 0x68, 0xce, 0x3c, 0x80,
	// IDR Slice (NAL type 5)
	0x00, 0x00, 0x00, 0x01, 0x65, 0x88, 0x84, 0x00, 0x33, 0xff,
}

// MockVideoSource emits synthetic H.264 Annex-B frames for CI and unit/integration tests.
type MockVideoSource struct {
	keyframeReq atomic.Bool
	cancel      context.CancelFunc
	mu          sync.Mutex
}

func NewMockVideoSource() *MockVideoSource {
	return &MockVideoSource{}
}

func (m *MockVideoSource) Start(ctx context.Context, cfg Config) (<-chan Frame, error) {
	if cfg.FPS <= 0 {
		cfg.FPS = 30
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancel = cancel
	m.mu.Unlock()

	ch := make(chan Frame, 16)
	interval := time.Second / time.Duration(cfg.FPS)

	go func() {
		defer close(ch)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		frameIdx := 0
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				isKey := frameIdx%cfg.FPS == 0 || m.keyframeReq.Swap(false)
				payload := make([]byte, len(syntheticH264Keyframe))
				copy(payload, syntheticH264Keyframe)
				frameIdx++

				select {
				case ch <- Frame{Data: payload, Duration: interval, IsKeyframe: isKey}:
				default:
				}
			}
		}
	}()

	return ch, nil
}

func (m *MockVideoSource) RequestKeyframe() {
	m.keyframeReq.Store(true)
}

func (m *MockVideoSource) Close() error {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
	}
	m.mu.Unlock()
	return nil
}
