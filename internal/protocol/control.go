package protocol

// ControlType defines DataChannel remote-control events sent from viewer to host.
type ControlType string

const (
	ControlMouseMove       ControlType = "mouse_move"
	ControlMouseDown       ControlType = "mouse_down"
	ControlMouseUp         ControlType = "mouse_up"
	ControlMouseWheel      ControlType = "mouse_wheel"
	ControlKeyDown         ControlType = "key_down"
	ControlKeyUp           ControlType = "key_up"
	ControlReleaseKeys     ControlType = "release_keys"
	ControlRequestKeyframe ControlType = "request_keyframe"
	ControlClipboardSet    ControlType = "clipboard_set"
	ControlPrivacyScreen   ControlType = "privacy_screen"
	ControlSetResolution   ControlType = "set_resolution"
	ControlSetQuality      ControlType = "set_quality"
	ControlPing            ControlType = "ping"
	ControlPong            ControlType = "pong"
)

// MouseButton identifies mouse buttons matching W3C MouseEvent.button.
type MouseButton int

const (
	MouseButtonLeft   MouseButton = 0
	MouseButtonMiddle MouseButton = 1
	MouseButtonRight  MouseButton = 2
)

// ControlMessage is sent over the WebRTC "control" DataChannel.
type ControlMessage struct {
	Type ControlType `json:"t"`

	// Normalized coordinates [0.0, 1.0] relative to captured display bounds.
	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`

	// Mouse button (0=left, 1=middle, 2=right).
	Button MouseButton `json:"b,omitempty"`

	// Scroll wheel deltas (positive = down/right).
	DeltaX float64 `json:"dx,omitempty"`
	DeltaY float64 `json:"dy,omitempty"`

	// W3C KeyboardEvent.code (e.g., "KeyA", "Enter", "ControlLeft").
	Code string `json:"code,omitempty"`
	// Optional printable key value for fallback.
	Key string `json:"key,omitempty"`

	// Clipboard text payload.
	Text string `json:"text,omitempty"`

	// Client timestamp (ms) echoed back in pong for RTT checks.
	Timestamp int64 `json:"ts,omitempty"`

	// Optional boolean flag for toggle controls such as privacy_screen.
	Enabled bool `json:"enabled,omitempty"`

	// Target display resolution (logical pixels) for set_resolution / max cap for set_quality.
	Width       int  `json:"w,omitempty"`
	Height      int  `json:"h,omitempty"`
	Restore     bool `json:"restore,omitempty"`
	BitrateKbps int  `json:"bitrate_kbps,omitempty"`
	FPS         int  `json:"fps,omitempty"`
}
