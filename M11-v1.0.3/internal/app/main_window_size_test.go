package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// The Windows startup bounds must stay usable at high DPI without inheriting the old maximize/restore state.
func TestMainWindowedStart(t *testing.T) {
	for _, tt := range []struct {
		name                               string
		work                               mygo.Rectangle
		width, height, minWidth, minHeight int
	}{
		{"desktop", mygo.Rectangle{Width: 1920, Height: 1040}, 1580, 850, 880, 580},
		{"short desktop", mygo.Rectangle{Width: 1600, Height: 900}, 1552, 850, 880, 580},
		{"scaled screen", mygo.Rectangle{Width: 1120, Height: 650}, 1072, 602, 880, 580},
		{"small work area", mygo.Rectangle{Width: 850, Height: 570}, 802, 522, 802, 522},
		{"no screen info", mygo.Rectangle{}, 1580, 850, 880, 580},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := mygo.WindowOptions{StateKey: "main", Maximized: true, FullScreen: true, MinWidth: 880, MinHeight: 580}
			setMainWindowedStart(&opts, tt.work)
			if opts.StateKey != "" || opts.Maximized || opts.FullScreen {
				t.Fatalf("startup can still restore the old window state: %+v", opts)
			}
			if opts.Width != tt.width || opts.Height != tt.height || opts.MinWidth != tt.minWidth || opts.MinHeight != tt.minHeight {
				t.Fatalf("window is %dx%d with minimum %dx%d, want %dx%d with minimum %dx%d",
					opts.Width, opts.Height, opts.MinWidth, opts.MinHeight, tt.width, tt.height, tt.minWidth, tt.minHeight)
			}
		})
	}
}
