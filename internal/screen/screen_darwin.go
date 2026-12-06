//go:build darwin

package screen

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework CoreGraphics

#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#import <dlfcn.h>
#import <math.h>

static NSMutableArray<NSWindow *> *gPrivacyWindows = nil;
static CGDisplayModeRef gOriginalMode = NULL;
static CGDirectDisplayID gOriginalDisplay = 0;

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

typedef struct {
    int width;
    int height;
    double refresh;
    int hidpi;
} PaneHopDarwinMode;

static int panehop_darwin_match_resolution(int targetW, int targetH, int *outW, int *outH, int *outChanged) {
    *outW = 0;
    *outH = 0;
    *outChanged = 0;

    CGDirectDisplayID display = CGMainDisplayID();
    CGDisplayModeRef curMode = CGDisplayCopyDisplayMode(display);
    if (curMode == NULL) {
        return -1;
    }

    int curW = (int)CGDisplayModeGetWidth(curMode);
    int curH = (int)CGDisplayModeGetHeight(curMode);

    NSDictionary *opts = @{ (__bridge NSString *)kCGDisplayShowDuplicateLowResolutionModes: @YES };
    CFArrayRef modes = CGDisplayCopyAllDisplayModes(display, (__bridge CFDictionaryRef)opts);
    if (modes == NULL) {
        CGDisplayModeRelease(curMode);
        return -1;
    }

    double targetAspect = (double)targetW / (double)targetH;
    CGDisplayModeRef bestMode = NULL;
    double bestScore = INFINITY;

    CFIndex count = CFArrayGetCount(modes);
    for (CFIndex i = 0; i < count; i++) {
        CGDisplayModeRef m = (CGDisplayModeRef)CFArrayGetValueAtIndex(modes, i);
        if (!CGDisplayModeIsUsableForDesktopGUI(m)) {
            continue;
        }
        int w = (int)CGDisplayModeGetWidth(m);
        int h = (int)CGDisplayModeGetHeight(m);
        if (w < 800 || h < 600) {
            continue;
        }
        int pixelW = (int)CGDisplayModeGetPixelWidth(m);
        int hidpi = (pixelW > w) ? 1 : 0;
        double refresh = CGDisplayModeGetRefreshRate(m);

        double aspect = (double)w / (double)h;
        double aspectDiff = fabs(aspect - targetAspect);
        double wDiff = fabs((double)(w - targetW)) / (double)targetW;
        double hDiff = fabs((double)(h - targetH)) / (double)targetH;
        double score = aspectDiff * 6.0 + (wDiff + hDiff) / 2.0;

        if (hidpi) {
            score -= 0.005;
        }
        if (refresh >= 59.0 && refresh <= 61.0) {
            score -= 0.002;
        } else if (refresh > 0.0 && refresh < 50.0) {
            score += 0.05;
        }

        if (score < bestScore) {
            bestScore = score;
            bestMode = m;
        }
    }

    if (bestMode == NULL) {
        CFRelease(modes);
        CGDisplayModeRelease(curMode);
        return -1;
    }

    int chosenW = (int)CGDisplayModeGetWidth(bestMode);
    int chosenH = (int)CGDisplayModeGetHeight(bestMode);
    *outW = chosenW;
    *outH = chosenH;

    if (chosenW == curW && chosenH == curH) {
        CFRelease(modes);
        CGDisplayModeRelease(curMode);
        return 0;
    }

    if (gOriginalMode == NULL) {
        gOriginalMode = CGDisplayModeRetain(curMode);
        gOriginalDisplay = display;
    }

    CGError err = CGDisplaySetDisplayMode(display, bestMode, NULL);
    CFRelease(modes);
    CGDisplayModeRelease(curMode);
    if (err != kCGErrorSuccess) {
        return (int)err;
    }
    *outChanged = 1;
    return 0;
}

static int panehop_darwin_restore_resolution(int *outChanged) {
    *outChanged = 0;
    if (gOriginalMode == NULL) {
        return 0;
    }
    CGDirectDisplayID display = gOriginalDisplay ? gOriginalDisplay : CGMainDisplayID();
    CGError err = CGDisplaySetDisplayMode(display, gOriginalMode, NULL);
    CGDisplayModeRelease(gOriginalMode);
    gOriginalMode = NULL;
    gOriginalDisplay = 0;
    if (err != kCGErrorSuccess) {
        return (int)err;
    }
    *outChanged = 1;
    return 0;
}
*/
import "C"

import (
	"fmt"
	"os/exec"
	"sync"
)

var (
	awakeMu  sync.Mutex
	awakeCmd *exec.Cmd
	resMu    sync.Mutex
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

func platformMatchResolution(width, height int) (int, int, bool, error) {
	if width <= 0 || height <= 0 {
		return 0, 0, false, nil
	}
	resMu.Lock()
	defer resMu.Unlock()
	var outW, outH, outChanged C.int
	rc := C.panehop_darwin_match_resolution(C.int(width), C.int(height), &outW, &outH, &outChanged)
	if rc != 0 {
		return 0, 0, false, fmt.Errorf("CGDisplaySetDisplayMode failed (code %d)", int(rc))
	}
	return int(outW), int(outH), outChanged != 0, nil
}

func platformRestoreResolution() (bool, error) {
	resMu.Lock()
	defer resMu.Unlock()
	var outChanged C.int
	rc := C.panehop_darwin_restore_resolution(&outChanged)
	if rc != 0 {
		return false, fmt.Errorf("CGDisplaySetDisplayMode restore failed (code %d)", int(rc))
	}
	return outChanged != 0, nil
}
