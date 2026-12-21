package desktop

import "testing"

// The value itself is the machine's own and cannot be asserted.
func TestScrollBarsAnswersAKnownSetting(t *testing.T) {
	switch got := ScrollBars(); got {
	case ScrollBarsAutomatic, ScrollBarsWhenScrolling, ScrollBarsAlways:
	default:
		t.Fatalf("ScrollBars() = %d, want one of the three settings", int(got))
	}
}

// The darwin reader matches the preference against the platform's own
// spelling of the names.
func TestScrollBarSettingNames(t *testing.T) {
	for _, c := range []struct {
		setting ScrollBarSetting
		want    string
	}{
		{ScrollBarsAutomatic, "Automatic"},
		{ScrollBarsWhenScrolling, "WhenScrolling"},
		{ScrollBarsAlways, "Always"},
	} {
		if got := c.setting.String(); got != c.want {
			t.Errorf("%d.String() = %q, want %q", int(c.setting), got, c.want)
		}
	}
}
