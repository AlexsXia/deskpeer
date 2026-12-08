//go:build darwin && cgo

#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>
#include <dispatch/dispatch.h>
#include <stdint.h>

extern void deskpeerOnDarwinRelMouseDelta(uintptr_t token, double dx, double dy);
extern void deskpeerOnDarwinRelMouseAutoUnlock(uintptr_t token);

@interface DeskPeerRelMouseState : NSObject
@property (nonatomic, assign) uintptr_t token;
@property (nonatomic, weak) NSWindow *window;
@property (nonatomic, strong) id eventMonitor;
@property (nonatomic, strong) id resignObserver;
@property (nonatomic, assign) BOOL cursorHidden;
@property (nonatomic, assign) BOOL stopped;
@end

@implementation DeskPeerRelMouseState
@end

static void deskpeer_warp_window_center(NSWindow *win) {
	if (!win) return;
	NSRect frame = [win frame];
	NSArray<NSScreen *> *screens = [NSScreen screens];
	if (screens.count == 0) return;
	CGFloat primaryH = screens[0].frame.size.height;
	CGFloat cx = frame.origin.x + frame.size.width * 0.5;
	CGFloat cy = primaryH - (frame.origin.y + frame.size.height * 0.5);
	CGWarpMouseCursorPosition(CGPointMake(cx, cy));
}

void *deskpeer_relmouse_start(uintptr_t nativeHandle, uintptr_t token) {
	if (nativeHandle == 0 || token == 0) return NULL;
	__block DeskPeerRelMouseState *state = nil;
	void (^startBlock)(void) = ^{
		@autoreleasepool {
			id rawObj = (__bridge id)(void *)nativeHandle;
			NSWindow *win = nil;
			if ([rawObj isKindOfClass:[NSWindow class]]) {
				win = (NSWindow *)rawObj;
			} else if ([rawObj isKindOfClass:[NSView class]]) {
				win = [(NSView *)rawObj window];
			}
			if (!win) return;

			DeskPeerRelMouseState *st = [[DeskPeerRelMouseState alloc] init];
			st.token = token;
			st.window = win;

			deskpeer_warp_window_center(win);
			CGAssociateMouseAndMouseCursorPosition(false);
			[NSCursor hide];
			st.cursorHidden = YES;

			NSEventMask mask = NSEventMaskMouseMoved |
				NSEventMaskLeftMouseDragged |
				NSEventMaskRightMouseDragged |
				NSEventMaskOtherMouseDragged;
			st.eventMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:mask handler:^NSEvent *(NSEvent *ev) {
				if (st.stopped) return ev;
				if (!st.window || ![st.window isKeyWindow]) return ev;
				double dx = [ev deltaX];
				double dy = [ev deltaY];
				if (dx != 0.0 || dy != 0.0) {
					deskpeerOnDarwinRelMouseDelta(st.token, dx, dy);
				}
				return ev;
			}];

			st.resignObserver = [[NSNotificationCenter defaultCenter]
				addObserverForName:NSWindowDidResignKeyNotification
				object:win
				queue:[NSOperationQueue mainQueue]
				usingBlock:^(__unused NSNotification *note) {
					if (!st.stopped) {
						deskpeerOnDarwinRelMouseAutoUnlock(st.token);
					}
				}];
			state = st;
		}
	};

	if ([NSThread isMainThread]) {
		startBlock();
	} else {
		dispatch_sync(dispatch_get_main_queue(), startBlock);
	}
	if (!state) return NULL;
	return (__bridge_retained void *)state;
}

void deskpeer_relmouse_stop(void *handle) {
	if (!handle) return;
	DeskPeerRelMouseState *st = (__bridge_transfer DeskPeerRelMouseState *)handle;
	void (^stopBlock)(void) = ^{
		@autoreleasepool {
			st.stopped = YES;
			if (st.eventMonitor) {
				[NSEvent removeMonitor:st.eventMonitor];
				st.eventMonitor = nil;
			}
			if (st.resignObserver) {
				[[NSNotificationCenter defaultCenter] removeObserver:st.resignObserver];
				st.resignObserver = nil;
			}
			CGAssociateMouseAndMouseCursorPosition(true);
			if (st.cursorHidden) {
				[NSCursor unhide];
				st.cursorHidden = NO;
			}
		}
	};
	if ([NSThread isMainThread]) {
		stopBlock();
	} else {
		dispatch_async(dispatch_get_main_queue(), stopBlock);
	}
}
