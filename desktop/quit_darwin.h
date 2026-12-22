#ifndef VGIO_MVU_DESKTOP_QUIT_DARWIN_H
#define VGIO_MVU_DESKTOP_QUIT_DARWIN_H

// Any thread, before the application asks its delegate for the first time.
void vgio_quit_install(void);

// Any thread. Call it once for each vgioQuitAsked that answered 0.
void vgio_quit_reply(void);

#endif
