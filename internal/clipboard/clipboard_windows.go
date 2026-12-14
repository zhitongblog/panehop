//go:build windows

package clipboard

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalSize       = kernel32.NewProc("GlobalSize")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

func openClipboardWithRetry() bool {
	for i := 0; i < 5; i++ {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return false
}

func platformReadText() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if !openClipboardWithRetry() {
		return "", fmt.Errorf("OpenClipboard failed")
	}
	defer procCloseClipboard.Call()

	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", nil
	}
	defer procGlobalUnlock.Call(h)

	sizeBytes, _, _ := procGlobalSize.Call(h)
	maxWords := int(sizeBytes / 2)
	if maxWords <= 0 {
		return "", nil
	}
	if maxWords > MaxTextBytes/2 {
		maxWords = MaxTextBytes / 2
	}

	slice := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), maxWords)
	n := 0
	for n < len(slice) && slice[n] != 0 {
		n++
	}
	return string(utf16.Decode(slice[:n])), nil
}

func platformWriteText(text string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(u16) * 2)

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed")
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u16))
	copy(dst, u16)
	procGlobalUnlock.Call(hMem)

	if !openClipboardWithRetry() {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("OpenClipboard failed")
	}
	defer procCloseClipboard.Call()

	_, _, _ = procEmptyClipboard.Call()
	r, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	if r == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData failed")
	}
	// Ownership of hMem transfers to Windows on success; do not free it.
	return nil
}
