#ifndef VGIO_MVU_CLOSE_DARWIN_H
#define VGIO_MVU_CLOSE_DARWIN_H

#include <stdint.h>

// Any thread. It never blocks: the work runs on the main thread a turn later.
void vgio_window_end_on_close(uintptr_t view);

// Any thread. It never blocks: the work runs on the main thread a turn later.
// The view leaves its window, and Gio reports that at once. Gio's destroy event
// can come much later: it waits until the platform frees the view.
void vgio_window_close(uintptr_t view);

// NULL when no window is on screen. The caller frees the result. Test only:
// the work runs on the main thread, waited for from another thread.
char *vgio_window_test_front(void);

// Test only; any thread except the main thread.
void vgio_window_test_close(const char *title);

#endif
