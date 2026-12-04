package dcl

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The command definition language (CLD): the text SET COMMAND reads, a
// VMS command table's source (the CDU manual, "Writing a Command
// Definition File" and "CDU File Statements";
// docs/planning/PHASE-142 - DCL API support.md, A.1 and Part B's B.7).
// ParseCLD reads it into the same Grammar the console's .dcl files make,
// so one parser and one query layer serve both (Decision 3).
//
// A file is statements: MODULE name, IDENT "string", and DEFINE VERB,
// DEFINE SYNTAX, and DEFINE TYPE, each with its clauses. Layout is free:
// a statement and its clauses run over as many lines as they like, with
// no continuation character, and clauses are separated by commas or
// blanks; "!" starts a comment to the end of its line. A name is a
// symbol, a letter or "$" and then letters, digits, "$", and "_", up to 31
// of them; nothing is abbreviated. A string is in quotation marks, "" for
// one inside it, or, for compatibility, a run of characters without them,
// which is uppercased.
//
// CDU's checks refuse the whole file when any fails, as VMS 7.1's did (the
// probe's E08, E10, E11, E17, E24: the verb wasn't there after). The
// messages are VMS's (vmsdef.CDUMessages): those found reading a statement
// follow the source line they're about, those found once the file is read
// say "Line n:".

// CLDOptions say how SET COMMAND reads a file.
type CLDOptions struct {
	// Object is SET COMMAND/OBJECT's reading, for a table a program links:
	// a ROUTINE clause is what the definition calls, and a definition
	// with an IMAGE clause but no ROUTINE is ROUTREQ. Without it, for the
	// process's table, a ROUTINE clause is INVROUT, and a verb with no
	// IMAGE runs SYS$SYSTEM:verb.EXE.
	Object bool
}

// CLDTable is a command definition file as ParseCLD read it: its verbs,
// syntaxes, and types as a Grammar, and its MODULE and IDENT ("" when it
// has none).
type CLDTable struct {
	Grammar *Grammar
	Module  string
	Ident   string

	// Routines are the names the ROUTINE clauses give, each once, in the
	// order the definitions first give them: the order of an object
	// table's vector of their addresses (SET COMMAND/OBJECT; Decision 8),
	// which CLI$DISPATCH reads the same text to find again.
	Routines []string
}

// CDUMessage is one of CDU's messages about a file: its condition value
// (vmsdef's CDU statuses), identifier, and text with its arguments in;
// and when the message is about a source line (Echo), that line and its
// number, which SET COMMAND writes before the message.
type CDUMessage struct {
	Status uint32
	Ident  string
	Text   string
	Line   int
	Source string
	Echo   bool
}

// Lines are the message as SET COMMAND writes it: the source line, its
// number in eight columns, when it has one, then "%CDU-E-IDENT, text"
// (VMS 7.1: "       3      FROBNICATE").
func (m CDUMessage) Lines() []string {
	var out []string

	if m.Echo {
		out = append(out, fmt.Sprintf("%8d  %s", m.Line, m.Source))
	}

	return append(out, fmt.Sprintf("%%CDU-%c-%s, %s", severityLetter(m.Status), m.Ident, m.Text))
}

// severityLetter is the letter a message shows for a condition value's
// severity.
func severityLetter(status uint32) byte {
	return "WSEIF???"[status&7]
}

// CLDError is ParseCLD's refusal of a file: CDU's messages, in the order
// it gives them.
type CLDError struct {
	Messages []CDUMessage
}

func (e *CLDError) Error() string {
	var lines []string

	for _, m := range e.Messages {
		lines = append(lines, m.Lines()...)
	}

	return strings.Join(lines, "\n")
}

// Status is the condition value the refusal leaves: its most severe
// message's, the first of them when several are as severe.
func (e *CLDError) Status() uint32 {
	rank := func(s uint32) int { return [8]int{1, 0, 2, 0, 3, 0, 0, 0}[s&7] }

	best := e.Messages[0].Status
	for _, m := range e.Messages[1:] {
		if rank(m.Status) > rank(best) {
			best = m.Status
		}
	}

	return best
}

// cldBuiltinTypes are the built-in value types a CLD's TYPE= names: the
// CDU manual's (1.4.2.1), and those VMS 7.1's CDU also took, each read as a
// plain value but the file ones (the probe's E18 to E28). $LOGICAL and
// $SYMBOL it refused (INVTYPE), as it does any other name with a "$".
var cldBuiltinTypes = map[string]ValueType{
	"$ACL":                 TypeACL,
	"$DATETIME":            TypeDateTime,
	"$DELTATIME":           TypeDeltaTime,
	"$EXPRESSION":          TypeDCLExpression,
	"$FILE":                TypeFile,
	"$NUMBER":              TypeNumber,
	"$PARENTHESIZED_VALUE": TypeParenthesized,
	"$QUOTED_STRING":       TypeQuotedString,
	"$REST_OF_LINE":        TypeRestOfLine,
	"$INFILE":              TypeFile,
	"$OUTFILE":             TypeFile,
	"$DEVICE":              TypeAny,
	"$DIRECTORY":           TypeAny,
	"$UIC":                 TypeAny,
	"$PROTECTION":          TypeAny,
	"$NODE":                TypeAny,
	"$PROCESS":             TypeAny,
	"$PRIVILEGE":           TypeAny,
}

