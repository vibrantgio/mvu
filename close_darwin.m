//go:build darwin

// The close that ends a window's run.
//
// Gio raises its destroy event from its view's dealloc alone. The window
// holds the view as its content view, and on macOS 26 the window object
// survives its own close from about 200 ms after its first frame. The view
// then lives, and the run stays in its event loop with no window on screen.
// Here the window's close hands the window a content view of its own. That
// drops the reference, the view is deallocated, and the run ends with the
// destroy event.

#import <AppKit/AppKit.h>

#include <stdlib.h>
#include <string.h>

#include "close_darwin.h"

// The windows whose close ends their run. Weak, so a window that is
// deallocated leaves the table by itself. Main thread only.
static NSHashTable<NSWindow *> *vgio_window_ending = nil;

void vgio_window_end_on_close(uintptr_t viewRef) {
	// The block holds the view until it runs, so the view outlives the hop.
	NSView *view = (__bridge NSView *)(void *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = [view window];
		if (w == nil) {
			return;
		}
		if (vgio_window_ending == nil) {
			vgio_window_ending = [NSHashTable weakObjectsHashTable];
		}
		if ([vgio_window_ending containsObject:w]) {
			return;
		}
		[vgio_window_ending addObject:w];
		NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
		__block id token = nil;
		token = [center addObserverForName:NSWindowWillCloseNotification
		                            object:w
		                             queue:[NSOperationQueue mainQueue]
		                        usingBlock:^(NSNotification *n) {
			[[NSNotificationCenter defaultCenter] removeObserver:token];
			token = nil;
			NSWindow *closing = (NSWindow *)[n object];
			[vgio_window_ending removeObject:closing];
			// A turn later: AppKit sends the notification before the close,
			// and finishes the close with the view hierarchy it started with.
			dispatch_async(dispatch_get_main_queue(), ^{
				if ([closing contentView] == nil) {
					return;
				}
				[closing setContentView:[[NSView alloc] initWithFrame:NSZeroRect]];
			});
		}];
	});
}

char *vgio_window_test_front(void) {
	__block char *title = NULL;
	dispatch_sync(dispatch_get_main_queue(), ^{
		for (NSWindow *w in [NSApp orderedWindows]) {
			if ([w isVisible]) {
				title = strdup([[w title] UTF8String]);
				return;
			}
		}
	});
	return title;
}

void vgio_window_test_close(const char *title) {
	NSString *want = @(title);
	dispatch_sync(dispatch_get_main_queue(), ^{
		for (NSWindow *w in [NSApp windows]) {
			if ([w isVisible] && [[w title] isEqualToString:want]) {
				[w close];
				return;
			}
		}
	});
}
