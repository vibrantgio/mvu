//go:build darwin

#import <AppKit/AppKit.h>
#include <stdatomic.h>
#include <stdbool.h>

#include "chrome_darwin.h"

static const NSWindowButton vgio_desktop_buttons[] = {
	NSWindowCloseButton,
	NSWindowMiniaturizeButton,
	NSWindowZoomButton,
};

// It is a measurement and no state: a new measurement replaces it. AppKit
// lets only the main thread read the geometry, and layout reads the value on
// the window's goroutine while the main thread waits in Gio's frame handoff,
// where a dispatch_sync would deadlock. The atomic is the handoff between
// the two threads.
static _Atomic double vgio_desktop_inset = 0;

// Cached and read on the same terms as vgio_desktop_inset.
static _Atomic double vgio_desktop_leading = 0;

// 0 asks for the system's own placement. Written from any thread, read on
// the main thread by the re-assertion.
static _Atomic double vgio_desktop_center = 0;

// 0 asks for the system's own x. Written from any thread, read on the main
// thread by the re-assertion.
static _Atomic double vgio_desktop_lead = 0;

// Main thread only. It exists so that dropping a request restores the
// system placement exactly once, and so that nothing is touched for a window
// that never asked.
static bool vgio_desktop_placed = false;

// The x positions have no formula: they are AppKit's to choose. So the
// first horizontal move records them, and both the move and the restore are
// stated against that record. Main thread only.
static bool vgio_desktop_moved_x = false;
static double vgio_desktop_home_x[3];
static double vgio_desktop_home_lead = 0;

// AppKit lets only the main thread move the buttons and measure the insets.
// AppKit re-lays the title-bar container on every size change, which undoes
// a placement, and Gio's configuration notification does not fire for a
// user drag of the window's corner. Gio's destroy event is otherwise
// unreachable; vgio_desktop_release_view says why.
static id vgio_desktop_resize_token = nil;
static id vgio_desktop_close_token = nil;
static __weak NSWindow *vgio_desktop_observed = nil;

// The full-size-content treatment keeps NSWindowStyleMaskTitled on macOS,
// so the treated window is still found by this test.
static NSWindow *vgio_desktop_window(void) {
	for (NSWindow *w in [NSApp windows]) {
		if ([w styleMask] & NSWindowStyleMaskTitled) {
			return w;
		}
	}
	return nil;
}

static void vgio_desktop_reassert_main(void);

// Gio raises its destroy event from its view's dealloc alone, and the
// window object survives its own close and holds the view. Measured on
// macOS 26: a window closed within the first ~100 ms of its first frame is
// deallocated by its own close, and from ~200 ms on the closed window still
// holds the view a second later, so the run stays in its event loop with no
// window on screen. It runs a turn after the notification, because the
// notification is sent before the close and AppKit finishes that with the
// view hierarchy it started with.
static void vgio_desktop_release_view(NSWindow *w) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if ([w contentView] == nil) {
			return;
		}
		[w setContentView:[[NSView alloc] initWithFrame:NSZeroRect]];
	});
}

// The subscription is its own step rather than part of the re-assertion: a
// close asked for from the loop must subscribe without re-showing buttons
// the caller never asked to see.
static void vgio_desktop_observe(NSWindow *w) {
	if (vgio_desktop_observed == w) {
		return;
	}
	NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
	if (vgio_desktop_resize_token != nil) {
		[center removeObserver:vgio_desktop_resize_token];
		vgio_desktop_resize_token = nil;
	}
	if (vgio_desktop_close_token != nil) {
		[center removeObserver:vgio_desktop_close_token];
		vgio_desktop_close_token = nil;
	}
	vgio_desktop_resize_token = [center
		addObserverForName:NSWindowDidResizeNotification
		            object:w
		             queue:[NSOperationQueue mainQueue]
		        usingBlock:^(NSNotification *n) {
			vgio_desktop_reassert_main();
		}];
	vgio_desktop_close_token = [center
		addObserverForName:NSWindowWillCloseNotification
		            object:w
		             queue:[NSOperationQueue mainQueue]
		        usingBlock:^(NSNotification *n) {
			vgio_desktop_release_view((NSWindow *)[n object]);
		}];
	vgio_desktop_observed = w;
	// The recorded x positions belong to a window that is gone.
	vgio_desktop_moved_x = false;
}

