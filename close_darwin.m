//go:build darwin

// Gio raises its destroy event from its view's dealloc alone. On macOS 26
// the window object survives its own close from about 200 ms after its first
// frame, so its content view lives and the run stays in its event loop with
// no window on screen. The close gives the window a content view of its own:
// that drops the reference, and the run ends with the destroy event. At a quit
// AppKit can hold the view too, and then the run ends when the view has left.

#import <AppKit/AppKit.h>

#include <stdlib.h>
#include <string.h>

#include "close_darwin.h"

// Weak, so a window that is deallocated leaves the table by itself. Main thread only.
static NSHashTable<NSWindow *> *vgio_window_ending = nil;

// Main thread only. A turn later, because AppKit finishes a close with the
// view hierarchy it started with.
static void vgio_window_release_view(NSWindow *w) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if ([w contentView] == nil) {
			return;
		}
		[w setContentView:[[NSView alloc] initWithFrame:NSZeroRect]];
	});
}

void vgio_window_close(uintptr_t viewRef) {
	// The block holds the view until it runs, so the view outlives the hop.
	NSView *view = (__bridge NSView *)(void *)viewRef;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = [view window];
		if (w == nil) {
			return;
		}
		// AppKit releases a window at each close, so a window that is closed
		// already must not close again. The windows of a hidden application
		// are not visible either, and for both the view alone ends the run.
		if ([w isVisible] || [w isMiniaturized]) {
			[w close];
		}
		vgio_window_release_view(w);
	});
}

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
			vgio_window_release_view(closing);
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
