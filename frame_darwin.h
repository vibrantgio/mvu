// AppKit points equal Gio dp, so no scale conversion crosses this boundary.
// AppKit measures a window's origin upwards from the bottom of the primary
// screen; every frame here measures from its top-left, y downwards, as
// mvu.Frame and Quartz do.

#ifndef VGIO_MVU_FRAME_DARWIN_H
#define VGIO_MVU_FRAME_DARWIN_H

typedef struct {
	double x;
	double y;
	double width;
	double height;
} VgioFrame;

// Quartz Display Services rather than AppKit, so that it may be called from
// any thread before the event loop exists.
extern int vgio_frame_displays(VgioFrame *out, int max);

// Main thread only. A no-op while no application or no titled window exists.
extern void vgio_frame_set(double x, double y, double width, double height);

// Main thread only. A no-op while no application or no titled window exists.
// A call for a different window moves the watch: one watch exists at a time.
extern void vgio_frame_observe(void);

#endif
