//go:build windows

package input

import (
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/panehop/panehop/internal/protocol"
	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procSendInput           = user32.NewProc("SendInput")
	procMapVirtualKeyW      = user32.NewProc("MapVirtualKeyW")
	procOpenInputDesktop    = user32.NewProc("OpenInputDesktop")
	procSetThreadDesktop    = user32.NewProc("SetThreadDesktop")
	procGetThreadDesktop    = user32.NewProc("GetThreadDesktop")
	procCloseDesktop        = user32.NewProc("CloseDesktop")
	procGetUserObjectInfoW  = user32.NewProc("GetUserObjectInformationW")
	procGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")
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

	genericAllDesktop = 0x10000000
	desktopAccessMask = 0x0001 | 0x0002 | 0x0040 | 0x0080 | 0x0100 // READOBJECTS|CREATEWINDOW|WRITEOBJECTS|ENUMERATE|SWITCHDESKTOP
	uoiName           = 2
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

type inputTask struct {
	fn func()
}

type windowsInjector struct {
	mu       sync.Mutex
	downKeys map[string]bool
	tasks    chan inputTask
}

func newPlatformInjector() Injector {
	w := &windowsInjector{
		downKeys: make(map[string]bool),
		tasks:    make(chan inputTask, 256),
	}
	go w.runWorker()
	return w
}

func desktopName(hDesk uintptr) string {
	if hDesk == 0 {
		return ""
	}
	var buf [256]uint16
	var needed uint32
	ret, _, _ := procGetUserObjectInfoW.Call(
		hDesk,
		uintptr(uoiName),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)*2),
		uintptr(unsafe.Pointer(&needed)),
	)
	if ret == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

// syncInputDesktop attaches the locked OS thread to the currently active input desktop
// (Default or Winlogon during UAC Secure Desktop / lock screen).
func syncInputDesktop() {
	hDesk, _, _ := procOpenInputDesktop.Call(0, 0, uintptr(genericAllDesktop))
	if hDesk == 0 {
		hDesk, _, _ = procOpenInputDesktop.Call(0, 0, uintptr(desktopAccessMask))
	}
	if hDesk == 0 {
		return
	}
	defer procCloseDesktop.Call(hDesk)

	tid, _, _ := procGetCurrentThreadID.Call()
	curDesk, _, _ := procGetThreadDesktop.Call(tid)
	inName := desktopName(hDesk)
	curName := desktopName(curDesk)
	if inName != "" && !strings.EqualFold(inName, curName) {
		_, _, _ = procSetThreadDesktop.Call(hDesk)
	}
}

func (w *windowsInjector) runWorker() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	syncInputDesktop()
	var lastSync time.Time
	for task := range w.tasks {
		if time.Since(lastSync) >= 200*time.Millisecond {
			syncInputDesktop()
			lastSync = time.Now()
		}
		task.fn()
	}
}

