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

	// COMPILERBUG is a mistake in the compiler itself, found after
	// semantic analysis accepted the program: a pass met something it
	// can't handle, or the IR's Check found a routine malformed. It is
	// fatal, so no wrong code is written (internal/pli's lowerProgram).
	"COMPILERBUG": {Fatal, "the compiler failed on this program (%s); please report it"},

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
	"BADACTION":   {Error, "%s statement can't be the action of %s"},
	"ACTIONLABEL": {Error, "the action of %s can't have a label"},

	// The END messages. VAX-11 PL/I has no multiple closure (the 1983
	// manual's 14.3): an END's name must be the label of the one group it
	// ends.
	"ENDNAME":    {Error, "this END names %s, but the %s it ends is labeled %s"},
	"ENDNOLABEL": {Error, "this END names %s, but the %s it ends has no label"},
	"NOEND":      {Error, "this %s has no END before the end of the program"},
	"STRAYEND":   {Error, "this END has no DO, BEGIN, SELECT, or PROCEDURE to end"},

	// LEFTOUT is a form another PL/I has and VAX-11 PL/I doesn't: neither
	// of its manuals describes it (PHASE-121's A.2 and its review). It is
	// an error, not NOTIMPL: it isn't coming.
	"LEFTOUT": {Error, "%s isn't part of VAX-11 PL/I"},

	// The SELECT group's messages (14.5): a group holds WHEN clauses, then
	// at most one OTHERWISE, then its END.
	"STRAYWHEN":   {Error, "this %s clause stands in no SELECT group"},
	"SELECTITEM":  {Error, "a SELECT group holds only WHEN and OTHERWISE clauses"},
	"WHENLABEL":   {Error, "a WHEN or OTHERWISE clause can't have a label"},
	"SELECTORDER": {Error, "this %s clause follows the SELECT group's OTHERWISE, which must be last"},

	// Semantic analysis's messages (internal/pli/sema), about names,
	// declarations, and values. IMPLICIT and DEFAULTED are the 1983
	// manual's 11.1.1: a name never declared, or declared with no
	// attributes, is FIXED BINARY(31) AUTOMATIC, "and the compiler issues
	// a warning message".
	"IMPLICIT":     {Warning, "%s is used but never declared, and is FIXED BINARY(31) AUTOMATIC"},
	"DEFAULTED":    {Warning, "%s is declared with no attributes, and is FIXED BINARY(31) AUTOMATIC"},
	"DUPDECL":      {Error, "%s is already declared at line %d"},
	"DUPLABEL":     {Error, "the label %s is already used at line %d"},
	"BADPRECISION": {Error, "the precision of %s must be an integer constant from 1 to %d"},
	"BADLENGTH":    {Error, "the CHARACTER length of %s must be an integer constant from 0 to %d"},
	"TOOMANYINIT":  {Error, "%s is a scalar, which takes one INITIAL value, not %d"},
	"OUTSIDE":      {Error, "this statement stands outside every procedure"},
	"NOTVARIABLE":  {Error, "%s is %s, not a variable, and can't be assigned a value"},
	"DUPOPTION":    {Error, "the %s option is given twice in this %s statement"},
	"BADOPTION":    {Error, "%s is no option of the %s statement"},
	"NOARG":        {Error, "the %s option takes nothing in parentheses"},
	"ONEARG":       {Error, "the %s option takes one expression in parentheses"},
	"NOFILE":       {Error, "the %s statement must name its file, with FILE(...)"},
	"ENTRYPLACE":   {Error, "an ENTRY statement can't stand in a DO group that repeats (13.1.3)"},
	"FORMATLABEL":  {Error, "a FORMAT statement must have a label (17.1.3)"},
	"BADSKIP":      {Error, "the count of SKIP(%s) must be from 1 to 32767"},
	"STARVALUE":    {Error, "* stands only as an argument or a bound, not as a value"},

	// The attribute sets' messages (sema's attrs.go, PHASE-121's A.5).
	// ATTRTWICE and ATTRCONFLICT are a field of the set filled twice, by
	// the same word or by two; NOTATTR is a word Table 7-3 doesn't have;
	// ATTRFORM is a word followed by what it doesn't take.
	"ATTRTWICE":    {Error, "%s is given %s twice"},
	"ATTRCONFLICT": {Error, "%s can't be both %s and %s"},
	"NOTATTR":      {Error, "%s is no attribute of VAX-11 PL/I"},
	"ATTRFORM":     {Error, "the %s attribute %s"},

	// The constants' messages. NOBINCONST is a form another PL/I has:
	// "There is no representation in VAX-11 PL/I for a fixed-point binary
	// constant" (8.2.1). CONSTRANGE and CONSTOVERFLOW are FIXEDOVERFLOW
	// found by the compiler, in a value it converts or folds.
	"NOBINCONST":    {Error, "%s is no VAX-11 PL/I constant: write a fixed-point binary value in decimal"},
	"CONSTBIG":      {Error, "the constant %s has more than %d digits"},
	"STRINGLONG":    {Error, "this string constant is longer than %d characters"},
	"CONSTRANGE":    {Error, "the value %s doesn't fit in the storage of %s"},
	"CONSTOVERFLOW": {Error, "this constant expression's value, %s, is too large for %s"},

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
