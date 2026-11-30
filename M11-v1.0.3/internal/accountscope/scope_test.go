package accountscope

import "testing"

// Replacing even a guest login invalidates its callbacks and unblocks its
// writers without cancelling work opened in the next login.
func TestAdvanceEndsOnlyPreviousLogin(t *testing.T) {
	var s Scope
	old, done := s.Watch()
	again, same := s.Watch()
	if old != again || done != same || old != s.Current() {
		t.Fatal("work in one login did not share its lifetime")
	}
	s.Advance()
	select {
	case <-done:
	default:
		t.Fatal("previous login is still running")
	}
	current, live := s.Watch()
	if current == old || current != s.Current() {
		t.Fatal("old callbacks are still current")
	}
	select {
	case <-live:
		t.Fatal("new login inherited a closed signal")
	default:
	}
}
