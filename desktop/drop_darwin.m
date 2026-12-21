//go:build darwin

// A promised file exists only once the destination asks the promise
// receiver to write it, so the drop callback starts the receiving and
// returns, and the promise readers run later on the queue below.

#import <AppKit/AppKit.h>
#import <objc/runtime.h>

#include "drop_darwin.h"

// kind is the Go dragKind ordinal: 0 enter, 1 move, 2 exit.
extern void vgioDropUpdate(uintptr_t view, int kind, double x, double y,
                           double viewHeight, double scale);
extern void vgioDropPaths(uintptr_t view, const char *paths, int length, int count,
                          double x, double y, double viewHeight, double scale);
// vgioDropPromiseFile takes path set and failure NULL when the file was
// written, path NULL and failure set when it was not.
extern uint64_t vgioDropPromiseBegin(uintptr_t view, const char *paths, int length,
                                     int count, int promised, double x, double y,
                                     double viewHeight, double scale);
extern void vgioDropPromiseFile(uint64_t drop, const char *path, const char *failure);

// The same integer Gio published in its view event, which the Go side keys
// its routing on.
static uintptr_t vgio_drop_handle(id view) {
	return (uintptr_t)(__bridge void *)view;
}

static void vgio_drop_components(NSView *view, id<NSDraggingInfo> sender,
                                 double *x, double *y, double *height, double *scale) {
	NSPoint p = [view convertPoint:[sender draggingLocation] fromView:nil];
	*x = p.x;
	*y = p.y;
	*height = view.bounds.size.height;
	*scale = view.window ? view.window.backingScaleFactor : 1.0;
}

static BOOL vgio_drop_has_files(id<NSDraggingInfo> sender) {
	NSPasteboard *pb = [sender draggingPasteboard];
	if ([pb canReadObjectForClasses:@[ NSURL.class ]
	                        options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}]) {
		return YES;
	}
	return [pb canReadObjectForClasses:@[ NSFilePromiseReceiver.class ] options:@{}];
}

// It runs one reader at a time, so the files of a drop arrive one by one
// however many receivers are writing them.
static NSOperationQueue *vgio_drop_queue(void) {
	static NSOperationQueue *queue;
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		queue = [[NSOperationQueue alloc] init];
		queue.name = @"mvu-desktop promised files";
		queue.maxConcurrentOperationCount = 1;
	});
	return queue;
}

// A receiver names its files up front only for a promise written the legacy
// way; a file-promise provider promises exactly one file. Measured on macOS
// 26: fileNames is nil for a provider-written promise both before and during
// receiving, so the count has to come from the shape, not from the receiver.
static int vgio_drop_promised(NSFilePromiseReceiver *receiver) {
	NSUInteger named = receiver.fileNames.count;
	return named > 0 ? (int)named : 1;
}

// A fresh subfolder per drop keeps two drops of the same file name apart.
// The package deletes nothing it creates here: only the application knows
// when it is done with the files.
static NSString *vgio_drop_destination(void) {
	NSString *root = [NSTemporaryDirectory() stringByAppendingPathComponent:@"mvu-desktop"];
	NSString *dir = [root stringByAppendingPathComponent:[[NSUUID UUID] UUIDString]];
	NSError *err = nil;
	if (![NSFileManager.defaultManager createDirectoryAtPath:dir
	                            withIntermediateDirectories:YES
	                                             attributes:nil
	                                                  error:&err]) {
		return nil;
	}
	return dir;
}

// The cursor answer is deliberately coarse: Copy whenever files are present,
// refined per zone by the messages. A drag carrying no files is refused with
// None, and no drop callback ever fires.
static NSDragOperation vgio_drop_entered(id self, SEL _cmd, id<NSDraggingInfo> sender) {
	if (!vgio_drop_has_files(sender)) {
		return NSDragOperationNone;
	}
	double x, y, h, s;
	vgio_drop_components((NSView *)self, sender, &x, &y, &h, &s);
	vgioDropUpdate(vgio_drop_handle(self), 0 /* dragEnter */, x, y, h, s);
	return NSDragOperationCopy;
}

static NSDragOperation vgio_drop_updated(id self, SEL _cmd, id<NSDraggingInfo> sender) {
	if (!vgio_drop_has_files(sender)) {
		return NSDragOperationNone;
	}
	double x, y, h, s;
	vgio_drop_components((NSView *)self, sender, &x, &y, &h, &s);
	vgioDropUpdate(vgio_drop_handle(self), 1 /* dragMove */, x, y, h, s);
	return NSDragOperationCopy;
}

static void vgio_drop_exited(id self, SEL _cmd, id<NSDraggingInfo> sender) {
	vgioDropUpdate(vgio_drop_handle(self), 2 /* dragExit */, 0, 0, 0, 1);
}

