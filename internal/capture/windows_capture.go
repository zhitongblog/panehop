//go:build windows

package capture

/*
#cgo CXXFLAGS: -std=c++17 -fno-exceptions -fno-rtti
#cgo LDFLAGS: -static-libgcc -static-libstdc++ -ld3d11 -ldxgi -lmfplat -lmfuuid -lole32 -loleaut32 -lgdi32 -luser32

#include <stdlib.h>
#include "windows_dxgi_mf.h"

extern void goPaneHopWinFrameCallback(void *user_ctx, uint8_t *data, int len, int is_keyframe, int64_t duration_ns);
*/
import "C"

import (
	"context"
	"errors"
	"runtime/cgo"
	"sync"
	"time"
	"unsafe"
)

type winCallbackState struct {
	mu     sync.Mutex
	closed bool
	ch     chan Frame
}

//export goPaneHopWinFrameCallback
func goPaneHopWinFrameCallback(userCtx unsafe.Pointer, data *C.uint8_t, length C.int, isKeyframe C.int, durationNs C.int64_t) {
	if userCtx == nil || data == nil || length <= 0 {
		return
	}
	h := cgo.Handle(userCtx)
	state, ok := h.Value().(*winCallbackState)
	if !ok || state == nil {
		return
	}

	buf := C.GoBytes(unsafe.Pointer(data), length)
	frame := Frame{
		Data:       buf,
		Duration:   time.Duration(durationNs),
		IsKeyframe: isKeyframe != 0,
	}

	state.mu.Lock()
	if !state.closed {
		select {
		case state.ch <- frame:
		default:
		}
	}
	state.mu.Unlock()
}

type windowsDXGISource struct {
	mu      sync.Mutex
	handle  unsafe.Pointer
	cgoH    cgo.Handle
	state   *winCallbackState
	stopped bool
}

func newPlatformSource() VideoSource {
	return &windowsDXGISource{}
}

func (s *windowsDXGISource) Start(ctx context.Context, cfg Config) (<-chan Frame, error) {
	if cfg.FPS <= 0 {
		cfg.FPS = 30
	}
	if cfg.BitrateKbps <= 0 {
		cfg.BitrateKbps = 2500
	}
	if cfg.MaxWidth <= 0 {
		cfg.MaxWidth = 1920
	}
	if cfg.MaxHeight <= 0 {
		cfg.MaxHeight = 1080
	}

	ch := make(chan Frame, 2)
	state := &winCallbackState{ch: ch}
	cgoH := cgo.NewHandle(state)

	var cErr *C.char
	handle := C.panehop_win_start(
		C.int(cfg.FPS),
		C.int(cfg.BitrateKbps),
		C.int(cfg.MaxWidth),
		C.int(cfg.MaxHeight),
		C.panehop_win_frame_cb(C.goPaneHopWinFrameCallback),
		unsafe.Pointer(cgoH),
		&cErr,
	)
	if handle == nil {
		cgoH.Delete()
		close(ch)
		msg := "failed to start Windows DXGI/MediaFoundation capture"
		if cErr != nil {
			msg = C.GoString(cErr)
			C.free(unsafe.Pointer(cErr))
		}
		return nil, errors.New(msg)
	}

	s.mu.Lock()
	s.handle = handle
	s.cgoH = cgoH
	s.state = state
	s.stopped = false
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		_ = s.Close()
	}()

	return ch, nil
}

func (s *windowsDXGISource) RequestKeyframe() {
	s.mu.Lock()
	h := s.handle
	s.mu.Unlock()
	if h != nil {
		C.panehop_win_request_keyframe(h)
	}
}

func (s *windowsDXGISource) Close() error {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	s.stopped = true
	h := s.handle
	cgoH := s.cgoH
	state := s.state
	s.handle = nil
	s.cgoH = 0
	s.state = nil
	s.mu.Unlock()

	if state != nil {
		state.mu.Lock()
		state.closed = true
		close(state.ch)
		state.mu.Unlock()
	}
	if h != nil {
		C.panehop_win_stop(h)
	}
	if cgoH != 0 {
		cgoH.Delete()
	}
	return nil
}
