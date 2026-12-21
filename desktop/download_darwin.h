// Both calls are Foundation rather than AppKit, so neither is made on the
// main queue, and a wait costs the window nothing.

#ifndef VGIO_MVU_DESKTOP_DOWNLOAD_DARWIN_H
#define VGIO_MVU_DESKTOP_DOWNLOAD_DARWIN_H

// Every string answered here is malloc'd and the caller frees it. An
// autoreleased buffer would be gone before Go has copied out of it.

#define VGIO_DOWNLOAD_UNKNOWN 0
#define VGIO_DOWNLOAD_NOT_DOWNLOADED 1
#define VGIO_DOWNLOAD_DOWNLOADED 2     // a copy is here; the cloud may hold a newer one
#define VGIO_DOWNLOAD_CURRENT 3        // the copy here is the newest there is

// NULL when the ask was taken. A path under no file provider and a path
// naming no item both refuse here, so the caller never waits for a download
// that was never going to happen.
extern char *vgio_download_start(const char *path);

// The URL is built afresh on every call. NSURL caches the resource values
// it has read, so a URL kept across polls answers the first poll's state
// for the rest of the download.
extern int vgio_download_state(const char *path, char **failure);

#endif
