package screen

import "math"

// DisconnectAction values supported by PaneHop hosts.
const (
	ActionKeep         = "keep"
	ActionLock         = "lock"
	ActionSleepDisplay = "sleep_display"
)

// DisplayMode describes a candidate OS display mode.
type DisplayMode struct {
	Width   int
	Height  int
	Refresh float64
	HiDPI   bool
}

// PickBestMode selects the index of the display mode that best matches targetW x targetH,
// balancing aspect-ratio fit with sharpness so high-DPI / 1080p+ monitors are never downgraded
// to blurry low-res modes like 1280x800 just to chase a slightly closer aspect ratio.
// Returns -1 if no usable mode (>= 800x600) is available.
func PickBestMode(modes []DisplayMode, targetW, targetH int) int {
	if targetW <= 0 || targetH <= 0 || len(modes) == 0 {
		return -1
	}

	hasHD := false
	for _, m := range modes {
		if m.Width >= 1280 && m.Height >= 720 {
			hasHD = true
			break
		}
	}

	targetAspect := float64(targetW) / float64(targetH)
	bestIdx := -1
	bestScore := math.MaxFloat64

	for i, m := range modes {
		if m.Width < 800 || m.Height < 600 {
			continue
		}
		if hasHD && (m.Width < 1280 || m.Height < 720) {
			continue
		}
		aspect := float64(m.Width) / float64(m.Height)
		aspectDiff := math.Abs(aspect - targetAspect)

		wDiff := math.Abs(float64(m.Width-targetW)) / float64(targetW)
		hDiff := math.Abs(float64(m.Height-targetH)) / float64(targetH)
		sizeDiff := (wDiff + hDiff) / 2.0

		// Penalize aggressive downscaling below 1080p when target is high-res.
		downscalePenalty := 0.0
		if m.Width < targetW && m.Width < 1920 && targetW >= 1920 {
			downscalePenalty = 0.65
		}

		score := aspectDiff*2.2 + sizeDiff + downscalePenalty

		// Prefer HiDPI and ~60Hz refresh rate as tiny tie-breakers.
		if m.HiDPI {
			score -= 0.005
		}
		if m.Refresh >= 59 && m.Refresh <= 61 {
			score -= 0.002
		} else if m.Refresh > 0 && m.Refresh < 50 {
			score += 0.08
		}

		if score < bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	return bestIdx
}

// SetKeepAwake prevents or re-allows OS display/system sleep while a remote session is active.
func SetKeepAwake(enabled bool) {
	platformSetKeepAwake(enabled)
}

// SetPrivacyScreen enables or disables a local black privacy overlay that is excluded from screen capture.
func SetPrivacyScreen(enabled bool) {
	platformSetPrivacyScreen(enabled)
}

// MatchResolution switches the primary display to the supported mode closest to width x height,
// remembering the original mode so RestoreResolution can revert it cleanly on disconnect.
func MatchResolution(width, height int) (appliedW, appliedH int, changed bool, err error) {
	return platformMatchResolution(width, height)
}

// RestoreResolution reverts the primary display to the mode saved before MatchResolution.
func RestoreResolution() (changed bool, err error) {
	return platformRestoreResolution()
}

// RunDisconnectAction executes the configured screen action after the last viewer disconnects.
// Defaults to ActionKeep (do nothing — never turn off the remote screen unexpectedly).
func RunDisconnectAction(action string) {
	switch action {
	case ActionLock:
		platformLockScreen()
	case ActionSleepDisplay:
		platformSleepDisplay()
	default:
		// ActionKeep: leave remote display untouched.
	}
}
