// The functions here are safe to call from any thread: the AppKit work is
// dispatched.

#ifndef VGIO_MVU_DESKTOP_MENU_DARWIN_H
#define VGIO_MVU_DESKTOP_MENU_DARWIN_H

// The bar itself is not touched until the next vgio_menu_apply, so reset,
// declare and apply replace the amendment in one step as far as the bar is
// concerned.
extern void vgio_menu_reset(void);

// The flags of a declared item.
enum {
	VGIO_MENU_DISABLED = 1,
	VGIO_MENU_CONTROL = 2,
	VGIO_MENU_SUBMENU = 4,
	VGIO_MENU_OPTION = 8,
};

// The strings are copied.
extern void vgio_menu_declare(const char *menu, const char *title, const char *key, int tag, int parent, int flags);

// vgio_menu_stage appends one item to the staged items, which the next
// vgio_menu_replace takes. The arguments are those of vgio_menu_declare.
extern void vgio_menu_stage(const char *title, const char *key, int tag, int flags);

// vgio_menu_replace makes the staged items the items of the submenu item
// with tag parent, in one step, and empties the stage. The bar shows them
// when AppKit next updates the submenu or searches it for a key
// equivalent, on the main thread.
extern void vgio_menu_replace(int parent);

// The bar reads them when AppKit validates the item, on the main thread, so
// this changes no menu item itself. The title is copied.
extern void vgio_menu_set(int tag, const char *title, int disabled);

// The caller frees the returned string. It gives NULL when the declaration
// holds no item with tag.
extern char *vgio_menu_lookup(int tag, int *disabled);

// It needs no application.
extern void vgio_menu_test_build(const char *menu);

// An arrow key carries its key code and the function and numeric pad flags,
// as a keyboard sends it. No action runs.
extern int vgio_menu_test_press(const char *chars, int shift, int control, int option);

// The caller frees the string. It gives NULL when the bar holds no such menu.
extern char *vgio_menu_test_shown(const char *submenu);

// The caller frees the string. It gives NULL when the menu holds no such
// item.
extern char *vgio_menu_test_key(const char *title);

// Asynchronous unless already on the main thread; a no-op while no
// application or no main menu exists.
extern void vgio_menu_apply(void);

// It returns at once. vgio_menu_test_choice gives how far the last choice
// got: 1 queued, 2 the action runs, 3 the action returned, 4 the bar holds no
// item with tag. Test only.
extern void vgio_menu_test_choose(int tag);
extern int vgio_menu_test_choice(void);

#endif
