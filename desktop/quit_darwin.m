//go:build darwin

#import <AppKit/AppKit.h>
#import <objc/runtime.h>

#include "quit_darwin.h"

// It answers 1 when no window's run is open. Otherwise it answers 0, and
// vgio_quit_reply follows when each run has ended.
extern int vgioQuitAsked(void);

// AppKit can ask again while it waits, and one reply ends the application.
// Main thread only.
static BOOL vgio_quit_waiting = NO;

// Measured on macOS 26: while AppKit waits for the reply, the main queue still
// runs and Gio's windows still close, draw and send their events. But AppKit
// waits inside the event that asked for the quit. At Cmd-Q, and at Quit from
// the application menu, the key window's view is not freed before the handling
// of that event returns. So Gio's destroy event does not come during the wait,
// and a run must not need it. The other
// answer, NSTerminateCancel, stops a log-out, and Apple's documentation gives
// an application that asks to wait two minutes to reply at a log-out.
static NSApplicationTerminateReply vgio_quit_should_terminate(id self, SEL _cmd,
                                                              NSApplication *sender) {
	if (vgio_quit_waiting) {
		return NSTerminateLater;
	}
	if (vgioQuitAsked()) {
		return NSTerminateNow;
	}
	vgio_quit_waiting = YES;
	return NSTerminateLater;
}

void vgio_quit_install(void) {
	Class cls = objc_getClass("GioAppDelegate");
	if (cls == Nil) {
		NSLog(@"mvu/desktop: Gio has no GioAppDelegate; a quit does not close the windows");
		return;
	}
	SEL sel = @selector(applicationShouldTerminate:);
	// class_addMethod refuses when the class has the method itself, and then
	// Gio stays in charge.
	if (!class_addMethod(cls, sel, (IMP)vgio_quit_should_terminate, "Q@:@")) {
		NSLog(@"mvu/desktop: %s defines %s itself; leaving it untouched",
		      class_getName(cls), sel_getName(sel));
	}
}

void vgio_quit_reply(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp replyToApplicationShouldTerminate:YES];
	});
}
