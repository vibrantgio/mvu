//go:build darwin

#import <AppKit/AppKit.h>
#import <objc/runtime.h>

#include "frame_darwin.h"

// Declared the way the other Objective-C in the organization declares its Go
// exports, rather than through the generated header.
extern void vgioFrameChanged(uintptr_t watch, double x, double y, double width, double height);

static NSWindow *vgio_frame_window(uintptr_t viewRef) {
	if (![NSThread isMainThread]) {
		return nil;
	}
	for (NSWindow *w in [NSApp windows]) {
		if ((__bridge void *)[w contentView] == (void *)viewRef) {
			return w;
		}
	}
	return nil;
}

// AppKit puts the primary screen's origin at zero, so its height is the top
// that both vertical conversions measure from.
static double vgio_frame_top(void) {
	NSScreen *primary = [[NSScreen screens] firstObject];
	if (primary == nil) {
		return 0;
	}
	return NSMaxY([primary frame]);
}

static VgioFrame vgio_frame_from(NSRect f) {
	return (VgioFrame){NSMinX(f), vgio_frame_top() - NSMaxY(f), NSWidth(f), NSHeight(f)};
}

int vgio_frame_displays(VgioFrame *out, int max) {
	if (out == NULL || max <= 0) {
		return 0;
	}
	uint32_t count = 0;
	CGDirectDisplayID ids[32];
	uint32_t room = (uint32_t)(max < 32 ? max : 32);
	if (CGGetActiveDisplayList(room, ids, &count) != kCGErrorSuccess) {
		return 0;
	}
	if (count > room) {
		count = room;
	}
	for (uint32_t i = 0; i < count; i++) {
		// Quartz states display bounds from the top-left of the main display, y
		// downwards, in points: no conversion.
		CGRect b = CGDisplayBounds(ids[i]);
		out[i].x = b.origin.x;
		out[i].y = b.origin.y;
		out[i].width = b.size.width;
		out[i].height = b.size.height;
	}
	return (int)count;
}

void vgio_frame_set(uintptr_t view, double x, double y, double width, double height) {
	NSWindow *w = vgio_frame_window(view);
	if (w == nil || width <= 0 || height <= 0) {
		return;
	}
	NSRect f = NSMakeRect(x, vgio_frame_top() - (y + height), width, height);
	// display:NO because the move happens while the window is already showing
	// its first frame; Gio redraws on the resize notification that follows.
	[w setFrame:f display:NO];
}

// AppKit drops the notifications of an observer that is freed, and the window
// owns its watch, so the watch ends with the window.
@interface VgioFrameWatch : NSObject
@property uintptr_t watch;
@end

@implementation VgioFrameWatch
- (void)changed:(NSNotification *)n {
	VgioFrame f = vgio_frame_from([(NSWindow *)[n object] frame]);
	vgioFrameChanged(self.watch, f.x, f.y, f.width, f.height);
}
@end

static const char vgio_frame_watch_key = 0;

void vgio_frame_observe(uintptr_t view, uintptr_t watch) {
	NSWindow *w = vgio_frame_window(view);
	if (w == nil) {
		return;
	}
	VgioFrameWatch *o = [[VgioFrameWatch alloc] init];
	o.watch = watch;
	// Both notifications: a drag of the title bar moves without resizing, a drag
	// of the bottom-right corner resizes without moving. Gio's own configuration
	// notification fires for neither.
	NSNotificationCenter *center = [NSNotificationCenter defaultCenter];
	[center addObserver:o selector:@selector(changed:) name:NSWindowDidMoveNotification object:w];
	[center addObserver:o selector:@selector(changed:) name:NSWindowDidResizeNotification object:w];
	objc_setAssociatedObject(w, &vgio_frame_watch_key, o, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	// The baseline, for which the Go side writes nothing.
	VgioFrame f = vgio_frame_from([w frame]);
	vgioFrameChanged(watch, f.x, f.y, f.width, f.height);
}

// An application makes its main window first, so the first titled window is
// the main one, as the chrome treatment also takes it.
static NSScreen *vgio_frame_home(NSWindow *except) {
	for (NSWindow *w in [NSApp windows]) {
		if (w != except && ([w styleMask] & NSWindowStyleMaskTitled) && [w screen] != nil) {
			return [w screen];
		}
	}
	return [NSScreen mainScreen];
}

int vgio_frame_placing(uintptr_t view, VgioPlacing *out) {
	NSWindow *w = vgio_frame_window(view);
	if (w == nil) {
		return 0;
	}
	NSScreen *home = vgio_frame_home(w);
	if (home == nil) {
		return 0;
	}
	out->window = vgio_frame_from([w frame]);
	out->titleBar = NSHeight([w frame]) - NSMaxY([w contentLayoutRect]);
	out->home = vgio_frame_from([home visibleFrame]);
	out->count = 0;
	for (NSScreen *s in [NSScreen screens]) {
		if (out->count == VGIO_FRAME_SCREENS) {
			break;
		}
		out->screens[out->count++] = vgio_frame_from([s visibleFrame]);
	}
	return 1;
}

void vgio_frame_move(uintptr_t view, double x, double y) {
	[vgio_frame_window(view) setFrameTopLeftPoint:NSMakePoint(x, vgio_frame_top() - y)];
}

// Measured on macOS 26: AppKit calls a window zoomed when its size is its
// largest size, and a zoom then moves the window up by 20 points. Gio zooms
// back each window that is zoomed when it applies an option, so a fixed window
// would move at each new size. The zoom button would move it too.
static BOOL vgio_frame_should_zoom(id self, SEL _cmd, NSWindow *w, NSRect to) {
	return !NSEqualSizes([w contentMinSize], [w contentMaxSize]);
}

// class_addMethod refuses when Gio's class has the method itself, and then
// Gio stays in charge. AppKit reads what a delegate answers when a window gets
// it, so the method must be there before.
void vgio_frame_install_zoom(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		SEL sel = @selector(windowShouldZoom:toFrame:);
		struct objc_method_description d = protocol_getMethodDescription(
			@protocol(NSWindowDelegate), sel, NO, YES);
		Class cls = objc_getClass("GioWindowDelegate");
		if (cls == Nil || d.types == NULL ||
		    !class_addMethod(cls, sel, (IMP)vgio_frame_should_zoom, d.types)) {
			NSLog(@"mvu: Gio's window delegate does not take the zoom rule; a fixed window can move");
		}
	});
}

// Transparent and not ordered out: Gio draws no frame for a window that is
// ordered out, and the window's size comes from its first frames.
void vgio_frame_hide(uintptr_t viewRef) {
	if ([NSThread isMainThread]) {
		[[(__bridge NSView *)(void *)viewRef window] setAlphaValue:0];
	}
}

void vgio_frame_show(uintptr_t view) {
	[vgio_frame_window(view) setAlphaValue:1];
}

int vgio_frame_test_seen(uintptr_t view) {
	NSWindow *w = vgio_frame_window(view);
	return [w isVisible] && [w alphaValue] == 1;
}
