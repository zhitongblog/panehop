//go:build darwin

package tray

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa

void panehop_darwin_tray_start(void);
void panehop_darwin_tray_stop(void);
*/
import "C"

import "sync"

var (
	darwinMu sync.Mutex
	darwinCB Callbacks
)

//export goPaneHopTrayShow
func goPaneHopTrayShow() {
	darwinMu.Lock()
	cb := darwinCB.OnShow
	darwinMu.Unlock()
	if cb != nil {
		go cb()
	}
}

//export goPaneHopTrayQuit
func goPaneHopTrayQuit() {
	darwinMu.Lock()
	cb := darwinCB.OnQuit
	darwinMu.Unlock()
	if cb != nil {
		go cb()
	}
}

func startTray(cb Callbacks) {
	darwinMu.Lock()
	darwinCB = cb
	darwinMu.Unlock()
	C.panehop_darwin_tray_start()
}

func stopTray() {
	C.panehop_darwin_tray_stop()
}
