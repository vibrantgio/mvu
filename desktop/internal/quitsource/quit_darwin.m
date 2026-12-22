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
