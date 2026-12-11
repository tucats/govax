package buffer

import "strings"

// The buffers every session has.
const (
	Main  = "MAIN"
	Paste = "PASTE"
)

// Set is a session's buffers: MAIN and PASTE always, and every buffer a
// command has named, in the order they were made (SHOW BUFFER's order),
// with one of them the current buffer.
type Set struct {
	list    []*Buffer
	current *Buffer
}

// NewSet is a session's buffers at its start: MAIN, the current buffer,
// and PASTE, both empty.
func NewSet() *Set {
	s := &Set{}
	s.current = s.Find(Main)
	s.Find(Paste)

	return s
}

// Get is the buffer named name (in any case), nil if there is none.
func (s *Set) Get(name string) *Buffer {
	name = strings.ToUpper(name)

	for _, b := range s.list {
		if b.name == name {
			return b
		}
	}

	return nil
}

// Find is the buffer named name (in any case), made empty if there is
// none: naming a buffer makes it (A.5's TYPE =NOSUCH). Which names EDT
// takes is the line-mode parser's to check (Phase 167).
func (s *Set) Find(name string) *Buffer {
	if b := s.Get(name); b != nil {
		return b
	}

	b := New(strings.ToUpper(name))
	s.list = append(s.list, b)

	return b
}

// All is the buffers in the order they were made.
func (s *Set) All() []*Buffer { return append([]*Buffer(nil), s.list...) }

// Current is the current buffer.
func (s *Set) Current() *Buffer { return s.current }

// Select makes the buffer named name current, making it if need be, and
// returns it.
func (s *Set) Select(name string) *Buffer {
	s.current = s.Find(name)

	return s.current
}
