// Package accountscope identifies work belonging to one login, including a
// guest session. It does not store credentials or compare user IDs.
package accountscope

// Token identifies the login generation within a Scope. The zero value is
// the initial guest generation; a token is only meaningful in its own scope.
type Token uint64

// Scope is owned by the UI thread. Capture values before launching work;
// only the captured token and receive-only channel may leave that thread.
// A Scope must not be copied once used.
type Scope struct {
	token Token
	done  chan struct{}
}

func (s *Scope) Current() Token { return s.token }

// Watch captures the generation and its end signal together. Writes can
// stop between requests; results must still be checked on the UI thread.
func (s *Scope) Watch() (Token, <-chan struct{}) {
	if s.done == nil {
		s.done = make(chan struct{})
	}
	return s.token, s.done
}

// Advance invalidates the previous login, even when the user ID is unchanged.
func (s *Scope) Advance() {
	s.token++
	if s.done != nil {
		close(s.done)
		s.done = nil
	}
}
