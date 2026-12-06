package input

import "github.com/panehop/panehop/internal/protocol"

// PermissionStatus reports OS-level screen recording and input control permissions.
type PermissionStatus struct {
	ScreenRecording bool   `json:"screen_recording"`
	Accessibility   bool   `json:"accessibility"`
	Platform        string `json:"platform"`
}

// Injector dispatches remote mouse, wheel, and keyboard events into the host OS.
type Injector interface {
	Handle(msg protocol.ControlMessage) error
}

// Releaser is optionally implemented by platform injectors to release any held keys/buttons.
type Releaser interface {
	ReleaseAll()
}

// ReleaseAll releases any currently pressed keys/buttons if the injector supports it.
func ReleaseAll(inj Injector) {
	if r, ok := inj.(Releaser); ok {
		r.ReleaseAll()
	}
}

// NewPlatformInjector creates the native input injector for the current OS.
func NewPlatformInjector() Injector {
	return newPlatformInjector()
}

// CheckPermissions queries whether the current OS grants capture and input privileges.
func CheckPermissions() PermissionStatus {
	return checkPermissions()
}

// OpenPrivacySettings opens the OS privacy settings pane (primarily helpful on macOS).
func OpenPrivacySettings(kind string) error {
	return openPrivacySettings(kind)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
