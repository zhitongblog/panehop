//go:build !windows && !darwin

package screen

func platformSetKeepAwake(_ bool)     {}
func platformSetPrivacyScreen(_ bool) {}
func platformLockScreen()             {}
func platformSleepDisplay()           {}
