package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Returning used to restore the full label at 1270ms; keep input protected through its elastic reveal.
func TestListeningReturnWaitsForLabelRelease(t *testing.T) {
	a := listeningFixture()
	a.settings.NpCalm = false
	s := &a.more.listening
	tt := ui.NewTester(func(c *ui.Context) {
		a.listeningSync(c, a.pl.Current())
		ui.Box(c).Absolute().Left(30).Top(30).Children(func() { a.listeningAction(c, a.pl.Current(), 4) })
		a.listeningFlightLayer(c)
	}, 500, 240)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("查看在听图谱"); err != nil {
		t.Fatal(err)
	}
	if !s.active || s.quiet {
		t.Fatal("normal entry did not open")
	}
	s.center = ui.Point{X: 350, Y: 150}
	a.closeListening(paneLyrics)
	tt.Advance(1280 * time.Millisecond)
	tt.Frame()
	if !s.active || !s.closing {
		t.Fatal("entry restored before its label finished expanding")
	}
	if err := tt.Click("查看在听图谱"); err != nil {
		t.Fatal(err)
	}
	if !s.closing {
		t.Fatal("entry reopened during release")
	}
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	if s.active || s.closing || a.npPane != paneLyrics {
		t.Fatal("release did not finish")
	}
	if err := tt.Click("查看在听图谱"); err != nil {
		t.Fatal(err)
	}
	if !s.active || s.closing || abs32(s.dot.X-33) > .5 {
		t.Fatal("restored entry lost its real anchor")
	}
}