func (w *windowsInjector) dispatch(fn func()) {
	select {
	case w.tasks <- inputTask{fn: fn}:
	default:
		// Drop oldest move if queue is saturated rather than blocking WebRTC DataChannel.
	}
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

func sendKey(code string, vk uint16, up bool) {
	var flags uint32
	if up {
		flags |= keyEventKeyUp
	}
	if code == "NumpadEnter" {
		flags |= keyEventExtendedKey
	} else {
		switch vk {
		case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28,
			0x2C, 0x2D, 0x2E, 0x5B, 0x5C, 0x5D, 0x6F, 0x90, 0xA3, 0xA5:
			flags |= keyEventExtendedKey
		}
	}
	scan, _, _ := procMapVirtualKeyW.Call(uintptr(vk), 0)
	in := winKeyInput{
		typ: inputKeyboard,
		ki: keybdInput{
			wVk:     vk,
			wScan:   uint16(scan),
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
		w.dispatch(func() {
			sendMouse(absX, absY, 0, mouseEventMove|mouseEventAbsolute)
		})

	case protocol.ControlMouseDown:
		var flag uint32 = mouseEventLeftDown
		if msg.Button == protocol.MouseButtonRight {
			flag = mouseEventRightDown
		} else if msg.Button == protocol.MouseButtonMiddle {
			flag = mouseEventMiddleDown
		}
		w.dispatch(func() {
			sendMouse(absX, absY, 0, mouseEventMove|mouseEventAbsolute|flag)
		})

	case protocol.ControlMouseUp:
		var flag uint32 = mouseEventLeftUp
		if msg.Button == protocol.MouseButtonRight {
			flag = mouseEventRightUp
		} else if msg.Button == protocol.MouseButtonMiddle {
			flag = mouseEventMiddleUp
		}
		w.dispatch(func() {
			sendMouse(absX, absY, 0, mouseEventMove|mouseEventAbsolute|flag)
		})

	case protocol.ControlMouseWheel:
		dy, dx := msg.DeltaY, msg.DeltaX
		w.dispatch(func() {
			if dy != 0 {
				wheelDelta := int32(-dy * 1.2)
				sendMouse(0, 0, uint32(wheelDelta), mouseEventWheel)
			}
			if dx != 0 {
				wheelDelta := int32(dx * 1.2)
				sendMouse(0, 0, uint32(wheelDelta), mouseEventHWheel)
			}
		})

	case protocol.ControlKeyDown:
		if vk, ok := winVKMap[msg.Code]; ok {
			code := msg.Code
			w.mu.Lock()
			w.downKeys[code] = true
			w.mu.Unlock()
			w.dispatch(func() {
				sendKey(code, vk, false)
			})
		}

	case protocol.ControlKeyUp:
		if vk, ok := winVKMap[msg.Code]; ok {
			code := msg.Code
			w.mu.Lock()
			delete(w.downKeys, code)
			w.mu.Unlock()
			w.dispatch(func() {
				sendKey(code, vk, true)
			})
		}
	}
	return nil
}

// ReleaseAll releases any currently pressed keys to prevent stuck modifiers on disconnect.
func (w *windowsInjector) ReleaseAll() {
	w.mu.Lock()
	keys := make([]string, 0, len(w.downKeys))
	for code, down := range w.downKeys {
		if down {
			keys = append(keys, code)
		}
	}
	w.downKeys = make(map[string]bool)
	w.mu.Unlock()

	if len(keys) == 0 {
		return
	}
	w.dispatch(func() {
		for _, code := range keys {
			if vk, ok := winVKMap[code]; ok {
				sendKey(code, vk, true)
			}
		}
	})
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
	"Insert": 0x2D, "Delete": 0x2E, "MetaLeft": 0x5B, "MetaRight": 0x5C, "ContextMenu": 0x5D,
	"PrintScreen": 0x2C, "ScrollLock": 0x91, "Pause": 0x13, "NumLock": 0x90, "IntlBackslash": 0xE2,
	"Semicolon": 0xBA, "Equal": 0xBB, "Comma": 0xBC, "Minus": 0xBD, "Period": 0xBE,
	"Slash": 0xBF, "Backquote": 0xC0, "BracketLeft": 0xDB, "Backslash": 0xDC,
	"BracketRight": 0xDD, "Quote": 0xDE,
	"F1": 0x70, "F2": 0x71, "F3": 0x72, "F4": 0x73, "F5": 0x74, "F6": 0x75,
	"F7": 0x76, "F8": 0x77, "F9": 0x78, "F10": 0x79, "F11": 0x7A, "F12": 0x7B,
	"F13": 0x7C, "F14": 0x7D, "F15": 0x7E, "F16": 0x7F, "F17": 0x80, "F18": 0x81,
	"F19": 0x82, "F20": 0x83,
	"Numpad0": 0x60, "Numpad1": 0x61, "Numpad2": 0x62, "Numpad3": 0x63, "Numpad4": 0x64,
	"Numpad5": 0x65, "Numpad6": 0x66, "Numpad7": 0x67, "Numpad8": 0x68, "Numpad9": 0x69,
	"NumpadMultiply": 0x6A, "NumpadAdd": 0x6B, "NumpadSubtract": 0x6D,
	"NumpadDecimal": 0x6E, "NumpadDivide": 0x6F, "NumpadEnter": 0x0D,
}
