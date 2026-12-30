package message

import "fmt"

// The Message utility's own condition values, as VMS 7.1's MESSAGE returns
// them (Phase 214's probe, testdata/msg214). Its facility is MESSAGE, number
// 151. SYNTAX and SEARCHFAIL are shared messages: their message numbers are
// the same in every utility, and the facility-specific bit is clear.
const (
	StatusSymTooLong  uint32 = 0x0097800A // %MESSAGE-E-SYMTOOLNG
	StatusBadValue    uint32 = 0x00978012 // %MESSAGE-E-BADVALUE
	StatusNoMessages  uint32 = 0x0097801A // %MESSAGE-E-NOMSGS
	StatusNoSeverity  uint32 = 0x00978022 // %MESSAGE-E-NOSEVER
	StatusDupMessage  uint32 = 0x0097802A // %MESSAGE-E-DUPMSG
	StatusConflictFac uint32 = 0x00978032 // %MESSAGE-E-CONFFAC
	StatusSharedConf  uint32 = 0x0097803A // %MESSAGE-E-SHARCONF
	StatusDupSymbol   uint32 = 0x0097805A // %MESSAGE-E-DUPSYM
	StatusSyntax      uint32 = 0x009710FC // %MESSAGE-F-SYNTAX
	StatusSearchFail  uint32 = 0x0097123C // %MESSAGE-F-SEARCHFAIL

	// StatusNormal is SS$_NORMAL, the status of a compilation with no
	// diagnostics.
	StatusNormal uint32 = 1
)

// utilityMessages gives each value its identification and its text. The
// texts are VMS's. A %s in a text stands for the argument that the
// diagnostic carries.
var utilityMessages = map[uint32]struct{ ident, text string }{
	StatusSymTooLong:  {"SYMTOOLNG", "symbol name too long"},
	StatusBadValue:    {"BADVALUE", "illegal qualifier value"},
	StatusNoMessages:  {"NOMSGS", "no messages defined"},
	StatusNoSeverity:  {"NOSEVER", "severity unspecified, ERROR used"},
	StatusDupMessage:  {"DUPMSG", "message code %s"},
	StatusConflictFac: {"CONFFAC", "facility definition conflicts with previous definition"},
	StatusSharedConf:  {"SHARCONF", "/SHARED conflicts with facility number"},
	StatusDupSymbol:   {"DUPSYM", "duplicate symbol definition"},
	StatusSyntax:      {"SYNTAX", "error parsing '%s'"},
	StatusSearchFail:  {"SEARCHFAIL", "error searching for %s"},
}

// Diagnostic is one message of the utility about a source.
type Diagnostic struct {
	// Status is the diagnostic's condition value, one of the Status
	// constants.
	Status uint32

	// Argument is what the text names: the word that could not be parsed,
	// or the code and the name of a message that is already defined.
	Argument string

	// Line is the number of the source line, counted from 1 through all
	// the sources of the compilation. Column is where the listing puts its
	// marker under the line: the position of the word in error with tabs
	// expanded, counted from 0. A diagnostic about a statement as a whole
	// has column 0.
	Line   int
	Column int
}

// Ident is the diagnostic's identification, such as SYNTAX.
func (d Diagnostic) Ident() string {
	return utilityMessages[d.Status].ident
}

// Severity is the letter of the diagnostic's severity: E or F.
func (d Diagnostic) Severity() string {
	return severityLetter(d.Status)
}

// Text is the diagnostic's text with its argument in place.
func (d Diagnostic) Text() string {
	m, ok := utilityMessages[d.Status]
	if !ok {
		return fmt.Sprintf("message number %08X", d.Status)
	}

	if d.Status == StatusDupMessage || d.Status == StatusSyntax || d.Status == StatusSearchFail {
		return fmt.Sprintf(m.text, d.Argument)
	}

	return m.text
}

// String is the diagnostic as VMS displays it:
//
//	%MESSAGE-F-SYNTAX, error parsing 'BOGUS'
func (d Diagnostic) String() string {
	return fmt.Sprintf("%%MESSAGE-%s-%s, %s", d.Severity(), d.Ident(), d.Text())
}

// severityLetter is the letter that VMS shows for a condition value's
// severity, its low three bits.
func severityLetter(status uint32) string {
	return [...]string{"W", "S", "E", "I", "F", "?", "?", "?"}[status&7]
}

// worse reports whether status a is a worse outcome than b. A severe (fatal)
// status is worse than an error, and anything is worse than success.
func worse(a, b uint32) bool {
	rank := func(s uint32) int {
		switch s & 7 {
		case 4:
			return 3
		case 2:
			return 2
		case 0:
			return 1
		}

		return 0
	}

	return rank(a) > rank(b)
}
