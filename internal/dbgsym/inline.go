package dbgsym

import "github.com/tucats/govax/internal/dbgtable"

// Code expanded in line.
//
// The compilers' /OPTIMIZE puts some routines' code where they are called,
// with no call (inline.go in internal/pli/opt and internal/fortran/opt). A traceback has a row for each
// call on the stack, and such code has none: so the compiler marks each
// stretch of it, govax's MACRO writes each mark as a routine begin record
// with a name no routine can have (internal/dbgtable's InlineRecordName
// and InlineEndName; internal/asm's compilerline.go), and this file takes
// those records back out of a module's routines and keeps them as
// stretches of addresses, from which TraceName makes the rows the calls
// would have had.

// Inline is one stretch of code expanded in line: the addresses from
// Start up to End are the code of Routine, expanded where it was called
// on line Line (0 if the line isn't known). Depth is how many other
// stretches it is inside: 0 for a routine expanded into the routine the
// code is part of, 1 for one expanded into that, and so on.
type Inline struct {
	Start, End uint32
	Routine    string
	Line       int
	Depth      int
}

// Contains reports whether addr is in the stretch.
func (in Inline) Contains(addr uint32) bool {
	return addr >= in.Start && addr < in.End
}

// inlineMark is a record that begins or ends a stretch, as read: its
// address, and for a beginning the routine and the line.
type inlineMark struct {
	addr    uint32
	routine string
	line    int
	end     bool
}

// inlineRecord reports whether a routine begin record is one of the
// marks, and notes it if so: flags and name are the record's, addr its
// address in the image.
func (b *builder) inlineRecord(flags byte, addr uint32, name string) bool {
	// Only a routine entered without a call is written so.
	if flags&0x80 == 0 {
		return false
	}

	if name == dbgtable.InlineEndName {
		b.inlines = append(b.inlines, inlineMark{addr: addr, end: true})

		return true
	}

	if routine, line, ok := dbgtable.InlineName(name); ok {
		b.inlines = append(b.inlines, inlineMark{addr: addr, routine: routine, line: line})

		return true
	}

	return false
}

// finishInlines pairs the module's marks into its stretches. The marks
// come in the order of their addresses, and nest as brackets do: an end
// closes the stretch begun last and still open. A stretch with no code in
// it (everything the routine did was optimized away) is dropped, and so
// is one left open, which only a damaged table has.
func (b *builder) finishInlines() {
	var open []Inline

	for _, mark := range b.inlines {
		if !mark.end {
			open = append(open, Inline{Start: mark.addr, Routine: mark.routine, Line: mark.line, Depth: len(open)})

			continue
		}

		if len(open) == 0 {
			continue
		}

		in := open[len(open)-1]
		open = open[:len(open)-1]
		in.End = mark.addr

		if in.End > in.Start {
			b.mod.Inlines = append(b.mod.Inlines, in)
		}
	}

	b.inlines = nil
}

// inlinesAt are the module's stretches that hold addr, innermost first.
func (m *Module) inlinesAt(addr uint32) []Inline {
	var list []Inline

	for _, in := range m.Inlines {
		if in.Contains(addr) {
			list = append(list, in)
		}
	}

	// Innermost first: the deepest. (There are few: a simple sort.)
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].Depth > list[j-1].Depth; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}

	return list
}
