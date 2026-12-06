package screen

import "testing"

func TestPickBestMode(t *testing.T) {
	modes := []DisplayMode{
		{Width: 640, Height: 480, Refresh: 60},
		{Width: 1920, Height: 1080, Refresh: 60},
		{Width: 1920, Height: 1200, Refresh: 60},
		{Width: 2560, Height: 1440, Refresh: 60},
		{Width: 1680, Height: 1050, Refresh: 60, HiDPI: true},
		{Width: 1680, Height: 1050, Refresh: 60, HiDPI: false},
	}

	// MacBook 16:10 (1512x982) should pick 1680x1050 HiDPI (16:10), not 1920x1080 (16:9).
	idx := PickBestMode(modes, 1512, 982)
	if idx != 4 {
		t.Fatalf("PickBestMode(1512, 982) = %d (%+v), want 4 (1680x1050 HiDPI)", idx, modes[idx])
	}

	// Exact 16:9 1080p match.
	idx = PickBestMode(modes, 1920, 1080)
	if idx != 1 {
		t.Fatalf("PickBestMode(1920, 1080) = %d, want 1", idx)
	}

	// Exact 16:9 1440p match.
	idx = PickBestMode(modes, 2560, 1440)
	if idx != 3 {
		t.Fatalf("PickBestMode(2560, 1440) = %d, want 3", idx)
	}
}
