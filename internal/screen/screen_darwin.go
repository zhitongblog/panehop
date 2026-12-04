//go:build darwin

package screen

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>
#import <dlfcn.h>

static NSMutableArray<NSWindow *> *gPrivacyWindows = nil;

static void panehop_darwin_set_privacy(int enabled) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!enabled) {
            if (gPrivacyWindows != nil) {
                for (NSWindow *w in gPrivacyWindows) {
                    [w orderOut:nil];
                }
                [gPrivacyWindows removeAllObjects];
            }
            return;
        }
        if (gPrivacyWindows == nil) {
            gPrivacyWindows = [NSMutableArray array];
        }
        if (gPrivacyWindows.count > 0) {
            return;
        }
        for (NSScreen *scr in [NSScreen screens]) {
            NSWindow *w = [[NSWindow alloc] initWithContentRect:scr.frame
                                                      styleMask:NSWindowStyleMaskBorderless
                                                        backing:NSBackingStoreBuffered
                                                          defer:NO];
            w.backgroundColor = [NSColor blackColor];
            w.opaque = YES;
            w.hasShadow = NO;
            w.ignoresMouseEvents = YES;
            w.level = NSScreenSaverWindowLevel;
            w.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
            // Exclude privacy curtain from ScreenCaptureKit so remote viewers still see the real desktop.
            w.sharingType = NSWindowSharingNone;
            [w orderFrontRegardless];
            [gPrivacyWindows addObject:w];
        }
    });
}

static void panehop_darwin_lock_screen(void) {
    void *handle = dlopen("/System/Library/PrivateFrameworks/login.framework/Versions/Current/login", RTLD_LAZY);
    if (handle != NULL) {
        typedef void (*SACLockFn)(void);
        SACLockFn fn = (SACLockFn)dlsym(handle, "SACLockScreenImmediate");
        if (fn != NULL) {
            fn();
            dlclose(handle);
            return;
        }
        dlclose(handle);
    }
}
*/
import "C"

import (
	"os/exec"
	"sync"
)

var (
	awakeMu  sync.Mutex
	awakeCmd *exec.Cmd
)

func platformSetKeepAwake(enabled bool) {
	awakeMu.Lock()
	defer awakeMu.Unlock()
	if enabled {
		if awakeCmd != nil {
			return
		}
		cmd := exec.Command("caffeinate", "-di")
		if err := cmd.Start(); err == nil {
			awakeCmd = cmd
		}
	} else {
		if awakeCmd != nil && awakeCmd.Process != nil {
			_ = awakeCmd.Process.Kill()
			_ = awakeCmd.Wait()
		}
		awakeCmd = nil
	}
}

func platformSetPrivacyScreen(enabled bool) {
	if enabled {
		C.panehop_darwin_set_privacy(1)
	} else {
		C.panehop_darwin_set_privacy(0)
	}
}

func platformLockScreen() {
	C.panehop_darwin_lock_screen()
}

func platformSleepDisplay() {
	_ = exec.Command("pmset", "displaysleepnow").Start()
}
