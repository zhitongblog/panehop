//go:build darwin

#import <Cocoa/Cocoa.h>

extern void goPaneHopTrayShow(void);
extern void goPaneHopTrayQuit(void);

@interface PaneHopStatusBarDelegate : NSObject
- (void)onShow:(id)sender;
- (void)onQuit:(id)sender;
@end

@implementation PaneHopStatusBarDelegate
- (void)onShow:(id)sender {
    (void)sender;
    goPaneHopTrayShow();
}
- (void)onQuit:(id)sender {
    (void)sender;
    goPaneHopTrayQuit();
}
@end

static NSStatusItem *gStatusItem = nil;
static PaneHopStatusBarDelegate *gDelegate = nil;

void panehop_darwin_tray_start(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil) return;
        gDelegate = [[PaneHopStatusBarDelegate alloc] init];
        gStatusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
        if (gStatusItem.button != nil) {
            gStatusItem.button.title = @"PaneHop";
            gStatusItem.button.toolTip = @"PaneHop — 后台运行中";
        }
        NSMenu *menu = [[NSMenu alloc] init];
        NSMenuItem *showItem = [[NSMenuItem alloc] initWithTitle:@"打开 PaneHop" action:@selector(onShow:) keyEquivalent:@""];
        showItem.target = gDelegate;
        [menu addItem:showItem];
        [menu addItem:[NSMenuItem separatorItem]];
        NSMenuItem *quitItem = [[NSMenuItem alloc] initWithTitle:@"退出 PaneHop" action:@selector(onQuit:) keyEquivalent:@"q"];
        quitItem.target = gDelegate;
        [menu addItem:quitItem];
        gStatusItem.menu = menu;
    });
}

void panehop_darwin_tray_stop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (gStatusItem != nil) {
            [[NSStatusBar systemStatusBar] removeStatusItem:gStatusItem];
            gStatusItem = nil;
        }
        gDelegate = nil;
    });
}