// YES means "the data was accepted", never "the application finished
// handling it"; for a promise it returns long before the file exists. The
// dragging info is only valid for the duration of the call, so the location
// is read here and the promise readers never touch the sender again.
static BOOL vgio_drop_perform(id self, SEL _cmd, id<NSDraggingInfo> sender) {
	NSPasteboard *pb = [sender draggingPasteboard];
	NSArray<NSURL *> *urls =
	    [pb readObjectsForClasses:@[ NSURL.class ]
	                      options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
	NSArray<NSFilePromiseReceiver *> *receivers =
	    [pb readObjectsForClasses:@[ NSFilePromiseReceiver.class ] options:@{}];
	if (urls.count == 0 && receivers.count == 0) {
		return NO;
	}

	double x, y, h, s;
	vgio_drop_components((NSView *)self, sender, &x, &y, &h, &s);

	NSMutableData *buf = [NSMutableData data];
	for (NSURL *u in urls) {
		const char *path = u.path.UTF8String;
		[buf appendBytes:path length:strlen(path) + 1]; // include the NUL
	}

	uintptr_t handle = vgio_drop_handle(self);
	if (receivers.count == 0) {
		vgioDropPaths(handle, buf.bytes, (int)buf.length, (int)urls.count, x, y, h, s);
		return YES;
	}

	NSString *dir = vgio_drop_destination();
	if (dir == nil) {
		if (urls.count > 0) {
			vgioDropPaths(handle, buf.bytes, (int)buf.length, (int)urls.count, x, y, h, s);
		}
		return YES;
	}

	int promised = 0;
	for (NSFilePromiseReceiver *r in receivers) {
		promised += vgio_drop_promised(r);
	}
	uint64_t drop = vgioDropPromiseBegin(handle, buf.bytes, (int)buf.length,
	                                     (int)urls.count, promised, x, y, h, s);
	NSURL *dest = [NSURL fileURLWithPath:dir isDirectory:YES];
	NSOperationQueue *queue = vgio_drop_queue();
	for (NSFilePromiseReceiver *r in receivers) {
		[r receivePromisedFilesAtDestination:dest
		                            options:@{}
		                     operationQueue:queue
		                             reader:^(NSURL *file, NSError *err) {
			if (err != nil) {
				vgioDropPromiseFile(drop, NULL,
				                    err.localizedDescription.UTF8String);
				return;
			}
			vgioDropPromiseFile(drop, file.path.UTF8String, NULL);
		}];
	}
	return YES;
}

// NSView inherits inert default drag selectors, so respondsToSelector-style
// checks answer YES for them and would veto the whole augmentation.
// Own-method detection is also exactly the condition under which
// class_addMethod refuses to act, so guard and contract agree.
static BOOL vgio_drop_owns_method(Class cls, SEL sel) {
	unsigned int n = 0;
	Method *ms = class_copyMethodList(cls, &n);
	BOOL found = NO;
	for (unsigned int i = 0; i < n; i++) {
		if (method_getName(ms[i]) == sel) {
			found = YES;
			break;
		}
	}
	free(ms);
	return found;
}

int vgio_drop_add_methods(uintptr_t view) {
	Class cls = object_getClass((__bridge id)(void *)view);
	int added = 0;
	SEL sels[4] = {
	    @selector(draggingEntered:),
	    @selector(draggingUpdated:),
	    @selector(draggingExited:),
	    @selector(performDragOperation:),
	};
	IMP imps[4] = {
	    (IMP)vgio_drop_entered,
	    (IMP)vgio_drop_updated,
	    (IMP)vgio_drop_exited,
	    (IMP)vgio_drop_perform,
	};
	const char *encs[4] = {"Q@:@", "Q@:@", "v@:@", "c@:@"};

	for (int i = 0; i < 4; i++) {
		if (vgio_drop_owns_method(cls, sels[i])) {
			// Upstream grew its own drag support; leave it in charge.
			NSLog(@"mvu/desktop: %s defines %s itself; leaving it untouched",
			      class_getName(cls), sel_getName(sels[i]));
		} else if (class_addMethod(cls, sels[i], imps[i], encs[i])) {
			added++;
		} else {
			NSLog(@"mvu/desktop: class_addMethod(%s) failed", sel_getName(sels[i]));
		}
	}
	return added;
}

void vgio_drop_register(uintptr_t view) {
	NSView *v = (__bridge NSView *)(void *)view;
	NSMutableArray<NSPasteboardType> *types =
	    [NSMutableArray arrayWithObject:NSPasteboardTypeFileURL];
	// A view that does not register the promise receiver's types is never
	// offered a promise drag at all.
	[types addObjectsFromArray:NSFilePromiseReceiver.readableDraggedTypes];
	[v registerForDraggedTypes:types];
}
