//go:build darwin

package desktop

// ChooseOnMainThread chooses item i of m in the application's menu bar, as
// a person chooses it: on the main thread, through the item's own action.
// It returns at once. It needs a running application.
func ChooseOnMainThread(m *MenuBar, i int) {
	nativeChoose(m.tags[i])
}

// MainThreadChoice reports how far the last [ChooseOnMainThread] got: done
// is true when the item's action returned on the main thread, and state
// names the state.
func MainThreadChoice() (done bool, state string) {
	switch nativeChoice() {
	case choiceQueued:
		return false, "the main thread has not taken the choice"
	case choiceRunning:
		return false, "the item's action runs on the main thread and has not returned"
	case choiceDone:
		return true, "the item's action returned on the main thread"
	case choiceNoItem:
		return false, "the application's menu bar holds no such item"
	}
	return false, "nothing was chosen"
}
