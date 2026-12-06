//go:build !windows && !darwin

package screen

func platformSetKeepAwake(_ bool)                                 {}
func platformSetPrivacyScreen(_ bool)                             {}
func platformLockScreen()                                         {}
func platformSleepDisplay()                                       {}
func platformMatchResolution(_, _ int) (int, int, bool, error)    { return 0, 0, false, nil }
func platformRestoreResolution() (bool, error)                    { return false, nil }
