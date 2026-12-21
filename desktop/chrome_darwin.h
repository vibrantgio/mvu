#ifndef VGIO_MVU_DESKTOP_CHROME_DARWIN_H
#define VGIO_MVU_DESKTOP_CHROME_DARWIN_H

// Asynchronous unless already on the main thread; a no-op while no
// application or no titled window exists.
extern void vgio_desktop_reassert(void);

// Asynchronous unless already on the main thread; a no-op while no
// application or no titled window exists. Safe to call from any thread.
extern void vgio_desktop_close(void);

// leading and center are AppKit points, in from the window frame's leading
// edge and below its top. Zero on either axis gives that axis back to
// AppKit's own placement. Safe to call from any thread.
extern void vgio_desktop_place_buttons(double leading, double center);

// AppKit points equal Gio dp. 0 before any measurement and while a placement
// from vgio_desktop_place_buttons is in force. Safe to call from any thread;
// it never dispatches.
extern double vgio_desktop_top_inset(void);

// AppKit points equal Gio dp. 0 before any measurement and where the window
// has no such buttons. Safe to call from any thread; it never dispatches.
extern double vgio_desktop_leading_inset(void);

#endif
