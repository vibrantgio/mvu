//go:build darwin

#import <AppKit/AppKit.h>

#include "quit_darwin.h"

int vgio_quitsource_quit(int pid) {
	@autoreleasepool {
		NSRunningApplication *app =
		    [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
		return [app terminate] ? 1 : 0;
	}
}

int vgio_quitsource_press_quit(void) {
	__block int pressed = 0;
	dispatch_sync(dispatch_get_main_queue(), ^{
		for (NSWindow *w in [NSApp orderedWindows]) {
			if (![w isVisible]) {
				continue;
			}
			NSEvent *e = [NSEvent keyEventWithType:NSEventTypeKeyDown
			                              location:NSZeroPoint
			                         modifierFlags:NSEventModifierFlagCommand
			                             timestamp:[[NSProcessInfo processInfo] systemUptime]
			                          windowNumber:[w windowNumber]
			                               context:nil
			                            characters:@"q"
			           charactersIgnoringModifiers:@"q"
			                             isARepeat:NO
			                               keyCode:12];
			[NSApp postEvent:e atStart:NO];
			pressed = 1;
			return;
		}
	});
	return pressed;
}

void vgio_quitsource_hold_view(uintptr_t view) {
	CFRetain((CFTypeRef)view);
}
