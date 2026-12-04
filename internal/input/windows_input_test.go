//go:build windows

package input

import (
	"testing"
	"unsafe"
)

func TestWinInputStructSize(t *testing.T) {
	// Win32 SendInput rejects any cbSize != sizeof(INPUT) (40 bytes on amd64) with ERROR_INVALID_PARAMETER.
	if got := unsafe.Sizeof(winInput{}); got != 40 {
		t.Fatalf("sizeof(winInput) = %d, want 40", got)
	}
	if got := unsafe.Sizeof(winKeyInput{}); got != 40 {
		t.Fatalf("sizeof(winKeyInput) = %d, want 40", got)
	}
}
