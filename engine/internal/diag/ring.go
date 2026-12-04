// Package diag holds what the diagnostics logs share (the engine's trace and
// dial log, the API's request log).
package diag

// Ring is a bounded log that keeps the newest entries.
type Ring[T any] struct {
	buf  []T
	next int
	cap  int
}

// NewRing returns a ring that keeps the newest n entries.
func NewRing[T any](n int) Ring[T] { return Ring[T]{cap: n} }

// Add appends v, dropping the oldest entry once full.
func (r *Ring[T]) Add(v T) {
	if len(r.buf) < r.cap {
		r.buf = append(r.buf, v)
		return
	}
	r.buf[r.next] = v
	r.next = (r.next + 1) % r.cap
}

// Items returns the entries oldest first.
func (r *Ring[T]) Items() []T {
	out := make([]T, 0, len(r.buf))
	out = append(out, r.buf[r.next:]...)
	return append(out, r.buf[:r.next]...)
}

// Len is the number of entries kept.
func (r *Ring[T]) Len() int { return len(r.buf) }
