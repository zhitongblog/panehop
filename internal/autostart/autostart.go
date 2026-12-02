package autostart

// SetEnabled enables or disables launching PaneHop automatically at user login.
func SetEnabled(enabled bool) error {
	return setEnabled(enabled)
}

// IsEnabled reports whether login autostart is currently configured.
func IsEnabled() bool {
	return isEnabled()
}
