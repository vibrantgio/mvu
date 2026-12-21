//go:build !darwin

package desktop

import "gioui.org/app"

func (d *DropTarget) handleViewEvent(app.ViewEvent) {}

func (d *DropTarget) release() {}
