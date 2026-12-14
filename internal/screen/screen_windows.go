//go:build windows

package screen

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                 = windows.NewLazySystemDLL("kernel32.dll")
	user32                   = windows.NewLazySystemDLL("user32.dll")
	gdi32                    = windows.NewLazySystemDLL("gdi32.dll")
	procSetThreadExecState   = kernel32.NewProc("SetThreadExecutionState")
	procLockWorkStation      = user32.NewProc("LockWorkStation")
	procPostMessageW         = user32.NewProc("PostMessageW")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procSetDisplayAffinity     = user32.NewProc("SetWindowDisplayAffinity")
	procEnumDisplaySettingsW   = user32.NewProc("EnumDisplaySettingsW")
	procChangeDisplaySettingsW = user32.NewProc("ChangeDisplaySettingsW")
	procGetStockObject         = gdi32.NewProc("GetStockObject")
)

const (
	esContinuous      = 0x80000000
	esSystemRequired  = 0x00000001
	esDisplayRequired = 0x00000002

	hwndBroadcast  = 0xFFFF
	wmSysCommand   = 0x0112
	wmDestroy      = 0x0002
	wmClose        = 0x0010
	scMonitorPower = 0xF170

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79

	wsPopup         = 0x80000000
	wsExTopmost     = 0x00000008
	wsExToolWindow  = 0x00000080
	wsExTransparent = 0x00000020
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	swShowNoActivate = 4
	blackBrush       = 4

	// WDA_EXCLUDEFROMCAPTURE (Windows 10 2004+): local monitor shows black window, DXGI/WGC capture sees real desktop underneath.
	wdaExcludeFromCapture = 0x00000011

	enumCurrentSettings = 0xFFFFFFFF
	dmFieldsPelsWidth   = 0x00080000
	dmFieldsPelsHeight  = 0x00100000
	dmFieldsFrequency   = 0x00400000
	cdsFullscreen       = 0x00000004
	dispChangeSuccess   = 0
)

// devModeW matches Win32 DEVMODEW (220 bytes).
type devModeW struct {
	dmDeviceName       [32]uint16
	dmSpecVersion      uint16
	dmDriverVersion    uint16
	dmSize             uint16
	dmDriverExtra      uint16
	dmFields           uint32
	dmPositionX        int32
	dmPositionY        int32
	dmDisplayOrient    uint32
	dmDisplayFixedOut  uint32
	dmColor            int16
	dmDuplex           int16
	dmYResolution      int16
	dmTTOption         int16
	dmCollate          int16
	dmFormName         [32]uint16
	dmLogPixels        uint16
	dmBitsPerPel       uint32
	dmPelsWidth        uint32
	dmPelsHeight       uint32
	dmDisplayFlags     uint32
	dmDisplayFrequency uint32
	dmICMMethod        uint32
	dmICMIntent        uint32
	dmMediaType        uint32
	dmDitherType       uint32
	dmReserved1        uint32
	dmReserved2        uint32
	dmPanningWidth     uint32
	dmPanningHeight    uint32
}

var (
	resMu             sync.Mutex
	resolutionChanged bool
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

var (
	privacyMu   sync.Mutex
	privacyHWND uintptr
	classOnce   sync.Once
	privacyProc = syscall.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
		if msg == wmDestroy {
			procPostQuitMessage.Call(0)
			return 0
		}
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	})
)

func platformSetKeepAwake(enabled bool) {
	if enabled {
		_, _, _ = procSetThreadExecState.Call(uintptr(esContinuous | esSystemRequired | esDisplayRequired))
	} else {
		_, _, _ = procSetThreadExecState.Call(uintptr(esContinuous))
	}
}

