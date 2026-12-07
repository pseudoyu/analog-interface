package site

import "time"

// Signal is one poll's last good answer and how the polls since have gone. Lost after two failures in a row: from then
// on the panel shows SIGNAL LOST and the time of the last good answer, never its numbers as if live.
type Signal[T any] struct {
	value T
	at    time.Time
	has   bool
	fails int
	// stale is set when the last answer stopped being current, until a fresh one comes
	stale bool
}

// Got records a good answer.
func (s *Signal[T]) Got(v T, at time.Time) {
	s.value, s.at, s.has, s.fails, s.stale = v, at, true, 0, false
}

// Failed records a poll that got nothing.
func (s *Signal[T]) Failed() { s.fails++ }

// Stale says the last answer is no longer current, as after the Mac slept.
func (s *Signal[T]) Stale() { s.stale = true }

// Lost is whether nothing good came, the last two polls failed, or the last answer went stale.
func (s Signal[T]) Lost() bool { return !s.has || s.fails >= 2 || s.stale }

// Live is the answer while the signal holds; ok is false when it is lost.
func (s Signal[T]) Live() (v T, ok bool) {
	if s.Lost() {
		return v, false
	}
	return s.value, true
}

// Last is the last good answer and when it came, live or not: for `LAST 02:48 JST` beside SIGNAL LOST.
func (s Signal[T]) Last() (v T, at time.Time, ok bool) { return s.value, s.at, s.has }
