package message

import (
	"strings"
	"time"

	"github.com/tucats/govax/internal/message/section"
)

// Source is one message source file of a compilation.
type Source struct {
	// Name is the file's name alone, without device, directory, type, or
	// version: MA for DUA1:[MSG214]MA.MSG;1. It names the module when the
	// source has no .TITLE.
	Name string

	// Spec is the file's full specification, which the listing shows.
	Spec string

	// Text is the file's contents, its lines separated by line feeds.
	Text []byte

	// Revised is the file's revision date, which the listing's page
	// headings show.
	Revised time.Time
}

// Line is one line of a compilation's sources.
type Line struct {
	// Text is the line without its terminator.
	Text string

	// Source is the index of the line's source file.
	Source int
}

// Symbol is a global symbol that the sources define: a message's, a
// facility's, or a literal's.
type Symbol struct {
	Name  string
	Value uint32
}

// Statement is one statement of the sources, as the listing shows it: its
// lines, and what the compiler said about them in order.
type Statement struct {
	// First and Last are the indices of the statement's lines. They are
	// equal unless a hyphen continued the statement.
	First, Last int

	// Events are the statement's diagnostics and its value, in the order
	// in which the compiler came to them. A statement with none is listed
	// plain.
	Events []Event

	// Page is set for the .PAGE directive.
	Page bool

	// Titled is set for a .TITLE directive that was accepted, and Module
	// and Title are what it gave. The listing's page headings show them
	// from the next page on.
	Titled        bool
	Module, Title string
}

// Event is one thing that the listing shows under or beside a statement.
// Exactly one of the two forms is used: a diagnostic, or a value.
type Event struct {
	// Diagnostic is a diagnostic about the statement.
	Diagnostic *Diagnostic

	// Value, with HasValue set, is the number that the listing prints
	// beside the statement: a message's condition value, or a facility's
	// number.
	Value    uint32
	HasValue bool
}

// Result is what a compilation gives back.
type Result struct {
	// Module is the name that the last .TITLE gave, in upper case, and
	// Title is the rest of that directive's line. Both are empty when the
	// sources have no .TITLE.
	Module, Title string

	// Ident is the string of the last .IDENT, or empty.
	Ident string

	// Sources are the sources that were compiled, without their text.
	Sources []Source

	// Symbols are the global symbols in the order in which the sources
	// define them. (The object module lists them in the reverse order.)
	Symbols []Symbol

	// Section holds the messages and the facility names.
	Section section.Section

	// Lines are all the lines of the sources, and Statements divides them
	// into statements, for the listing.
	Lines      []Line
	Statements []Statement

	// Diagnostics are the utility's messages about the sources, in order.
	// The listing's last line counts them, all as errors.
	Diagnostics []Diagnostic

	// NoMessages is set when the sources define no message and nothing
	// else was wrong: VMS then says %MESSAGE-E-NOMSGS and counts no error.
	NoMessages bool

	// Status is the condition value that the compilation ends with:
	// StatusNormal, or the worst diagnostic's status (the first, among
	// those equally bad).
	Status uint32
}

// ModuleName is the name of the module when one source was compiled: the
// name that .TITLE gave, or else the source file's name. A command that
// compiles several sources into one module names it for the object file.
func (r *Result) ModuleName() string {
	if r.Module != "" || len(r.Sources) == 0 {
		return r.Module
	}

	return r.Sources[0].Name
}

// OK reports whether the compilation may write an object module: there are
// messages and no diagnostics.
func (r *Result) OK() bool {
	return r.Status == StatusNormal
}

// Compile compiles one or more sources as if they were one file, as the
// MESSAGE command does with sources joined by plus signs or commas.
func Compile(sources []Source) *Result {
	p := &parser{
		result:   &Result{Status: StatusNormal},
		symbols:  map[string]uint32{},
		messages: map[uint32]string{},
		named:    map[uint16]string{},
		severity: noSeverity,
		number:   1,
	}

	for i, src := range sources {
		text := string(src.Text)
		empty := len(src.Text) == 0

		src.Text = nil
		p.result.Sources = append(p.result.Sources, src)

		// A file's last line usually ends with a line feed, which
		// does not start another line.
		text = strings.TrimSuffix(text, "\n")
		if empty {
			continue
		}

		for _, line := range strings.Split(text, "\n") {
			p.result.Lines = append(p.result.Lines, Line{
				Text:   strings.TrimSuffix(line, "\r"),
				Source: i,
			})
		}
	}

	p.lines = p.result.Lines

	for line := 0; line < len(p.lines); line = p.last + 1 {
		p.begin(line)
		p.statement = Statement{First: line}
		p.failed = false

		p.parseStatement()

		if p.failed {
			p.skipStatement()
		}

		p.statement.Last = p.last
		p.result.Statements = append(p.result.Statements, p.statement)
	}

	if len(p.result.Section.Messages) == 0 && len(p.result.Diagnostics) == 0 {
		p.result.NoMessages = true
		p.result.Status = StatusNoMessages
	}

	return p.result
}

// skipStatement moves past the lines of a statement that an error ended
// early: the current line, and each line after one that ends with a hyphen.
func (p *parser) skipStatement() {
	for p.last+1 < len(p.lines) && strings.HasSuffix(strings.TrimRight(p.lines[p.last].Text, " \t"), "-") {
		p.last++
	}
}
