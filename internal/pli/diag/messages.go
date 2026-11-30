package diag

// kind is one entry of the message table: a message's severity and the
// format of its text (fmt's verbs, filled in from Report's arguments).
type kind struct {
	Severity Severity
	Format   string
}

// messages is every message the compiler can report, by identifier. The
// identifiers and wording are govax's own (docs/planning/PHASE-119 - PLI
// support.md, Decision 16): a short identifier and lowercase text, in the
// style of VMS's messages. Each phase adds the messages its passes need.
var messages = map[string]kind{
	// NOTIMPL is a statement or feature the compiler recognizes but can't
	// compile yet. It is an error, so a program using it never runs with
	// the feature silently missing (Decision 1).
	"NOTIMPL": {Error, "%s is not implemented yet"},

	// The source pass's messages (internal/pli/source). An unclosed
	// comment or string is reported at its start, which is where the
	// mistake most likely is.
	"UNCLOSEDCOMMENT": {Error, "this comment has no closing */ before the end of %s"},
	"UNCLOSEDSTRING":  {Error, "this string constant has no closing apostrophe before the end of %s"},

	// BADINCLUDE is a %INCLUDE statement of neither of its forms.
	"BADINCLUDE": {Error, "a %%INCLUDE statement must be %%INCLUDE 'file'; or %%INCLUDE module;"},

	// INCLOPEN is a %INCLUDE file that can't be read, and INCLDEPTH
	// %INCLUDE files nested too deeply (most likely a file that includes
	// itself). Both are fatal: "If PL/I cannot locate a specified file or
	// module, it issues a fatal error message and terminates the
	// compilation" (the 1983 manual's 7.4.3).
	"INCLOPEN":  {Fatal, "can't read the %%INCLUDE file '%s': %s"},
	"INCLDEPTH": {Fatal, "the %%INCLUDE files are nested more than %d deep"},

	// The lexer's messages (internal/pli/lex), each about the character or
	// token where the problem starts.
	"BADCHAR":   {Error, "the character %s begins no PL/I token"},
	"NAMELONG":  {Error, "the identifier %s is longer than %d characters"},
	"BADNUMBER": {Error, "%s is no constant: a number can't run into a name"},
	"BITDIGIT":  {Error, "%s isn't a digit of a B%d bit-string constant"},
	"BITLONG":   {Error, "a bit-string constant may have at most %d characters between its apostrophes"},
	"REPEATBIG": {Error, "the replication factor %s is larger than %d"},

	// The parser's messages (internal/pli/parse). EXPECTED is any token
	// the grammar doesn't allow where it stands, naming what would do.
	"EXPECTED":    {Error, "%s is expected here, not %s"},
	"UNKNOWNSTMT": {Error, "%s begins no PL/I statement"},
	"MULTILABEL":  {Error, "a statement may have only one label, and %s is a second"},
	"NOPROCNAME":  {Error, "a PROCEDURE statement must have a label, the procedure's name"},
	"STRAYELSE":   {Error, "this ELSE follows no IF statement's THEN action"},
	"BADACTION":   {Error, "a %s statement can't be the action of %s"},
	"ACTIONLABEL": {Error, "the action of %s can't have a label"},

	// The END messages. VAX-11 PL/I has no multiple closure (the 1983
	// manual's 14.3): an END's name must be the label of the one group it
	// ends.
	"ENDNAME":    {Error, "this END names %s, but the %s it ends is labeled %s"},
	"ENDNOLABEL": {Error, "this END names %s, but the %s it ends has no label"},
	"NOEND":      {Error, "this %s has no END before the end of the program"},
	"STRAYEND":   {Error, "this END has no DO, BEGIN, SELECT, or PROCEDURE to end"},

	// SUMMARY closes a compilation that reported anything (List.Summary).
	// Its text starts with a capital, as the 1983 manual shows it; it is
	// the one message that does.
	"SUMMARY": {Informational, "Completed with %d error(s), %d warning(s), %d informational message(s)"},
}

// Known reports whether ident is a message in the table, and its
// severity.
func Known(ident string) (Severity, bool) {
	k, ok := messages[ident]

	return k.Severity, ok
}