func platformSetPrivacyScreen(enabled bool) {
	privacyMu.Lock()
	if !enabled {
		hwnd := privacyHWND
		privacyHWND = 0
		privacyMu.Unlock()
		if hwnd != 0 {
			_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
		return
	}
	if privacyHWND != 0 {
		privacyMu.Unlock()
		return
	}
	privacyMu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		clsName, _ := syscall.UTF16PtrFromString("PaneHopPrivacyOverlay")
		classOnce.Do(func() {
			brush, _, _ := procGetStockObject.Call(blackBrush)
			wc := wndClassExW{
				cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
				lpfnWndProc:   privacyProc,
				hbrBackground: brush,
				lpszClassName: clsName,
			}
			_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		})

		vx, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
		vy, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
		vw, _, _ := procGetSystemMetrics.Call(smCXVirtualScreen)
		vh, _, _ := procGetSystemMetrics.Call(smCYVirtualScreen)
		if vw == 0 || vh == 0 {
			vw, _, _ = procGetSystemMetrics.Call(0)
			vh, _, _ = procGetSystemMetrics.Call(1)
		}

		exStyle := uintptr(wsExTopmost | wsExToolWindow | wsExTransparent | wsExNoActivate)
		hwnd, _, _ := procCreateWindowExW.Call(
			exStyle,
			uintptr(unsafe.Pointer(clsName)),
			0,
			uintptr(wsPopup),
			vx, vy, vw, vh,
			0, 0, 0, 0,
		)
		if hwnd == 0 {
			return
		}
		// Exclude this overlay from DXGI / WGC capture so remote viewers still see the real desktop!
		_, _, _ = procSetDisplayAffinity.Call(hwnd, wdaExcludeFromCapture)
		_, _, _ = procShowWindow.Call(hwnd, swShowNoActivate)

		privacyMu.Lock()
		privacyHWND = hwnd
		privacyMu.Unlock()

		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
	}()
}

func platformLockScreen() {
	_, _, _ = procLockWorkStation.Call()
}

func platformSleepDisplay() {
	_, _, _ = procPostMessageW.Call(hwndBroadcast, wmSysCommand, scMonitorPower, 2)
}

func platformMatchResolution(width, height int) (int, int, bool, error) {
	if width <= 0 || height <= 0 {
		return 0, 0, false, nil
	}
	resMu.Lock()
	defer resMu.Unlock()

	var cur devModeW
	cur.dmSize = uint16(unsafe.Sizeof(cur))
	ret, _, _ := procEnumDisplaySettingsW.Call(0, uintptr(enumCurrentSettings), uintptr(unsafe.Pointer(&cur)))
	if ret == 0 {
		return 0, 0, false, fmt.Errorf("EnumDisplaySettingsW(ENUM_CURRENT_SETTINGS) failed")
	}

	var rawModes []devModeW
	var candidates []DisplayMode
	for idx := uint32(0); idx < 512; idx++ {
		var m devModeW
		m.dmSize = uint16(unsafe.Sizeof(m))
		ok, _, _ := procEnumDisplaySettingsW.Call(0, uintptr(idx), uintptr(unsafe.Pointer(&m)))
		if ok == 0 {
			break
		}
		if m.dmBitsPerPel != 0 && m.dmBitsPerPel < 32 {
			continue
		}
		// Never switch into rotated (portrait/inverted) modes.
		if m.dmDisplayOrient != cur.dmDisplayOrient {
			continue
		}
		rawModes = append(rawModes, m)
		candidates = append(candidates, DisplayMode{
			Width:   int(m.dmPelsWidth),
			Height:  int(m.dmPelsHeight),
			Refresh: float64(m.dmDisplayFrequency),
		})
	}

	bestIdx := PickBestMode(candidates, width, height)
	if bestIdx < 0 {
		return 0, 0, false, fmt.Errorf("no suitable display mode found for %dx%d", width, height)
	}
	chosen := rawModes[bestIdx]
	if chosen.dmPelsWidth == cur.dmPelsWidth && chosen.dmPelsHeight == cur.dmPelsHeight {
		return int(chosen.dmPelsWidth), int(chosen.dmPelsHeight), false, nil
	}

	chosen.dmFields = dmFieldsPelsWidth | dmFieldsPelsHeight
	if chosen.dmDisplayFrequency > 0 {
		chosen.dmFields |= dmFieldsFrequency
	}
	// Use CDS_FULLSCREEN so the display change is temporary and never corrupts Windows registry settings.
	rc, _, _ := procChangeDisplaySettingsW.Call(uintptr(unsafe.Pointer(&chosen)), uintptr(cdsFullscreen))
	if int32(rc) != dispChangeSuccess {
		return 0, 0, false, fmt.Errorf("ChangeDisplaySettingsW failed (code %d)", int32(rc))
	}
	resolutionChanged = true
	return int(chosen.dmPelsWidth), int(chosen.dmPelsHeight), true, nil
}

func platformRestoreResolution() (bool, error) {
	resMu.Lock()
	defer resMu.Unlock()
	if !resolutionChanged {
		return false, nil
	}
	resolutionChanged = false
	// Passing NULL restores the exact native display settings stored in the Windows registry.
	rc, _, _ := procChangeDisplaySettingsW.Call(0, 0)
	if int32(rc) != dispChangeSuccess {
		return false, fmt.Errorf("ChangeDisplaySettingsW(NULL) restore failed (code %d)", int32(rc))
	}
	return true, nil
}
