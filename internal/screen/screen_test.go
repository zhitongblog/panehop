package screen

import "testing"

func TestPickBestMode(t *testing.T) {
	modes := []DisplayMode{
		{Width: 640, Height: 480, Refresh: 60},
		{Width: 1280, Height: 800, Refresh: 60},
		{Width: 1920, Height: 1080, Refresh: 60},
		{Width: 1920, Height: 1200, Refresh: 60},
		{Width: 2560, Height: 1440, Refresh: 60},
		{Width: 1680, Height: 1050, Refresh: 60, HiDPI: true},
		{Width: 1680, Height: 1050, Refresh: 60, HiDPI: false},
	}

	// MacBook 16:10 high-res (2464x1600) should pick 1920x1200 (16:10 HD), never blurry 1280x800.
	idx := PickBestMode(modes, 2464, 1600)
	if idx != 3 {
		t.Fatalf("PickBestMode(2464, 1600) = %d (%+v), want 3 (1920x1200)", idx, modes[idx])
	}

	// On a 16:9-only Windows monitor (no 1920x1200), MacBook 2464x1600 must pick 2560x1440 or 1920x1080, NOT 1280x800!
	win169 := []DisplayMode{
		{Width: 1280, Height: 800, Refresh: 60},
		{Width: 1920, Height: 1080, Refresh: 60},
		{Width: 2560, Height: 1440, Refresh: 60},
	}
	idx = PickBestMode(win169, 2464, 1600)
	if idx == 0 {
		t.Fatalf("PickBestMode on 16:9 monitor downgraded to 1280x800!")
	}

	// Exact 16:9 1080p match.
	idx = PickBestMode(modes, 1920, 1080)
	if idx != 2 {
		t.Fatalf("PickBestMode(1920, 1080) = %d, want 2", idx)
	}
}
