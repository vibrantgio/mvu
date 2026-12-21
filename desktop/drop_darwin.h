// Both functions are AppKit calls and run on the main thread only, reached
// through the window's Run.

#ifndef VGIO_MVU_DESKTOP_DROP_DARWIN_H
#define VGIO_MVU_DESKTOP_DROP_DARWIN_H

#include <stdint.h>

// Passing views as integers keeps Go's unsafe.Pointer rules out of the
// picture.

// Call it once per process: it is per-class and permanent.
extern int vgio_drop_add_methods(uintptr_t view);

extern void vgio_drop_register(uintptr_t view);

#endif
