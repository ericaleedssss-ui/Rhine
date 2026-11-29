package app

import "github.com/egoist/mygo"

// Windows starts in a normal window. A saved maximized state can otherwise
// restore its old normal bounds when the user double-clicks the title bar.
func setMainWindowedStart(opts *mygo.WindowOptions, work mygo.Rectangle) {
	const desktopMargin = 48 // leave room around the centered window, in DIP
	opts.StateKey = ""
	opts.Maximized = false
	opts.FullScreen = false
	opts.Width, opts.Height = 1580, 850
	if work.Width > desktopMargin {
		opts.Width = min(opts.Width, work.Width-desktopMargin)
		opts.MinWidth = min(opts.MinWidth, opts.Width)
	}
	if work.Height > desktopMargin {
		opts.Height = min(opts.Height, work.Height-desktopMargin)
		opts.MinHeight = min(opts.MinHeight, opts.Height)
	}
}
