package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Hovering the shell avatar opens its deferred popover without retaining an expired build element.
func TestShellAvatarHover(t *testing.T) {
	a := homeFixture(t)
	a.settings = defaultSettings()
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.shellHeader(c, 64, ui.Transparent) }, 1180, 780)
	tt.Frame()
	tt.Frame()
	r, ok := tt.Find("我的账号")
	if !ok {
		t.Fatal("avatar missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	for i := 0; i < 6 && !a.accountOpen; i++ {
		r, _ = tt.Find("我的账号")
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
	}
	if !a.accountOpen {
		t.Fatal("hover did not open account")
	}
	tt.Advance(time.Second)
	tt.Frame()
}
