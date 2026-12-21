package desktop

// The platform's "Show scroll bars" setting.
type ScrollBarSetting int

const (
	// It is the platform's own default.
	ScrollBarsAutomatic ScrollBarSetting = iota
	ScrollBarsWhenScrolling
	ScrollBarsAlways
)

func (s ScrollBarSetting) String() string {
	switch s {
	case ScrollBarsWhenScrolling:
		return "WhenScrolling"
	case ScrollBarsAlways:
		return "Always"
	default:
		return "Automatic"
	}
}

// Automatic is told from WhenScrolling by the input device rather than by the
// setting, which no Gio window can see. So both are drawn as the same fading
// overlay bar, and the two are kept apart here only because the platform
// keeps them apart.
func ScrollBars() ScrollBarSetting {
	return scrollBars()
}
