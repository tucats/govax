package buffer

import "strings"

// The buffers every session has.
const (
	Main  = "MAIN"
	Paste = "PASTE"
)

// Set is a session's buffers: MAIN and PASTE always, and every buffer a
// command has named, in the order they were made, with one of them the
// current buffer.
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
// takes is the line-mode parser's to check.
func (s *Set) Find(name string) *Buffer {
	return s.Keep(s.Lookup(name))
}

// Lookup is the buffer named name (in any case), or, if there is none, a
// new empty one that isn't yet in the set: a command that names a buffer
// makes it only once the whole command has been read (testdata/edt167's
// B01: FIND =A-B, refused, makes no buffer A), by Keep.
func (s *Set) Lookup(name string) *Buffer {
	if b := s.Get(name); b != nil {
		return b
	}

	return New(strings.ToUpper(name))
}

// Keep puts b, from Lookup, into the set if no buffer of its name is
// there, and returns the set's buffer of that name.
func (s *Set) Keep(b *Buffer) *Buffer {
	if have := s.Get(b.name); have != nil {
		return have
	}

	s.list = append(s.list, b)

	return b
}

// All is the buffers in the order they were made.
func (s *Set) All() []*Buffer { return append([]*Buffer(nil), s.list...) }

// Current is the current buffer.
func (s *Set) Current() *Buffer { return s.current }

// Select makes b current, keeping it in the set (Keep), and returns the
// set's buffer.
func (s *Set) Select(b *Buffer) *Buffer {
	s.current = s.Keep(b)

	return s.current
}

// Remove is CLEAR's: the buffer named name emptied if it is MAIN or PASTE,
// which every session keeps, and otherwise taken out of the set. A buffer
// taken out that was current leaves MAIN current, at the line that was
// current there (B02). It reports false if there is no such buffer.
func (s *Set) Remove(name string) bool {
	b := s.Get(name)
	if b == nil {
		return false
	}

	if b.name == Main || b.name == Paste {
		b.Clear()

		return true
	}

	for i, have := range s.list {
		if have == b {
			s.list = append(s.list[:i], s.list[i+1:]...)

			break
		}
	}

	if s.current == b {
		s.current = s.Get(Main)
	}

	return true
}
