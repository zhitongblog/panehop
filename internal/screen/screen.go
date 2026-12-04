package screen

// DisconnectAction values supported by PaneHop hosts.
const (
	ActionKeep         = "keep"
	ActionLock         = "lock"
	ActionSleepDisplay = "sleep_display"
)

// SetKeepAwake prevents or re-allows OS display/system sleep while a remote session is active.
func SetKeepAwake(enabled bool) {
	platformSetKeepAwake(enabled)
}

// SetPrivacyScreen enables or disables a local black privacy overlay that is excluded from screen capture.
func SetPrivacyScreen(enabled bool) {
	platformSetPrivacyScreen(enabled)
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
