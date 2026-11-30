package playintent

import (
	"testing"

	"netease-music-mygo/internal/accountscope"
)

// A repeated start is distinct, and stale completions must not retire the
// newest loading indicator (but a direct choice retires it without playing).
func TestRadioCompletionRetiresOnlyItsIntent(t *testing.T) {
	var p Pending
	old := p.StartRadio("fm", 0, 0)
	latest := p.StartRadio("fm", 0, 0)
	if p.FinishRadio(old, 0, 0) || p.Radio() != "fm" {
		t.Fatal("old response affected the newer start")
	}
	if p.FinishRadio(latest, 1, 0) || p.Radio() != "" {
		t.Fatal("direct track choice must win and the radio must stop showing as pending")
	}
}

// Another resource cannot consume a pending playlist; a new login cannot
// play songs captured for the old one, even with the same player choice.
func TestPlaylistCompletionRequiresMatchingResourceAndLogin(t *testing.T) {
	var p Pending
	var account accountscope.Scope
	p.StartPlaylist(5, 0, account.Current())
	p.DiscardPlaylist(7)
	if p.FinishPlaylist(6, 0, account.Current()) || !p.FinishPlaylist(5, 0, account.Current()) {
		t.Fatal("unrelated completion changed the pending playlist")
	}
	p.StartPlaylist(5, 0, account.Current())
	account.Advance()
	p.ResetAccount()
	if p.FinishPlaylist(5, 0, account.Current()) {
		t.Fatal("old login's playlist was admitted")
	}
}
