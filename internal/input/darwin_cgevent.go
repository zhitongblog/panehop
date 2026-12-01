//go:build darwin

package input

/*
#cgo LDFLAGS: -framework CoreGraphics -framework ApplicationServices

#include <CoreGraphics/CoreGraphics.h>
#include <ApplicationServices/ApplicationServices.h>

static int panehop_has_screen_permission(void) {
    return CGPreflightScreenCaptureAccess() ? 1 : 0;
}

static void panehop_request_screen_permission(void) {
    CGRequestScreenCaptureAccess();
}

static int panehop_has_ax_permission(void) {
    return AXIsProcessTrusted() ? 1 : 0;
}

static void panehop_request_ax_permission(void) {
    const void *keys[] = { kAXTrustedCheckOptionPrompt };
    const void *vals[] = { kCFBooleanTrue };
    CFDictionaryRef opts = CFDictionaryCreate(
        kCFAllocatorDefault,
        keys,
        vals,
        1,
        &kCFTypeDictionaryKeyCallBacks,
        &kCFTypeDictionaryValueCallBacks
    );
    AXIsProcessTrustedWithOptions(opts);
    if (opts != NULL) {
        CFRelease(opts);
    }
}

static void panehop_mouse_event(int event_type, double nx, double ny, int button) {
    CGDirectDisplayID mainID = CGMainDisplayID();
    double w = (double)CGDisplayPixelsWide(mainID);
    double h = (double)CGDisplayPixelsHigh(mainID);
    CGPoint pt = CGPointMake(nx * w, ny * h);

    CGEventType cgType = kCGEventMouseMoved;
    CGMouseButton cgBtn = kCGMouseButtonLeft;
    if (button == 1) cgBtn = kCGMouseButtonCenter;
    if (button == 2) cgBtn = kCGMouseButtonRight;

    switch (event_type) {
        case 0: // move
            cgType = kCGEventMouseMoved;
            break;
        case 1: // down
            if (button == 2) cgType = kCGEventRightMouseDown;
            else if (button == 1) cgType = kCGEventOtherMouseDown;
            else cgType = kCGEventLeftMouseDown;
            break;
        case 2: // up
            if (button == 2) cgType = kCGEventRightMouseUp;
            else if (button == 1) cgType = kCGEventOtherMouseUp;
            else cgType = kCGEventLeftMouseUp;
            break;
        case 3: // drag
            if (button == 2) cgType = kCGEventRightMouseDragged;
            else if (button == 1) cgType = kCGEventOtherMouseDragged;
            else cgType = kCGEventLeftMouseDragged;
            break;
    }

    CGEventRef ev = CGEventCreateMouseEvent(NULL, cgType, pt, cgBtn);
    if (ev != NULL) {
        CGEventPost(kCGHIDEventTap, ev);
        CFRelease(ev);
    }
}

static void panehop_scroll_event(int dx, int dy) {
    CGEventRef ev = CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitPixel, 2, dy, dx);
    if (ev != NULL) {
        CGEventPost(kCGHIDEventTap, ev);
        CFRelease(ev);
    }
}

static void panehop_key_event(uint16_t keycode, int down) {
    CGEventRef ev = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)keycode, down ? true : false);
    if (ev != NULL) {
        CGEventPost(kCGHIDEventTap, ev);
        CFRelease(ev);
    }
}
*/
import "C"

import (
	"os/exec"
	"sync"

	"github.com/panehop/panehop/internal/protocol"
)

type darwinInjector struct {
	mu          sync.Mutex
	downButtons map[protocol.MouseButton]bool
}

func newPlatformInjector() Injector {
	return &darwinInjector{
		downButtons: make(map[protocol.MouseButton]bool),
	}
}

func checkPermissions() PermissionStatus {
	return PermissionStatus{
		ScreenRecording: C.panehop_has_screen_permission() != 0,
		Accessibility:   C.panehop_has_ax_permission() != 0,
		Platform:        "darwin",
	}
}

func openPrivacySettings(kind string) error {
	if kind == "accessibility" {
		C.panehop_request_ax_permission()
		return exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility").Start()
	}
	C.panehop_request_screen_permission()
	return exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture").Start()
}

