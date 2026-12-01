//go:build !darwin && !windows

package input

import "github.com/panehop/panehop/internal/protocol"

type unsupportedInjector struct{}

func newPlatformInjector() Injector { return &unsupportedInjector{} }

func checkPermissions() PermissionStatus {
	return PermissionStatus{ScreenRecording: false, Accessibility: false, Platform: "linux"}
}

func openPrivacySettings(_ string) error { return nil }

func (u *unsupportedInjector) Handle(_ protocol.ControlMessage) error { return nil }
