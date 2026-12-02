//go:build !windows && !darwin

package tray

func startTray(_ Callbacks) {}
func stopTray()             {}
