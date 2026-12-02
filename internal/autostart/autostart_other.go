//go:build !windows && !darwin

package autostart

func setEnabled(_ bool) error { return nil }
func isEnabled() bool         { return false }
