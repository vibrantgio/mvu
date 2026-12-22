// AppKit points equal Gio dp, so no scale conversion crosses this boundary.
// AppKit measures a window's origin upwards from the bottom of the primary
// screen; every frame here measures from its top-left, y downwards, as
// mvu.Frame and Quartz do.

#ifndef VGIO_MVU_FRAME_DARWIN_H
#define VGIO_MVU_FRAME_DARWIN_H

#include <stdint.h>

typedef struct {
	double x;
	double y;
	double width;
	double height;
} VgioFrame;

#define VGIO_FRAME_SCREENS 16

typedef struct {
	VgioFrame window;
	double titleBar;
	// The part of each screen that the menu bar and the Dock leave.
	VgioFrame screens[VGIO_FRAME_SCREENS];
	int count;
	// The same part of the screen of the application's main window.
	VgioFrame home;
} VgioPlacing;

// Any thread, before Gio gives the window its delegate.
extern void vgio_frame_install_zoom(void);

// Quartz Display Services rather than AppKit, so that it may be called from
// any thread before the event loop exists.
extern int vgio_frame_displays(VgioFrame *out, int max);

// The functions below run on the main thread only, and do nothing on another
// thread. view is the NSView of a view event. A view that is freed is no
// error: each function does nothing when the view is no window's content.

extern void vgio_frame_set(uintptr_t view, double x, double y, double width, double height);

// Its reports carry watch. A second call for one window replaces its watch.
extern void vgio_frame_observe(uintptr_t view, uintptr_t watch);

// It answers 0 when the view is in no window or no screen is attached.
extern int vgio_frame_placing(uintptr_t view, VgioPlacing *out);

extern void vgio_frame_move(uintptr_t view, double x, double y);

// The view must be valid: its window does not hold it as its content yet.
extern void vgio_frame_hide(uintptr_t view);

extern void vgio_frame_show(uintptr_t view);

// Test only.
extern int vgio_frame_test_seen(uintptr_t view);

#endif
