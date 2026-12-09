package source

import (
	"errors"

	"github.com/tucats/govax/internal/pli/diag"
)

// MaxIncludeDepth is how deeply %INCLUDE files may nest: "The maximum
// depth to which included text can be nested is four" (the 1983 manual's
// 7.4.3). A file the PLI command named is at depth 0, a file it includes
// at depth 1, and so on to 4.
const MaxIncludeDepth = 4

// File is a source file: one the PLI command named, or one a %INCLUDE
// statement brought in.
type File struct {
	// Spec is the file's full specification, as messages show it: a
	// volume file's with its version (DUA1:[WORK]METRIC.PLI;1) or a host
	// file's path.
	Spec string

	// Shown is the file as a message names it, if not Spec: a host
	// file's path in quotes ("/u/src/metric.pli"), so that it can't be
	// taken for a VMS name. Spec stays the plain path, which the listing
	// and the debugger's records give.
	Shown string

	// Lines are the file's records, without line terminators.
	Lines []string

	// Handle is the Opener's own note of where the file is, so that it can
	// find a file this one includes relative to it. This package never
	// looks at it.
	Handle any

	// Depth is how deeply the file is included: 0 for a file the command
	// named. The preprocessor sets it.
	Depth int

	// From is where the %INCLUDE statement that brought the file in
	// stands (its %), or nil for a file the command named. The
	// preprocessor sets it.
	From *Pos

	// Text is the file as Read made it, which Read sets: so a pass
	// holding a Line can reach its file's characters.
	Text *Text
}

// Opener finds and reads the file or text library module a %INCLUDE
// statement names. The PLI command supplies one that reads host and volume
// files and text libraries; tests supply files from memory.
type Opener interface {
	// OpenInclude reads the file named name (the %INCLUDE statement's
	// string, without its apostrophes and surrounding blanks), which the
	// file from includes. A name without a type is of type PLI, and one
	// without a device or directory is in from's (the 1983 manual's
	// 4.3.3): the Opener's business, not this package's.
	OpenInclude(name string, from *File) (*File, error)

	// OpenModule reads the text library module named module (the
	// %INCLUDE statement's name, in capitals), which the file from
	// includes, from the first library that has it: those the command
	// named with /LIBRARY, PLI$LIBRARY's, then SYS$LIBRARY:PLISYSDEF.TLB
	// (the manual's 3.3). A module in none of them is an error wrapping
	// ErrNoModule; any other error is a library that couldn't be read.
	OpenModule(module string, from *File) (*File, error)
}

// ErrNoModule is what an Opener's error wraps when no library has the
// module a %INCLUDE statement names.
var ErrNoModule = errors.New("no text library has the module")

// Line is one line of a source file.
type Line struct {
	File   *File
	Number int    // the line's number in its file, from 1
	Text   string // the line, without its terminator

	// Listing is the line's number in the compilation: every line read,
	// those of %INCLUDE files too, counted in the order the preprocessor
	// read them, from 1, as the listing numbers them and the traceback
	// and debugger show them (the User's Guide's Figure A-1, note 5: "The
	// compiler assigns a number to each line in the source program,
	// including comment lines and lines read from INCLUDE files"). 0 for
	// a line the preprocessor hasn't read.
	Listing int
}

// Depth is how deeply the line's file is included: 0 for a file the
// command named.
func (l *Line) Depth() int {
	return l.File.Depth
}

// Pos is where a character of the source is: its line, and its column in
// that line, counted from 1. The newline that ends a line is at the
// column just past its last character.
type Pos struct {
	Line   *Line
	Column int
}

// Diag is the position as a message reports it. The zero Pos is no
// position at all.
func (p Pos) Diag() diag.Position {
	if p.Line == nil {
		return diag.Position{}
	}

	return diag.Position{
		File:    p.Line.File.Spec,
		Shown:   p.Line.File.Shown,
		Line:    p.Line.Number,
		Column:  p.Column,
		Text:    p.Line.Text,
		Listing: p.Line.Listing,
	}
}

// Text is one source file as the lexer reads it: its characters with
// comments taken out (doc.go).
type Text struct {
	// File is the file the Text was read from.
	File *File

	// Chars are the program's characters. Line ends are newlines, but
	// inside a string constant, where they are dropped; each comment is
	// one blank.
	Chars []byte

	// Pos is where each character came from: Pos[i] is Chars[i]'s.
	Pos []Pos

	// Lines are the file's lines, in order. Which lines of which files
	// were read, in what order, is the preprocessor's record
	// (internal/pli/prep), since only it knows where an %INCLUDE file's
	// lines come.
	Lines []*Line
}

// Position is where the character at index i came from, as a message
// reports it. An index past the end is the end of the last line.
func (t *Text) Position(i int) diag.Position {
	switch {
	case i < len(t.Pos):
		return t.Pos[i].Diag()
	case len(t.Pos) > 0:
		return t.Pos[len(t.Pos)-1].Diag()
	}

	return diag.Position{}
}

// String is the text's characters.
func (t *Text) String() string {
	return string(t.Chars)
}
