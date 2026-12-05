// The C surface of the close that ends a window's run (close_darwin.m).

#ifndef VGIO_MVU_CLOSE_DARWIN_H
#define VGIO_MVU_CLOSE_DARWIN_H

#include <stdint.h>

// Makes the close of the window that holds view end the window's run. It
// never blocks: the work runs on the main thread a turn later. Any thread.
void vgio_window_end_on_close(uintptr_t view);

// The title of the application's frontmost window on screen, or NULL when
// no window is on screen. The caller frees it. Test only; main thread
// work, waited for from another thread.
char *vgio_window_test_front(void);

// Closes the window titled title, as its close button closes it. Test
// only; any thread except the main thread.
void vgio_window_test_close(const char *title);

#endif