// cldMaxSymbol is the longest a CLD name may be (the CDU manual, 1.4); a
// longer one is SYMTOOLONG (VMS 7.1, the probe's R21).
const cldMaxSymbol = 31

// cldMaxEntities is the most qualifiers a definition, or keywords a type,
// may have (the CDU manual); one more is INVITEM (unconfirmed).
const cldMaxEntities = 255

// errCLDSyntax ends the reading of a statement CDU refused; the message is
// already recorded.
var errCLDSyntax = fmt.Errorf("CLD syntax error")

// cldDef is one DEFINE statement as read, with what the checks after the
// file need: where it and each reference in it are.
type cldDef struct {
	kind string // VERB, SYNTAX, or TYPE
	line int    // the DEFINE's line, 1-based

	entry *Entry
	typ   *Type

	image, routine bool

	params    []*cldParam
	refs      []cldRef
	disallows []cldDisallow
	synonyms  []cldName
}

type cldParam struct {
	p      *Parameter
	number int
	line   int
}

// cldRef is a TYPE= or SYNTAX= naming another definition, checked once
// the file is read.
type cldRef struct {
	name   string
	syntax bool
	line   int
}

type cldDisallow struct {
	d    *Disallow
	line int
}

type cldName struct {
	name string
	line int
}

// cldValue is a VALUE clause as read.
type cldValue struct {
	given    bool
	typ      ValueType
	typeName string
	list     bool
	required bool
	noConcat bool
	def      *Value
}

// cldReader reads one file: its text by lines, a position in it, and what
// it has found.
type cldReader struct {
	lines     []string
	line, col int // 0-based

	opts  CLDOptions
	table *CLDTable
	defs  []*cldDef

	syntaxErrors []CDUMessage
	errors       []CDUMessage
}

// ParseCLD reads a command definition file. A file CDU would refuse is a
// *CLDError holding its messages.
func ParseCLD(text string, opts CLDOptions) (*CLDTable, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")

	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}

	r := &cldReader{lines: lines, opts: opts, table: &CLDTable{}}

	r.statements()

	if len(r.syntaxErrors) > 0 {
		return nil, &CLDError{Messages: r.syntaxErrors}
	}

	g := r.build()

	if len(r.errors) > 0 {
		sort.SliceStable(r.errors, func(i, j int) bool { return r.errors[i].Line < r.errors[j].Line })

		return nil, &CLDError{Messages: r.errors}
	}

	r.table.Grammar = g

	seen := map[string]bool{}

	for _, def := range r.defs {
		if e := def.entry; e != nil && e.Routine != "" && !seen[e.Routine] {
			seen[e.Routine] = true
			r.table.Routines = append(r.table.Routines, e.Routine)
		}
	}

	return r.table, nil
}

// NormalizeCLD is a command definition file's text as an object table
// keeps it (SET COMMAND/OBJECT; Decision 8): its comments gone, its blanks
// outside quotation marks compressed, each line trimmed, and its empty
// lines dropped. It reads as the file does.
func NormalizeCLD(text string) string {
	var out []string

	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		var b strings.Builder

		quoted, blank := false, false

		for i := 0; i < len(line); i++ {
			c := line[i]

			switch {
			case c == '"':
				quoted = !quoted
			case quoted:
			case c == '!':
				i = len(line)

				continue
			case c == ' ' || c == '\t':
				blank = true

				continue
			}

			if blank && b.Len() > 0 {
				b.WriteByte(' ')
			}

			blank = false
			b.WriteByte(c)
		}

		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}

	return strings.Join(out, "\n")
}

// --- reading text ---

func (r *cldReader) eof() bool { return r.line >= len(r.lines) }

// skip passes blanks, line ends, and comments.
func (r *cldReader) skip() {
	for !r.eof() {
		cur := r.lines[r.line]
		if r.col >= len(cur) {
			r.line, r.col = r.line+1, 0

			continue
		}

		switch cur[r.col] {
		case ' ', '\t', '\f', '\r':
			r.col++
		case '!':
			r.col = len(cur)
		default:
			return
		}
	}
}

