package app

func (a *app) installWindowMotion() {
	restoringMaximized := false
	a.win.OnRestore(func() {
		a.windowMotion.kind = 0
		// MyGo reports Restore and then Maximize for a minimized maximized window.
		restoringMaximized = a.win.IsMaximized()
	})
	a.win.OnMaximize(func() {
		if restoringMaximized {
			restoringMaximized = false
			return
		}
		a.startWindowMotion(windowExpand)
	})
	a.win.OnUnmaximize(func() { a.startWindowMotion(windowContract) })
	a.win.OnHide(func() { a.windowMotion.kind = 0 })
	a.win.OnMinimize(func() { a.windowMotion.kind = 0 })
}