func (d *darwinInjector) Handle(msg protocol.ControlMessage) error {
	switch msg.Type {
	case protocol.ControlMouseMove:
		d.mu.Lock()
		dragging := false
		btn := protocol.MouseButtonLeft
		for b, down := range d.downButtons {
			if down {
				dragging = true
				btn = b
				break
			}
		}
		d.mu.Unlock()
		evType := 0
		if dragging {
			evType = 3
		}
		C.panehop_mouse_event(C.int(evType), C.double(clamp01(msg.X)), C.double(clamp01(msg.Y)), C.int(btn))

	case protocol.ControlMouseDown:
		d.mu.Lock()
		d.downButtons[msg.Button] = true
		d.mu.Unlock()
		C.panehop_mouse_event(1, C.double(clamp01(msg.X)), C.double(clamp01(msg.Y)), C.int(msg.Button))

	case protocol.ControlMouseUp:
		d.mu.Lock()
		d.downButtons[msg.Button] = false
		d.mu.Unlock()
		C.panehop_mouse_event(2, C.double(clamp01(msg.X)), C.double(clamp01(msg.Y)), C.int(msg.Button))

	case protocol.ControlMouseWheel:
		C.panehop_scroll_event(C.int(-msg.DeltaX), C.int(-msg.DeltaY))

	case protocol.ControlKeyDown:
		if kc, ok := darwinKeyMap[msg.Code]; ok {
			C.panehop_key_event(C.uint16_t(kc), 1)
		}

	case protocol.ControlKeyUp:
		if kc, ok := darwinKeyMap[msg.Code]; ok {
			C.panehop_key_event(C.uint16_t(kc), 0)
		}
	}
	return nil
}

// W3C KeyboardEvent.code -> macOS Carbon/CoreGraphics virtual key codes.
var darwinKeyMap = map[string]uint16{
	"KeyA": 0x00, "KeyS": 0x01, "KeyD": 0x02, "KeyF": 0x03, "KeyH": 0x04,
	"KeyG": 0x05, "KeyZ": 0x06, "KeyX": 0x07, "KeyC": 0x08, "KeyV": 0x09,
	"KeyB": 0x0B, "KeyQ": 0x0C, "KeyW": 0x0D, "KeyE": 0x0E, "KeyR": 0x0F,
	"KeyY": 0x10, "KeyT": 0x11, "Digit1": 0x12, "Digit2": 0x13, "Digit3": 0x14,
	"Digit4": 0x15, "Digit6": 0x16, "Digit5": 0x17, "Equal": 0x18, "Digit9": 0x19,
	"Digit7": 0x1A, "Minus": 0x1B, "Digit8": 0x1C, "Digit0": 0x1D, "BracketRight": 0x1E,
	"KeyO": 0x1F, "KeyU": 0x20, "BracketLeft": 0x21, "KeyI": 0x22, "KeyP": 0x23,
	"Enter": 0x24, "KeyL": 0x25, "KeyJ": 0x26, "Quote": 0x27, "KeyK": 0x28,
	"Semicolon": 0x29, "Backslash": 0x2A, "Comma": 0x2B, "Slash": 0x2C, "KeyN": 0x2D,
	"KeyM": 0x2E, "Period": 0x2F, "Tab": 0x30, "Space": 0x31, "Backquote": 0x32,
	"Backspace": 0x33, "Escape": 0x35,
	"MetaLeft": 0x37, "MetaRight": 0x36, "ShiftLeft": 0x38, "CapsLock": 0x39,
	"AltLeft": 0x3A, "ControlLeft": 0x3B, "ShiftRight": 0x3C, "AltRight": 0x3D,
	"ControlRight": 0x3E, "Delete": 0x75,
	"ArrowLeft": 0x7B, "ArrowRight": 0x7C, "ArrowDown": 0x7D, "ArrowUp": 0x7E,
	"Home": 0x73, "End": 0x77, "PageUp": 0x74, "PageDown": 0x79,
	"F1": 0x7A, "F2": 0x78, "F3": 0x63, "F4": 0x76, "F5": 0x60, "F6": 0x61,
	"F7": 0x62, "F8": 0x64, "F9": 0x65, "F10": 0x6D, "F11": 0x67, "F12": 0x6F,
}
