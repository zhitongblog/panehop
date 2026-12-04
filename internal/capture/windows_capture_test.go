//go:build windows

package capture

import (
	"context"
	"testing"
	"time"
)

func TestWindowsCaptureSmoke(t *testing.T) {
	src := NewPlatformSource()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	ch, err := src.Start(ctx, Config{
		FPS:         15,
		BitrateKbps: 1500,
		MaxWidth:    1280,
		MaxHeight:   720,
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	var frames int
	var keyframes int
	deadline := time.After(2500 * time.Millisecond)
loop:
	for {
		select {
		case f, ok := <-ch:
			if !ok {
				break loop
			}
			frames++
			if f.IsKeyframe {
				keyframes++
			}
			if frames >= 3 {
				break loop
			}
		case <-deadline:
			break loop
		}
	}

	cancel()
	if err := src.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	t.Logf("Windows capture smoke: frames=%d keyframes=%d", frames, keyframes)
	if frames == 0 {
		t.Errorf("expected at least 1 encoded H.264 frame from Windows Media Foundation")
	}
}
