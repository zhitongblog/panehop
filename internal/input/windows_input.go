//go:build windows

package input

import (
	"unsafe"

	"github.com/panehop/panehop/internal/protocol"
	"golang.org/x/sys/windows"
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	procSendInput = user32.NewProc("SendInput")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventMove        = 0x0001
	mouseEventLeftDown    = 0x0002
	mouseEventLeftUp      = 0x0004
	mouseEventRightDown   = 0x0008
	mouseEventRightUp     = 0x0010
	mouseEventMiddleDown  = 0x0020
	mouseEventMiddleUp    = 0x0040
	mouseEventWheel       = 0x0800
	mouseEventHWheel      = 0x1000
	mouseEventAbsolute    = 0x8000
	mouseEventVirtualDesk = 0x4000

	keyEventExtendedKey = 0x0001
	keyEventKeyUp       = 0x0002
)

type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// winInput and winKeyInput must match the exact 40-byte Win32 INPUT struct on amd64:
//   DWORD type (4) + padding (4) + union (32) = 40 bytes.
// mouseInput is 32 bytes (5*4 + 4 pad + 8 uintptr), keybdInput is 24 bytes (2+2+4+4 + 4 pad + 8 uintptr).
type winInput struct {
	typ uint32
	_   uint32
	mi  mouseInput
}

type winKeyInput struct {
	typ uint32
	_   uint32
	ki  keybdInput
	_   [8]byte
}

type windowsInjector struct{}

func newPlatformInjector() Injector {
	return &windowsInjector{}
}

func checkPermissions() PermissionStatus {
	// Windows desktop applications do not require macOS-style TCC grants for standard user desktop control.
	return PermissionStatus{
		ScreenRecording: true,
		Accessibility:   true,
		Platform:        "windows",
	}
}

func openPrivacySettings(_ string) error { return nil }

func sendMouse(dx, dy int32, data, flags uint32) {
	in := winInput{
		typ: inputMouse,
		mi: mouseInput{
			dx:        dx,
			dy:        dy,
			mouseData: data,
			dwFlags:   flags,
		},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func sendKey(vk uint16, up bool) {
	var flags uint32
	if up {
		flags |= keyEventKeyUp
	}
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2D, 0x2E, 0x5B, 0x5C, 0xA3, 0xA5:
		flags |= keyEventExtendedKey
	}
	in := winKeyInput{
		typ: inputKeyboard,
		ki: keybdInput{
			wVk:     vk,
			dwFlags: flags,
		},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func (w *windowsInjector) Handle(msg protocol.ControlMessage) error {
	absX := int32(clamp01(msg.X) * 65535.0)
	absY := int32(clamp01(msg.Y) * 65535.0)

	switch msg.Type {
	case protocol.ControlMouseMove:
		sendMouse(absX, absY, 0, mouseEventMove|mouseEventAbsolute)

	case protocol.ControlMouseDown:
		var flag uint32 = mouseEventLeftDown
		if msg.Button == protocol.MouseButtonRight {
			flag = mouseEventRightDown
		} else if msg.Button == protocol.MouseButtonMiddle {
			flag = mouseEventMiddleDown
		}
		sendMouse(absX, absY, 0, mouseEventMove|mouseEventAbsolute|flag)

	case protocol.ControlMouseUp:
		var flag uint32 = mouseEventLeftUp
		if msg.Button == protocol.MouseButtonRight {
			flag = mouseEventRightUp
		} else if msg.Button == protocol.MouseButtonMiddle {
			flag = mouseEventMiddleUp
		}
		sendMouse(absX, absY, 0, mouseEventMove|mouseEventAbsolute|flag)

	case protocol.ControlMouseWheel:
		if msg.DeltaY != 0 {
			wheelDelta := int32(-msg.DeltaY * 1.2)
			sendMouse(0, 0, uint32(wheelDelta), mouseEventWheel)
		}
		if msg.DeltaX != 0 {
			wheelDelta := int32(msg.DeltaX * 1.2)
			sendMouse(0, 0, uint32(wheelDelta), mouseEventHWheel)
		}

	case protocol.ControlKeyDown:
		if vk, ok := winVKMap[msg.Code]; ok {
			sendKey(vk, false)
		}

	case protocol.ControlKeyUp:
		if vk, ok := winVKMap[msg.Code]; ok {
			sendKey(vk, true)
		}
	}
	return nil
}

// W3C KeyboardEvent.code -> Win32 Virtual-Key codes.
var winVKMap = map[string]uint16{
	"KeyA": 0x41, "KeyB": 0x42, "KeyC": 0x43, "KeyD": 0x44, "KeyE": 0x45,
	"KeyF": 0x46, "KeyG": 0x47, "KeyH": 0x48, "KeyI": 0x49, "KeyJ": 0x4A,
	"KeyK": 0x4B, "KeyL": 0x4C, "KeyM": 0x4D, "KeyN": 0x4E, "KeyO": 0x4F,
	"KeyP": 0x50, "KeyQ": 0x51, "KeyR": 0x52, "KeyS": 0x53, "KeyT": 0x54,
	"KeyU": 0x55, "KeyV": 0x56, "KeyW": 0x57, "KeyX": 0x58, "KeyY": 0x59,
	"KeyZ": 0x5A,
	"Digit0": 0x30, "Digit1": 0x31, "Digit2": 0x32, "Digit3": 0x33, "Digit4": 0x34,
	"Digit5": 0x35, "Digit6": 0x36, "Digit7": 0x37, "Digit8": 0x38, "Digit9": 0x39,
	"Backspace": 0x08, "Tab": 0x09, "Enter": 0x0D, "ShiftLeft": 0xA0, "ShiftRight": 0xA1,
	"ControlLeft": 0xA2, "ControlRight": 0xA3, "AltLeft": 0xA4, "AltRight": 0xA5,
	"CapsLock": 0x14, "Escape": 0x1B, "Space": 0x20,
	"PageUp": 0x21, "PageDown": 0x22, "End": 0x23, "Home": 0x24,
	"ArrowLeft": 0x25, "ArrowUp": 0x26, "ArrowRight": 0x27, "ArrowDown": 0x28,
	"Insert": 0x2D, "Delete": 0x2E, "MetaLeft": 0x5B, "MetaRight": 0x5C,
	"Semicolon": 0xBA, "Equal": 0xBB, "Comma": 0xBC, "Minus": 0xBD, "Period": 0xBE,
	"Slash": 0xBF, "Backquote": 0xC0, "BracketLeft": 0xDB, "Backslash": 0xDC,
	"BracketRight": 0xDD, "Quote": 0xDE,
	"F1": 0x70, "F2": 0x71, "F3": 0x72, "F4": 0x73, "F5": 0x74, "F6": 0x75,
	"F7": 0x76, "F8": 0x77, "F9": 0x78, "F10": 0x79, "F11": 0x7A, "F12": 0x7B,
}