// peek is the next character past blanks and comments, 0 at the end.
func (r *cldReader) peek() byte {
	r.skip()

	if r.eof() {
		return 0
	}

	return r.lines[r.line][r.col]
}

// take consumes c if it comes next.
func (r *cldReader) take(c byte) bool {
	if r.peek() == c {
		r.col++

		return true
	}

	return false
}

func isCLDSymbolStart(c byte) bool {
	return c == '$' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func isCLDSymbolChar(c byte) bool {
	return isCLDSymbolStart(c) || c == '_' || c >= '0' && c <= '9'
}

// symbol reads a name, uppercased, and the line it is on; "" when a name
// doesn't come next. A name may start with a digit only where noted
// (P1 does not: it starts with P).
func (r *cldReader) symbol() (string, int) {
	if !isCLDSymbolStart(r.peek()) {
		return "", r.line + 1
	}

	cur := r.lines[r.line]
	start := r.col

	for r.col < len(cur) && isCLDSymbolChar(cur[r.col]) {
		r.col++
	}

	return upcase(cur[start:r.col]), r.line + 1
}

// peekSymbol is the name that comes next, not consumed.
func (r *cldReader) peekSymbol() string {
	line, col := r.line, r.col
	name, _ := r.symbol()
	r.line, r.col = line, col

	return name
}

// item reads whatever comes next as CDU names it in INVITEM: a name, a
// string, or a run of other characters to a blank.
func (r *cldReader) item() string {
	if name, _ := r.symbol(); name != "" {
		return name
	}

	if r.eof() {
		return ""
	}

	cur := r.lines[r.line]
	start := r.col

	for r.col < len(cur) && strings.IndexByte(" \t,!", cur[r.col]) < 0 {
		r.col++
	}

	if r.col == start {
		r.col++
	}

	return upcase(cur[start:r.col])
}

// stringValue reads a string: quoted, "" a quotation mark inside it and
// the case kept, ending on its line (else MISSQUOTE); or unquoted, a run
// to a blank, ",", ")", or "!", uppercased.
func (r *cldReader) stringValue() (string, error) {
	c := r.peek()
	if c == 0 {
		return "", r.invItem("")
	}

	cur := r.lines[r.line]

	if c != '"' {
		start := r.col

		for r.col < len(cur) && strings.IndexByte(" \t,)!", cur[r.col]) < 0 {
			r.col++
		}

		if r.col == start {
			return "", r.invItem(r.item())
		}

		return upcase(cur[start:r.col]), nil
	}

	var b strings.Builder

	for i := r.col + 1; i < len(cur); i++ {
		if cur[i] != '"' {
			b.WriteByte(cur[i])

			continue
		}

		if i+1 < len(cur) && cur[i+1] == '"' {
			b.WriteByte('"')
			i++

			continue
		}

		r.col = i + 1

		return b.String(), nil
	}

	r.col = len(cur)

	return "", r.syntax(vmsdef.CDUMissQuote, "MISSQUOTE", r.line+1)
}

// name reads a name that must come next (INVITEM otherwise), checking its
// length.
func (r *cldReader) name() (string, int, error) {
	name, line := r.symbol()

	switch {
	case name == "":
		return "", line, r.invItemAt(r.item(), line)
	case len(name) > cldMaxSymbol:
		return "", line, r.syntax(vmsdef.CDUSymTooLong, "SYMTOOLONG", line, name)
	}

	return name, line, nil
}

// equals reads the "=" a clause's value follows.
func (r *cldReader) equals() error {
	if !r.take('=') {
		return r.invItem(r.item())
	}

	return nil
}

// --- messages ---

// cduText is a CDU message's text with its arguments in, "!AS" and "!UL"
// each taking the next.
func cduText(ident string, args ...any) string {
	text := vmsdef.CDUMessages[ident]

	for _, a := range args {
		i := strings.IndexByte(text, '!')
		if i < 0 || i+3 > len(text) {
			break
		}

		text = text[:i] + fmt.Sprint(a) + text[i+3:]
	}

	return text
}

// syntax records a message about source line `line` (1-based), shown
// after it, and returns errCLDSyntax.
func (r *cldReader) syntax(status uint32, ident string, line int, args ...any) error {
	source := ""
	if line-1 < len(r.lines) && !r.eof() {
		source = r.lines[line-1]
	}

	r.syntaxErrors = append(r.syntaxErrors, CDUMessage{
		Status: status, Ident: ident, Text: cduText(ident, args...),
		Line: line, Source: source, Echo: true,
	})

	return errCLDSyntax
}

func (r *cldReader) invItem(item string) error { return r.invItemAt(item, r.line+1) }

func (r *cldReader) invItemAt(item string, line int) error {
	return r.syntax(vmsdef.CDUInvItem, "INVITEM", line, item)
}

// check records a message found once the file is read, about line
// `line`, which its text names when it begins "Line n:".
func (r *cldReader) check(status uint32, ident string, line int, args ...any) {
	if strings.HasPrefix(vmsdef.CDUMessages[ident], "Line ") {
		args = append([]any{line}, args...)
	}

	r.errors = append(r.errors, CDUMessage{
		Status: status, Ident: ident, Text: cduText(ident, args...), Line: line,
	})
}

// --- statements ---

var cldStatementWords = map[string]bool{"DEFINE": true, "MODULE": true, "IDENT": true}

// atStatementEnd reports whether the current statement's clauses are done:
// the file ends, or the next statement begins.
func (r *cldReader) atStatementEnd() bool {
	r.skip()

	return r.eof() || cldStatementWords[r.peekSymbol()]
}

// recover skips to the next statement after one CDU refused ("Some text
// will be skipped"), so the rest of the file is read for its messages too.
func (r *cldReader) recover() {
	for {
		r.skip()

		if r.eof() || cldStatementWords[r.peekSymbol()] {
			return
		}

		cur := r.lines[r.line]

		switch c := cur[r.col]; {
		case isCLDSymbolStart(c):
			r.symbol()
		case c == '"':
			if end := strings.IndexByte(cur[r.col+1:], '"'); end >= 0 {
				r.col += end + 2
			} else {
				r.col = len(cur)
			}
		default:
			r.col++
		}
	}
}

func (r *cldReader) statements() {
	for {
		r.skip()

		if r.eof() {
			return
		}

		word, line := r.symbol()

		var err error

		switch word {
		case "MODULE":
			r.table.Module, _, err = r.name()

		case "IDENT":
			r.table.Ident, err = r.stringValue()

		case "DEFINE":
			err = r.define()

		case "":
			err = r.invItem(r.item())

		default:
			err = r.invItemAt(word, line)
		}

		if err != nil {
			r.recover()
		}
	}
}

// define reads a DEFINE statement, after its DEFINE.
func (r *cldReader) define() error {
	kind, line := r.symbol()

	switch kind {
	case "VERB", "SYNTAX", "TYPE":
	case "":
		return r.invItem(r.item())
	default:
		return r.invItemAt(kind, line)
	}

	name, nameLine, err := r.name()
	if err != nil {
		return err
	}

	def := &cldDef{kind: kind, line: nameLine}

	if kind == "TYPE" {
		def.typ = &Type{Name: name}
		err = r.typeClauses(def)
	} else {
		def.entry = &Entry{Name: name, IsVerb: kind == "VERB", Inherit: kind == "SYNTAX"}
		err = r.verbClauses(def)
	}

	if err != nil {
		return err
	}

	// A name defined twice is found when its second definition ends: VMS
	// 7.1 showed DUPDEF after the file's last line's number, with no text
	// (E10), the line the reading had got to.
	// (Unconfirmed: a definition ended by another DEFINE shows that
	// DEFINE's line here.)
	if r.defined(def, name) {
		line := r.line + 1
		if r.eof() {
			line = len(r.lines)
		}

		return r.syntax(vmsdef.CDUDupDef, "DUPDEF", line, name)
	}

	r.defs = append(r.defs, def)

	return nil
}

// defined reports whether name is already a definition of def's kind: a
// type among the types, a syntax among the syntaxes, a verb or synonym
// among the verbs. A syntax may have a verb's name (VMS 7.1 took one, the
// probe's R24): the two are apart (build).
func (r *cldReader) defined(def *cldDef, name string) bool {
	for _, d := range r.defs {
		if d.kind != def.kind && (d.kind == "TYPE" || def.kind == "TYPE" || d.kind == "SYNTAX" || def.kind == "SYNTAX") {
			continue
		}

		if d.typ != nil && d.typ.Name == name || d.entry != nil && d.entry.Name == name {
			return true
		}

		for _, s := range d.synonyms {
			if s.name == name {
				return true
			}
		}
	}

	return false
}

// verbClauses reads a DEFINE VERB's or DEFINE SYNTAX's clauses.
func (r *cldReader) verbClauses(def *cldDef) error {
	e := def.entry

	for {
		r.take(',')

		if r.atStatementEnd() {
			return nil
		}

		word, line := r.symbol()

		var err error

		switch word {
		// IMAGE and ROUTINE in one definition: CONFROUTIMG, on the
		// second's line (VMS 7.1, the probe's R25).
		case "IMAGE":
			if def.routine {
				return r.syntax(vmsdef.CDUConfRoutImg, "CONFROUTIMG", line)
			}

			e.Image, err = r.stringValue()
			def.image = true

		case "ROUTINE":
			if def.image {
				return r.syntax(vmsdef.CDUConfRoutImg, "CONFROUTIMG", line)
			}

			e.Routine, _, err = r.name()
			def.routine = true

		case "SYNONYM":
			if def.kind != "VERB" {
				return r.invItemAt(word, line)
			}

			var name string

			name, line, err = r.name()
			def.synonyms = append(def.synonyms, cldName{name, line})

		case "PARAMETER":
			err = r.parameter(def)

		case "QUALIFIER":
			err = r.qualifier(def)

		case "DISALLOW":
			err = r.disallow(def, line)

		case "NODISALLOWS":
			e.NoDisallows = true

		case "NOPARAMETERS":
			e.NoParameters = true

		case "NOQUALIFIERS":
			e.NoQualifiers = true

		case "":
			return r.invItem(r.item())

		default:
			return r.invItemAt(word, line)
		}

		if err != nil {
			return err
		}
	}
}

// subClause reads the next of an entity's clauses when it is one of
// allowed, after an optional comma; "" (the position unchanged) when the
// next word is something else, the definition's next clause.
func (r *cldReader) subClause(allowed ...string) string {
	line, col := r.line, r.col

	r.take(',')

	if word := r.peekSymbol(); word != "" {
		for _, a := range allowed {
			if word == a {
				r.symbol()

				return word
			}
		}
	}

	r.line, r.col = line, col

	return ""
}

// parameter reads a PARAMETER clause, after its PARAMETER.
func (r *cldReader) parameter(def *cldDef) error {
	name, line, err := r.name()
	if err != nil {
		return err
	}

	n, convErr := strconv.Atoi(strings.TrimPrefix(name, "P"))
	if !strings.HasPrefix(name, "P") || convErr != nil || n < 1 || n > 8 || name != "P"+strconv.Itoa(n) {
		return r.syntax(vmsdef.CDUInvParm, "INVPARM", line)
	}

	p := &Parameter{Name: name, Type: TypeAny}

	var v cldValue

	for {
		word := r.subClause("DEFAULT", "LABEL", "PROMPT", "VALUE")

		switch word {
		case "":
			r.applyParameterValue(def, p, v, line)
			def.params = append(def.params, &cldParam{p: p, number: n, line: line})

			return nil

		case "DEFAULT":
			p.PresentDefault = true

		case "LABEL":
			err = r.label(&p.Label)

		case "PROMPT":
			if err = r.equals(); err == nil {
				p.Prompt, err = r.stringValue()
			}

		case "VALUE":
			v, err = r.value(true)
		}

		if err != nil {
			return err
		}
	}
}

// applyParameterValue gives p its VALUE clause's meaning: CLD's REQUIRED
// alone makes a parameter required (Part B's B.9: PROMPT doesn't), and one
// that isn't is asked for once a required one before it was; a list's
// elements may be joined by "+" unless NOCONCATENATE.
func (r *cldReader) applyParameterValue(def *cldDef, p *Parameter, v cldValue, line int) {
	if v.typeName != "" {
		p.Type, p.TypeName = TypeKeyword, v.typeName
		def.refs = append(def.refs, cldRef{name: v.typeName, line: line})
	} else if v.given && v.typ != TypeSwitch {
		p.Type = v.typ
	}

	p.Required = v.required
	p.Optional = !v.required
	p.List = v.list
	p.Joinable = v.list && !v.noConcat
	p.Default = v.def
}

// label reads a LABEL clause's "=name".
func (r *cldReader) label(dst *string) error {
	if err := r.equals(); err != nil {
		return err
	}

	name, _, err := r.name()
	*dst = name

	return err
}

// value reads a VALUE clause's optional parenthesized clauses, after its
// VALUE: CONCATENATE and NOCONCATENATE (a parameter's
// only), DEFAULT=, LIST, REQUIRED, TYPE=. DEFAULT= and REQUIRED together,
// or either twice, is CONFDEFREQ; a TYPE= naming a built-in type CDU
// doesn't have, INVTYPE.
func (r *cldReader) value(param bool) (cldValue, error) {
	v := cldValue{given: true}

	if !r.take('(') {
		return v, nil
	}

	defaultOrRequired := false

	for {
		if r.take(')') {
			return v, nil
		}

		r.take(',')

		word, at := r.symbol()

		var err error

		switch {
		case word == "LIST":
			v.list = true

		case word == "CONCATENATE" && param:
		case word == "NOCONCATENATE" && param:
			v.noConcat = true

		case word == "REQUIRED" || word == "DEFAULT":
			if defaultOrRequired {
				return v, r.syntax(vmsdef.CDUConfDefReq, "CONFDEFREQ", at)
			}

			defaultOrRequired = true

			if word == "REQUIRED" {
				v.required = true

				break
			}

			var text string

			if err = r.equals(); err == nil {
				text, err = r.stringValue()
				v.def = &Value{IsString: true, Str: text}
			}

		case word == "TYPE":
			var name string

			if err = r.equals(); err == nil {
				name, at, err = r.name()
			}

			if err != nil {
				break
			}

			if !strings.HasPrefix(name, "$") {
				v.typ, v.typeName = TypeKeyword, name

				break
			}

			t, ok := cldBuiltinTypes[name]
			if !ok {
				return v, r.syntax(vmsdef.CDUInvType, "INVTYPE", at, name)
			}

			v.typ = t

		case word == "":
			return v, r.invItem(r.item())

		default:
			return v, r.invItemAt(word, at)
		}

		if err != nil {
			return v, err
		}
	}
}

// qualifier reads a QUALIFIER clause, after its QUALIFIER.
func (r *cldReader) qualifier(def *cldDef) error {
	name, line, err := r.name()
	if err != nil {
		return err
	}

	if len(def.entry.Qualifiers) == cldMaxEntities {
		return r.invItemAt(name, line)
	}

	q := &Qualifier{Name: name}

	var v cldValue

	for {
		word := r.subClause("BATCH", "DEFAULT", "LABEL", "NEGATABLE", "NONNEGATABLE", "PLACEMENT", "SYNTAX", "VALUE")

		switch word {
		case "":
			r.applyQualifierValue(def, q, v, line)
			def.entry.Qualifiers = append(def.entry.Qualifiers, q)

			return nil

		case "BATCH":
			q.Batch = true

		case "DEFAULT":
			q.PresentDefault = true

		case "LABEL":
			err = r.label(&q.Label)

		case "NEGATABLE":
			q.NoNegate = false

		case "NONNEGATABLE":
			q.NoNegate = true

		case "PLACEMENT":
			if err = r.equals(); err != nil {
				break
			}

			place, placeLine := r.symbol()

			switch place {
			case "GLOBAL":
				q.Placement = PlaceGlobal
			case "LOCAL":
				q.Placement = PlaceLocal
			case "POSITIONAL":
				q.Placement = PlacePositional
			case "":
				err = r.invItem(r.item())
			default:
				err = r.invItemAt(place, placeLine)
			}

		case "SYNTAX":
			if err = r.equals(); err == nil {
				var at int

				q.Syntax, at, err = r.name()
				def.refs = append(def.refs, cldRef{name: q.Syntax, syntax: true, line: at})
			}

		case "VALUE":
			v, err = r.value(false)
		}

		if err != nil {
			return err
		}
	}
}

// applyQualifierValue gives q its VALUE clause's meaning: without one,
// q takes no value; with one, a value of its type (untyped, any), which
// may be left out unless REQUIRED (Part B's B.2, 7).
func (r *cldReader) applyQualifierValue(def *cldDef, q *Qualifier, v cldValue, line int) {
	if !v.given {
		return
	}

	q.Type = TypeAny

	if v.typeName != "" {
		q.Type, q.TypeName = TypeKeyword, v.typeName
		def.refs = append(def.refs, cldRef{name: v.typeName, line: line})
	} else if v.typ != TypeSwitch {
		q.Type = v.typ
	}

	q.ValueOptional = !v.required
	q.List = v.list
	q.Default = v.def
}

// typeClauses reads a DEFINE TYPE's KEYWORD clauses.
func (r *cldReader) typeClauses(def *cldDef) error {
	for {
		r.take(',')

		if r.atStatementEnd() {
			return nil
		}

		word, line := r.symbol()

		switch word {
		case "KEYWORD":
			if err := r.keyword(def); err != nil {
				return err
			}

		case "":
			return r.invItem(r.item())

		default:
			return r.invItemAt(word, line)
		}
	}
}

// keyword reads a KEYWORD clause, after its KEYWORD. A CLD keyword can't
// be negated unless NEGATABLE, the other way from a qualifier.
func (r *cldReader) keyword(def *cldDef) error {
	name, line, err := r.name()
	if err != nil {
		return err
	}

	if len(def.typ.Keywords) == cldMaxEntities {
		return r.invItemAt(name, line)
	}

	kw := &Keyword{Name: name, NoNegate: true}

	var v cldValue

	for {
		word := r.subClause("DEFAULT", "LABEL", "NEGATABLE", "NONNEGATABLE", "SYNTAX", "VALUE")

		switch word {
		case "":
			if v.given {
				kw.ValueType = TypeAny

				if v.typeName != "" {
					kw.ValueType, kw.ValueTypeName = TypeKeyword, v.typeName
					def.refs = append(def.refs, cldRef{name: v.typeName, line: line})
				} else if v.typ != TypeSwitch {
					kw.ValueType = v.typ
				}

				kw.ValueRequired, kw.ValueList, kw.ValueDefault = v.required, v.list, v.def
			}

			def.typ.Keywords = append(def.typ.Keywords, kw)

			return nil

		case "DEFAULT":
			kw.PresentDefault = true

		case "LABEL":
			err = r.label(&kw.Label)

		case "NEGATABLE":
			kw.NoNegate = false

		case "NONNEGATABLE":
			kw.NoNegate = true

		case "SYNTAX":
			if err = r.equals(); err == nil {
				var at int

				kw.Syntax, at, err = r.name()
				def.refs = append(def.refs, cldRef{name: kw.Syntax, syntax: true, line: at})
			}

		case "VALUE":
			v, err = r.value(false)
		}

		if err != nil {
			return err
		}
	}
}

// disallow reads a DISALLOW clause's expression, after its DISALLOW (on
// line `line`), by the CDU manual's operators (disallow.go's grammar),
// and keeps it for when the file's definitions are all read.
func (r *cldReader) disallow(def *cldDef, line int) error {
	var words []string

	if err := r.disallowOr(&words); err != nil {
		return err
	}

	d, err := parseDisallow(strings.Join(words, " "), false)
	if err != nil {
		return r.invItemAt(strings.Join(words, " "), line)
	}

	d.Conflict = true
	def.disallows = append(def.disallows, cldDisallow{d: d, line: line})

	return nil
}

func (r *cldReader) disallowOr(words *[]string) error {
	return r.disallowBinary(words, "OR", r.disallowAnd)
}

func (r *cldReader) disallowAnd(words *[]string) error {
	return r.disallowBinary(words, "AND", r.disallowUnary)
}

func (r *cldReader) disallowBinary(words *[]string, op string, operand func(*[]string) error) error {
	if err := operand(words); err != nil {
		return err
	}

	for r.peekSymbol() == op {
		r.symbol()
		*words = append(*words, op)

		if err := operand(words); err != nil {
			return err
		}
	}

	return nil
}

func (r *cldReader) disallowUnary(words *[]string) error {
	switch word := r.peekSymbol(); word {
	case "NOT":
		r.symbol()
		*words = append(*words, word)

		return r.disallowUnary(words)

	case "NEG":
		r.symbol()
		*words = append(*words, word)

		return r.disallowEntity(words)

	case "ANY2":
		r.symbol()
		*words = append(*words, word, "(")

		if !r.take('(') {
			return r.invItem(r.item())
		}

		for {
			if err := r.disallowOr(words); err != nil {
				return err
			}

			if !r.take(',') {
				break
			}

			*words = append(*words, ",")
		}

		if !r.take(')') {
			return r.invItem(r.item())
		}

		*words = append(*words, ")")

		return nil
	}

	if r.take('(') {
		*words = append(*words, "(")

		if err := r.disallowOr(words); err != nil {
			return err
		}

		if !r.take(')') {
			return r.invItem(r.item())
		}

		*words = append(*words, ")")

		return nil
	}

	return r.disallowEntity(words)
}

// disallowEntity reads an entity: a name or label, a keyword path of them
// joined by ".", after an optional definition path "<name>".
func (r *cldReader) disallowEntity(words *[]string) error {
	var b strings.Builder

	if r.take('<') {
		name, _, err := r.name()
		if err != nil {
			return err
		}

		if !r.take('>') {
			return r.invItem(r.item())
		}

		b.WriteString("<" + name + ">")
	}

	for {
		name, _, err := r.name()
		if err != nil {
			return err
		}

		b.WriteString(name)

		if r.lines[r.line][r.col:] == "" || r.lines[r.line][r.col] != '.' {
			break
		}

		r.col++
		b.WriteByte('.')
	}

	*words = append(*words, b.String())

	return nil
}

// --- the checks once the file is read, and the grammar ---

// build makes the file's grammar from its definitions, recording what
// CDU's checks find wrong (r.errors).
func (r *cldReader) build() *Grammar {
	name := r.table.Module
	if name == "" {
		name = "CLD"
	}

	g := newGrammar(name)
	g.cld = true

	syntaxes := map[string]bool{}

	for _, def := range r.defs {
		switch {
		case def.typ != nil:
			g.types[def.typ.Name] = def.typ
		case def.kind == "SYNTAX":
			syntaxes[def.entry.Name] = true
		}
	}

	r.separateSyntaxes()

	for _, def := range r.defs {
		for _, ref := range def.refs {
			if ref.syntax && !syntaxes[ref.name] {
				r.check(vmsdef.CDUUndefSyntax, "UNDEFSYNTAX", ref.line, ref.name)
			} else if _, ok := g.types[ref.name]; !ref.syntax && !ok {
				r.check(vmsdef.CDUUndefType, "UNDEFTYPE", ref.line, ref.name)
			}
		}

		if def.entry == nil {
			continue
		}

		r.buildEntry(g, def)
	}

	if len(r.errors) > 0 {
		return nil
	}

	// The DISALLOWs are resolved once everything else is (a keyword path
	// goes through the types, a definition path into another entry), each
	// by itself, so one naming nothing is a message about its line.
	saved := map[*Entry][]*Disallow{}

	for _, e := range g.entries {
		saved[e], e.Disallows = e.Disallows, nil
	}

	if err := g.validate(); err != nil {
		// CDU's own checks above find what validate would refuse.
		r.check(vmsdef.CDUPathUnres, "PATHUNRES", 1, err.Error())

		return nil
	}

	for _, def := range r.defs {
		if def.entry == nil {
			continue
		}

		for _, cd := range def.disallows {
			if err := g.resolveDisallow(def.entry, cd.d); err != nil {
				r.check(vmsdef.CDUPathUnres, "PATHUNRES", cd.line, disallowReference(err, cd.d.Text))
			}
		}

		def.entry.Disallows = saved[def.entry]
	}

	return g
}

// buildEntry adds a DEFINE VERB's or DEFINE SYNTAX's entry to g: its
// parameters in their order, a verb's synonyms, and CDU's checks of them
// and of its IMAGE and ROUTINE.
func (r *cldReader) buildEntry(g *Grammar, def *cldDef) {
	e := def.entry

	sort.SliceStable(def.params, func(i, j int) bool { return def.params[i].number < def.params[j].number })

	optional := false

	for i, cp := range def.params {
		// A parameter defined twice: VMS 7.1 took the file (the probe's
		// R22); here the later definition stands (unconfirmed: which VMS
		// kept wasn't asked).
		if i+1 < len(def.params) && def.params[i+1].number == cp.number {
			continue
		}

		if cp.p.Required && optional {
			r.check(vmsdef.CDUInvReqParm, "INVREQPARM", cp.line)
		}

		optional = optional || !cp.p.Required
		e.Parameters = append(e.Parameters, cp.p)
	}

	switch {
	case def.routine && !r.opts.Object:
		r.check(vmsdef.CDUInvRout, "INVROUT", def.line)
	case def.image && !def.routine && r.opts.Object:
		r.check(vmsdef.CDURoutReq, "ROUTREQ", def.line)
	case !def.image && !r.opts.Object && e.IsVerb:
		// No IMAGE: SYS$SYSTEM:verb.EXE (the CDU manual), which the
		// image's defaults give the name.
		e.Image = e.Name
	}

	for _, cd := range def.disallows {
		e.Disallows = append(e.Disallows, cd.d)
	}

	g.entries[e.Name] = e

	if e.IsVerb {
		g.verbOrder = append(g.verbOrder, e)
	}

	for _, s := range def.synonyms {
		syn := &Entry{Name: s.name, IsVerb: true, Alias: e.Name}
		g.entries[s.name] = syn
		g.verbOrder = append(g.verbOrder, syn)
	}
}

// disallowReference is the entity a DISALLOW's refusal (err, from
// resolveDisallow) names, or text when it names none.
func disallowReference(err error, text string) string {
	var ve vmserrors.VMSError
	if errors.As(err, &ve) && len(ve.Arguments) == 2 {
		if ref, ok := ve.Arguments[1].(string); ok {
			return ref
		}
	}

	return text
}

// syntaxSuffix makes the key a syntax is kept under when a verb has its
// name.
const syntaxSuffix = "$SYNTAX"

// separateSyntaxes gives a syntax whose name a verb or synonym also has a
// name of its own in the grammar, its name and syntaxSuffix, and each
// SYNTAX= naming it that name: VMS keeps syntaxes apart from verbs (it
// took XF5 as both, its /S changing to the syntax: the probe's R24), where
// the grammar keeps both in one table. A SYNTAX= names only a syntax.
func (r *cldReader) separateSyntaxes() {
	verbs := map[string]bool{}

	for _, def := range r.defs {
		if def.kind != "VERB" {
			continue
		}

		verbs[def.entry.Name] = true

		for _, syn := range def.synonyms {
			verbs[syn.name] = true
		}
	}

	renamed := map[string]string{}

	for _, def := range r.defs {
		if def.kind == "SYNTAX" && verbs[def.entry.Name] {
			renamed[def.entry.Name] = def.entry.Name + syntaxSuffix
			def.entry.Name += syntaxSuffix
		}
	}

	if len(renamed) == 0 {
		return
	}

	for _, def := range r.defs {
		if def.entry != nil {
			for _, q := range def.entry.Qualifiers {
				if to, ok := renamed[q.Syntax]; ok {
					q.Syntax = to
				}
			}
		}

		if def.typ != nil {
			for _, k := range def.typ.Keywords {
				if to, ok := renamed[k.Syntax]; ok {
					k.Syntax = to
				}
			}
		}
	}
}
