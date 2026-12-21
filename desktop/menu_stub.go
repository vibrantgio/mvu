//go:build !darwin

package desktop

// Linux and Windows put their menus inside the window, which is the
// application's own layout rather than this package's. The chords an
// application declares in the window itself carry the actions there.

func (m *MenuBar) install() {}

func (m *MenuBar) show(tag int, title string, disabled bool) {}

func (m *MenuBar) showItems(parent int, items []MenuItem, tags []int) {}