// The placement is absolute, never incremental: applying it twice lands on
// the same geometry, and dropping the request restores what AppKit itself
// would have drawn. The superview and its container grow downwards because
// a view only hit-tests points inside its own bounds: a button below its
// container's edge would still draw and would no longer be clickable. The
// container's own views are transparent here and decline the hit, and the
// content layout rect does not change.
static bool vgio_desktop_place_main(NSWindow *w, double strip) {
	double center = atomic_load(&vgio_desktop_center);
	double lead = atomic_load(&vgio_desktop_lead);
	if (center <= 0 && lead <= 0 && !vgio_desktop_placed && !vgio_desktop_moved_x) {
		return false;
	}
	NSView *close = [w standardWindowButton:NSWindowCloseButton];
	if (close == nil || strip <= 0) {
		return false;
	}
	NSView *bar = [close superview];
	NSView *container = [bar superview];
	double button = NSHeight([close frame]);
	if (bar == nil || container == nil || button <= 0) {
		return false;
	}

	double top = (strip - button) / 2;
	if (center > 0) {
		top = center - button / 2;
		if (top < 0) {
			top = 0;
		}
	}
	double height = strip;
	if (top + button > height) {
		height = top + button;
	}

	NSRect c = [container frame];
	c.size.height = height;
	c.origin.y = NSHeight([w frame]) - height;
	[container setFrame:c];
	NSRect b = [bar frame];
	b.origin.y = 0;
	b.size.height = height;
	[bar setFrame:b];

	// The buttons stand untouched on x until a move happens, so the record is
	// the system's own geometry. The title-bar views span the window's whole
	// width, so no sideways growth is needed to keep the buttons hit-testing.
	if (lead > 0 && !vgio_desktop_moved_x) {
		bool have = false;
		for (size_t i = 0; i < sizeof(vgio_desktop_buttons) / sizeof(vgio_desktop_buttons[0]); i++) {
			NSView *v = [w standardWindowButton:vgio_desktop_buttons[i]];
			if (v == nil) {
				continue;
			}
			vgio_desktop_home_x[i] = [v frame].origin.x;
			double minx = NSMinX([v convertRect:[v bounds] toView:nil]);
			if (!have || minx < vgio_desktop_home_lead) {
				vgio_desktop_home_lead = minx;
				have = true;
			}
		}
	}

	for (size_t i = 0; i < sizeof(vgio_desktop_buttons) / sizeof(vgio_desktop_buttons[0]); i++) {
		NSView *v = [w standardWindowButton:vgio_desktop_buttons[i]];
		if (v == nil) {
			continue;
		}
		NSRect f = [v frame];
		// The superview's y grows upwards from its own bottom edge, and its
		// top edge is pinned to the window's.
		f.origin.y = height - top - NSHeight(f);
		// A translation-only view hierarchy keeps a difference of window-frame x
		// positions equal to a superview-space delta.
		if (lead > 0) {
			f.origin.x = vgio_desktop_home_x[i] + (lead - vgio_desktop_home_lead);
		} else if (vgio_desktop_moved_x) {
			f.origin.x = vgio_desktop_home_x[i];
		}
		[v setFrame:f];
	}
	vgio_desktop_moved_x = lead > 0;
	// Only the vertical request takes the row: TopInset answers who owns the
	// strip, and a horizontal move leaves the buttons on the system's own
	// line inside a strip that is still the system's.
	vgio_desktop_placed = center > 0;
	return vgio_desktop_placed;
}

// Runs on the main thread only.
static void vgio_desktop_reassert_main(void) {
	NSWindow *w = vgio_desktop_window();
	if (w == nil) {
		return;
	}
	vgio_desktop_observe(w);
	[[w standardWindowButton:NSWindowCloseButton] setHidden:NO];
	[[w standardWindowButton:NSWindowMiniaturizeButton] setHidden:NO];
	[[w standardWindowButton:NSWindowZoomButton] setHidden:NO];

	// Moving views inside the title bar does not change what the window calls
	// its content layout rect.
	double strip = NSHeight([w frame]) - NSHeight([w contentLayoutRect]);
	bool placed = vgio_desktop_place_main(w, strip);

	// With the buttons placed by a caller, the row is the caller's and there
	// is nothing above its content left to pad for.
	double inset = placed ? 0 : strip;

	// The buttons' frames are in the title-bar view's space, not the content
	// view's. Under the full-size-content treatment the content layout rect's
	// origin is zero; the subtraction keeps the value correct if the window
	// ever stops spanning its frame.
	double leading = 0;
	for (size_t i = 0; i < sizeof(vgio_desktop_buttons) / sizeof(vgio_desktop_buttons[0]); i++) {
		NSView *b = [w standardWindowButton:vgio_desktop_buttons[i]];
		if (b == nil) {
			continue;
		}
		double edge = NSMaxX([b convertRect:[b bounds] toView:nil]);
		if (edge > leading) {
			leading = edge;
		}
	}
	if (leading > 0) {
		leading -= NSMinX([w contentLayoutRect]);
	}
	if (leading < 0) {
		leading = 0;
	}

	double prevLeading = atomic_exchange(&vgio_desktop_leading, leading);
	double prev = atomic_exchange(&vgio_desktop_inset, inset);
	if (prev != inset || prevLeading != leading) {
		// The frame that triggered this re-assertion laid out with the old
		// inset, so the window must draw again to read the new one. Gio's
		// Invalidate takes the window's lock, and on the main thread that lock
		// can deadlock.
		[[w contentView] setNeedsDisplay:YES];
	}
}

void vgio_desktop_reassert(void) {
	if (NSApp == nil) {
		// No NSApplication: a test binary, or a notification fired before
		// app.Main. Dispatching to a main queue nobody drains would wedge the
		// caller.
		return;
	}
	if ([NSThread isMainThread]) {
		vgio_desktop_reassert_main();
		return;
	}
	dispatch_async(dispatch_get_main_queue(), ^{
		vgio_desktop_reassert_main();
	});
}

// Runs on the main thread only.
static void vgio_desktop_close_main(void) {
	NSWindow *w = vgio_desktop_window();
	if (w == nil) {
		return;
	}
	// The subscription comes before the close, so the notification this close
	// sends is the one that reaches vgio_desktop_release_view.
	vgio_desktop_observe(w);
	[w close];
}

void vgio_desktop_close(void) {
	if (NSApp == nil) {
		return;
	}
	if ([NSThread isMainThread]) {
		vgio_desktop_close_main();
		return;
	}
	dispatch_async(dispatch_get_main_queue(), ^{
		vgio_desktop_close_main();
	});
}

void vgio_desktop_place_buttons(double leading, double center) {
	atomic_store(&vgio_desktop_lead, leading);
	atomic_store(&vgio_desktop_center, center);
	// Asking for a re-assertion applies the request at once without a second
	// code path that could drift from the first.
	vgio_desktop_reassert();
}

double vgio_desktop_top_inset(void) {
	return atomic_load(&vgio_desktop_inset);
}

double vgio_desktop_leading_inset(void) {
	return atomic_load(&vgio_desktop_leading);
}
