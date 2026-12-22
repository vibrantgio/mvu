#ifndef VGIO_MVU_DESKTOP_QUITSOURCE_DARWIN_H
#define VGIO_MVU_DESKTOP_QUITSOURCE_DARWIN_H

#include <stdint.h>

int vgio_quitsource_quit(int pid);

// Any thread except the main thread.
int vgio_quitsource_press_quit(void);

void vgio_quitsource_hold_view(uintptr_t view);

#endif
