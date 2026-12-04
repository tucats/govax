package dclshell

import (
	"errors"
	"fmt"
	"github.com/tucats/govax/internal/dcl"
	"sort"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/vmserrors"
)

// DCL symbols and foreign commands (docs/planning/PHASE-34.md, 2026-10-04).
//
// A DCL symbol is a name for a string, defined at the console prompt by
// an assignment statement:
//
//	FORTH :== $DUA0:[000000]FORTH.EXE
//	DIR*ECTORY :== DIRECTORY/SIZE
//	GREETING == "Hello there"
//
// When a command's first word is a symbol, DCL replaces the word with the
// symbol's value before reading the command (DCL User's Guide, "Symbol
// Substitution"). A value that starts with "$" makes the symbol a foreign
// command: the rest of the value names an image, which runs as RUN would
// run it, and the rest of the command line is the text the image reads
// with LIB$GET_FOREIGN. Any other value is the start of a command, so a
// symbol is also an abbreviation or an alias for a command.
//
// These are not the machine's symbol table (symbols.go, which ASM and
// EXAMINE use, and the debugger's SHOW SYMBOL and CANCEL SYMBOL show and
// remove): they're a separate table, as DCL's symbols are separate from
// an image's.
//
// What's here, and what isn't:
//
//   - ":=" and ":==" assign a string: the rest of the line, with DCL's
//     usual treatment (dclText). "=" and "==" assign an expression's
//     value, an integer or a string (dclexpr.go).
//   - DCL has local (":=", "=") and global (":==", "==") symbols, kept in
//     separate tables (dclSymbolTable): one global table, and a local
//     table for each command level. The terminal is level 0, and each
//     command procedure (@file, procedure.go) runs a level deeper, its
//     local symbols, P1 to P8 among them, gone when it ends.
//   - An "*" in the name, as in "DIR*ECTORY", marks how short an
//     abbreviation of the name still means the symbol.
//   - DELETE/SYMBOL [/LOCAL | /GLOBAL] [/ALL] [name] removes one, or all
//     of a table's.
//   - DCL defaults a foreign command's image to SYS$SYSTEM:; the console
//     finds it as RUN finds an image instead (unconfirmed nuance: govax
//     has no SYS$SYSTEM to default to).
//   - SHOW SYMBOL [/LOCAL | /GLOBAL] [/ALL] [name] shows them
//     (ShowDCLSymbols), as DCL's SHOW SYMBOL does.
//   - Symbol substitution ('SYMBOL', ''SYMBOL' in quotes, and &SYMBOL)
//     is in dclsubst.go.

// dclSymbol is one DCL symbol.
type dclSymbol struct {
	// name is the symbol's full name, uppercase, without any "*".
	name string

	// minLength is the length of the shortest abbreviation of name that
	// means this symbol: where an "*" was, or all of name.
	minLength int

	// value is the string the symbol stands for.
	value string

	// global says it was assigned with ":==" or "==", so it's in the
	// global table, not a local one (":=" or "="); SHOW SYMBOL shows
	// which by its "==" or "=".
	global bool

	// integer says "=" or "==" gave it an integer value, which SHOW
	// SYMBOL shows as a number, not a string.
	integer bool

	// context is the type of context a context symbol stands for
	// (F$CONTEXT's, "PROCESS_CONTEXT", dcllexcontext.go), whose number
	// is its value; "" for any other symbol.
	context string
}

// dclSymbols is one table of DCL symbols, by full name.
type dclSymbols map[string]dclSymbol

// dclSymbolTable is a command interpreter's DCL symbols: the global
// table, and the local table of each command level. levels[0] is the
// interactive level (the terminal's); a command procedure runs one
// level deeper (push and pop), and its local symbols go when it ends. A name is looked
// up in the current level's local table, then the levels outside it, and
// then the global table (DCL User's Guide, "Symbol Tables"). The zero
// value is an empty table, ready to use.
type dclSymbolTable struct {
	// global is the global symbol table.
	global dclSymbols

	// levels are the local symbol tables, outermost (the interactive
	// level) first; the last is the current command level's.
	levels []dclSymbols
}

// symbolScope is which of a dclSymbolTable's tables a SHOW SYMBOL or
// DELETE/SYMBOL is about: /LOCAL's, /GLOBAL's, or (neither qualifier)
// the command's default.
type symbolScope int

const (
	// scopeDefault is neither /LOCAL nor /GLOBAL.
	scopeDefault symbolScope = iota

	// scopeLocal is /LOCAL: the current command level's local table.
	scopeLocal

	// scopeGlobal is /GLOBAL: the global table.
	scopeGlobal
)

// push starts a new command level's local table, empty, for a command
// procedure (procedure.go); pop ends it. Only the input stack pushes and
// pops, so the symbol levels above level 0 are its levels, one for one.
func (t *dclSymbolTable) push() {
	t.local()
	t.levels = append(t.levels, dclSymbols{})
}

// pop discards the current command level's local table, and every
// symbol in it. Level 0's, the terminal's, is never popped.
func (t *dclSymbolTable) pop() {
	if len(t.levels) > 1 {
		t.levels = t.levels[:len(t.levels)-1]
	}
}

// local returns the current command level's local table, making the
// interactive level's if there's none yet.
func (t *dclSymbolTable) local() dclSymbols {
	if len(t.levels) == 0 {
		t.levels = []dclSymbols{{}}
	}

	return t.levels[len(t.levels)-1]
}

// globals returns the global table, making it if there's none yet.
func (t *dclSymbolTable) globals() dclSymbols {
	if t.global == nil {
		t.global = dclSymbols{}
	}

	return t.global
}

// searchOrder returns the tables a name is looked up in, in order: the
// local tables from the current level out, then the global table.
func (t *dclSymbolTable) searchOrder() []dclSymbols {
	tables := make([]dclSymbols, 0, len(t.levels)+1)

	for i := len(t.levels) - 1; i >= 0; i-- {
		tables = append(tables, t.levels[i])
	}

	return append(tables, t.global)
}

// lookup returns the symbol word means, searching the tables in DCL's
// order (searchOrder).
func (t *dclSymbolTable) lookup(word string) (dclSymbol, bool) {
	for _, table := range t.searchOrder() {
		if sym, ok := table.lookup(word); ok {
			return sym, true
		}
	}

	return dclSymbol{}, false
}

// numericSymbol is the machine's Hooks.DCLSymbol, which PRINT's
// expressions ask about a name before the machine's symbol table: the
// value of the DCL symbol name means, if it's an integer or a string
// holding a number (with an optional sign, as DCL reads one). A string
// that isn't a number (a foreign command, "TRUE") isn't taken, so it
// can't hide a machine symbol of the same name.
func (c *Interpreter) numericSymbol(name string) (uint32, bool) {
	sym, ok := c.dclSymbols.lookup(name)
	if !ok {
		return 0, false
	}

	if sym.integer {
		return uint32(sym.dclValue().Int()), true
	}

	text := strings.TrimSpace(sym.value)
	negative := strings.HasPrefix(text, "-")

	if negative || strings.HasPrefix(text, "+") {
		text = strings.TrimSpace(text[1:])
	}

	n, ok := parseDCLNumber(text)
	if !ok {
		return 0, false
	}

	if negative {
		n = -n
	}

	return n, true
}

// lookup returns the symbol word names: the one whose full name it is, or
// else the one it's an allowed abbreviation of.
func (t dclSymbols) lookup(word string) (dclSymbol, bool) {
	word = strings.ToUpper(word)

	if sym, ok := t[word]; ok {
		return sym, true
	}

	// Names are checked in order, so that which symbol an abbreviation
	// means never depends on map order.
	names := make([]string, 0, len(t))
	for name := range t {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		sym := t[name]
		if len(word) >= sym.minLength && strings.HasPrefix(name, word) {
			return sym, true
		}
	}

	return dclSymbol{}, false
}

// DCLSymbol returns the value of the DCL symbol name means, and whether
// there is one.
func (c *Interpreter) DCLSymbol(name string) (string, bool) {
	sym, ok := c.dclSymbols.lookup(name)

	return sym.value, ok
}

// dclSymbolLine handles line if it's a symbol assignment, a DELETE/SYMBOL,
// or (with verbSymbol) a command whose first word is a DCL symbol,
// reporting whether it was one of those. An alias's value takes the
// symbol's place, and the line goes on through the second phase, its
// first word not looked up again and its apostrophes not substituted
// (the User's Manual's EXEC example, 12.13.4).
func (c *Interpreter) dclSymbolLine(line string, verbSymbol bool) (bool, error) {
	if name, op, value, ok := splitAssignment(line); ok {
		return true, c.AssignSymbol(name, op, value)
	}

	// NAME[a,b] = ..., a field of the symbol (dclfield.go).
	if name, field, op, value, ok := splitFieldAssignment(line); ok {
		return true, c.assignField(name, field, op, value)
	}

	verb, rest := readCommandVerb(line)

	if isDeleteSymbol(verb, rest) {
		return true, c.deleteSymbols(rest)
	}

	if !verbSymbol {
		return false, nil
	}

	sym, ok := c.dclSymbols.lookup(verb)
	if !ok {
		return false, nil
	}

	if image, foreign := strings.CutPrefix(sym.value, "$"); foreign {
		// DCL doesn't parse a foreign command: its image is told the last
		// command DCL parsed, with the foreign command's own $LINE
		// (dcl.ForeignQuery).
		c.command = dcl.ForeignQuery(c.command, image+rest)

		return true, c.runSystemImage(image, rest)
	}

	return true, c.dispatchParsed(sym.value+rest, false)
}

// runForeign runs a foreign command: the image named by spec (a symbol's
// value after its "$"), given the rest of the command line, after DCL's
// treatment of it, as its command text.
func (c *Interpreter) runForeign(spec, rest string) error {
	spec = strings.Trim(strings.TrimSpace(spec), `"`)
	if spec == "" {
		return vmserrors.New(vmserrors.CLI_NOFILE)
	}

	if err := c.leaveControlY(false); err != nil {
		return err
	}

	// MCR AUTHORIZE is govax's AUTHORIZE, in Go (authorize.go).
	if builtinUtility(spec, true) {
		return c.Authorize(rest)
	}

	opts := machine.RunOptions{RunInits: c.machine.DefaultRunInits(), CommandLine: dclText(rest, true)}

	defer func() { c.imageRan = true }()

	return c.Run(spec, opts)
}

// splitAssignment splits line, if it's a symbol assignment, into the
// symbol's name (as written, "*" and all), the operator (":=", ":==",
// "=", or "=="), and the text after the operator.
func splitAssignment(line string) (name, op, value string, ok bool) {
	i := 0
	for i < len(line) && isDCLSymbolChar(line[i]) {
		i++
	}

	name = line[:i]
	if name == "" || !isDCLSymbolStart(name[0]) {
		return "", "", "", false
	}

	rest := strings.TrimLeft(line[i:], " \t")

	for _, o := range []string{":==", ":=", "==", "="} {
		if strings.HasPrefix(rest, o) {
			return name, o, rest[len(o):], true
		}
	}

	return "", "", "", false
}

// isDCLSymbolStart reports whether ch can start a symbol name: a letter, "$",
// or "_".
func isDCLSymbolStart(ch byte) bool {
	return ch == '$' || ch == '_' || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
}

// isDCLSymbolChar reports whether ch can be in a symbol name as written: a
// letter, digit, "$", "_", or the "*" that marks an abbreviation.
func isDCLSymbolChar(ch byte) bool {
	return isDCLSymbolStart(ch) || (ch >= '0' && ch <= '9') || ch == '*'
}

// AssignSymbol defines (or redefines) the symbol written as name in the
// console's table.
func (c *Interpreter) AssignSymbol(name, op, text string) error {
	return c.dclSymbols.assignIn(c, name, op, text)
}

// assign defines (or redefines) the symbol written as name in t, with
// operator op and the text after it (see splitAssignment), for a command
// interpreter with no console (a subprocess's): see assignIn.
func (t *dclSymbolTable) assign(name, op, text string) error {
	return t.assignIn(nil, name, op, text)
}

// assignIn defines (or redefines) the symbol written as name in t, with
// operator op and the text after it (see splitAssignment): in the global
// table for ":==" or "==", otherwise in the current level's local table.
// A local and a global symbol may have the same name; the local one is
// found first. ":=" and ":==" assign the text as a string, by DCL's rules
// (dclText); "=" and "==" assign the value of the text as an expression
// (dclexpr.go), with c, if not nil, as the console its lexical functions
// ask about the system.
func (t *dclSymbolTable) assignIn(c *Interpreter, name, op, text string) error {
	full := strings.ToUpper(strings.Replace(name, "*", "", 1))
	if strings.Contains(full, "*") {
		return vmserrors.New(vmserrors.CLI_EXPSYN, name)
	}

	minLength := len(full)
	if star := strings.IndexByte(name, '*'); star > 0 {
		minLength = star
	}

	var (
		value dclValue
		after error
	)

	// In an expression, an &NAME is replaced by its value, after the
	// text is uppercased (dclsubst.go); in a string, it isn't (VMS
	// 7.3's run of testdata/dcl50). An expression followed by a stray
	// ")" is assigned, and then reported (trailingDelimiter).
	if strings.HasPrefix(op, ":") {
		value = dclString(dclText(text, false))
	} else {
		text = t.substituteAmpersands(upcaseOutsideQuotes(text), false)

		v, err := evaluateDCLExpression(text, t, c)

		var trailing trailingDelimiter

		switch {
		case errors.As(err, &trailing):
			v, after = trailing.value, err
		case err != nil:
			return err
		}

		value = v
	}

	global := strings.HasSuffix(op, "==")

	table := t.local()
	if global {
		table = t.globals()
	}

	table[full] = dclSymbol{name: full, minLength: minLength, value: value.String(), global: global, integer: value.integer}

	return after
}

// setContext makes the symbol word names a context symbol of the type
// kind, its value the context's number id, in the table it is in, or as
// a new local symbol when there's none (F$CONTEXT). An empty kind makes
// it an ordinary string symbol again, "".
func (t *dclSymbolTable) setContext(word, kind string, id int32) {
	value := dclString("")
	if kind != "" {
		value = dclInteger(id)
	}

	for _, table := range t.searchOrder() {
		if sym, ok := table.lookup(word); ok {
			sym.value, sym.integer, sym.context = value.String(), value.integer, kind
			table[sym.name] = sym

			return
		}
	}

	name := strings.ToUpper(word)
	t.local()[name] = dclSymbol{name: name, minLength: len(name), value: value.String(), integer: value.integer, context: kind}
}

// quotedString reads the quoted string text starts with, returning its
// contents (a doubled quote inside it is one quote), the length of text
// it took up, and whether it was closed.
func quotedString(text string) (string, int, bool) {
	var b strings.Builder

	for i := 1; i < len(text); i++ {
		if text[i] != '"' {
			b.WriteByte(text[i])

			continue
		}

		if i+1 < len(text) && text[i+1] == '"' {
			b.WriteByte('"')

			i++

			continue
		}

		return b.String(), i + 1, true
	}

	return "", len(text), false
}

// dclText is DCL's treatment of the text of a command's parameters, or of
// a string assignment's value: outside quotes, letters are uppercased,
// each run of blanks and tabs becomes one blank, and a "!" starts a
// comment that ends the text; leading and trailing blanks are dropped.
// Quoted text is kept as written. keepQuotes keeps the quotes themselves
// (a foreign command's text, which the image parses); otherwise they're
// removed, and a doubled quote inside them is one quote (a string
// assignment's value).
//
// Unconfirmed against VMS: that a foreign command's text keeps its quotes
// and its quoted text's case, as LIB$GET_FOREIGN returns it.
func dclText(text string, keepQuotes bool) string {
	var b strings.Builder

	quoted, blank := false, false

	for i := 0; i < len(text); i++ {
		ch := text[i]

		if !quoted {
			if ch == ' ' || ch == '\t' {
				blank = true

				continue
			}

			if ch == '!' {
				break
			}

			if blank && b.Len() > 0 {
				b.WriteByte(' ')
			}

			blank = false
		}

		switch {
		case ch == '"' && quoted && i+1 < len(text) && text[i+1] == '"':
			// A doubled quote inside quotes is a quote.
			if keepQuotes {
				b.WriteString(`""`)
			} else {
				b.WriteByte('"')
			}

			i++

		case ch == '"':
			quoted = !quoted

			if keepQuotes {
				b.WriteByte(ch)
			}

		case !quoted && ch >= 'a' && ch <= 'z':
			b.WriteByte(ch - ('a' - 'A'))

		default:
			b.WriteByte(ch)
		}
	}

	return b.String()
}

// isDeleteSymbol reports whether a command whose verb and rest these are
// is DELETE/SYMBOL: the verb an abbreviation of DELETE (at least "DEL"),
// followed by /SYMBOL (at least "/SY").
func isDeleteSymbol(verb, rest string) bool {
	v := strings.ToUpper(verb)
	if len(v) < 3 || !strings.HasPrefix("DELETE", v) {
		return false
	}

	qual := strings.ToUpper(strings.TrimLeft(rest, " \t"))
	if !strings.HasPrefix(qual, "/") {
		return false
	}

	word, _, _ := strings.Cut(qual[1:], "/")
	word, _, _ = strings.Cut(word, " ")

	return len(word) >= 2 && strings.HasPrefix("SYMBOL", word)
}

// deleteSymbols is DELETE/SYMBOL: rest is its qualifiers and the name of
// the symbol to delete.
func (c *Interpreter) deleteSymbols(rest string) error {
	return c.dclSymbols.delete(rest)
}

// symbolCommand is what SHOW SYMBOL's and DELETE/SYMBOL's qualifiers and
// parameter say: the table (/LOCAL or /GLOBAL), /ALL, and the name.
type symbolCommand struct {
	scope symbolScope
	all   bool
	name  string
}

// parseSymbolCommand reads the qualifiers and the symbol name of a SHOW
// SYMBOL or DELETE/SYMBOL command line (its text after the verb), as
// DCL does: each qualifier may be abbreviated to its first letter,
// /SYMBOL (DELETE's) to two. A qualifier it doesn't know, a second name,
// or /LOCAL with /GLOBAL is CLI_EXPSYN.
func parseSymbolCommand(rest string) (symbolCommand, error) {
	var cmd symbolCommand

	local, global := false, false

	for _, field := range strings.Fields(strings.ReplaceAll(rest, "/", " /")) {
		word, isQualifier := strings.CutPrefix(strings.ToUpper(field), "/")

		switch {
		case !isQualifier && cmd.name == "":
			cmd.name = strings.ToUpper(field)
		case !isQualifier:
			return cmd, vmserrors.New(vmserrors.CLI_EXPSYN, field)
		case word != "" && strings.HasPrefix("LOCAL", word):
			local = true
		case word != "" && strings.HasPrefix("GLOBAL", word):
			global = true
		case word != "" && strings.HasPrefix("ALL", word):
			cmd.all = true
		case len(word) >= 2 && strings.HasPrefix("SYMBOL", word):
			// DELETE's /SYMBOL.
		default:
			return cmd, vmserrors.New(vmserrors.CLI_EXPSYN, field)
		}
	}

	switch {
	case local && global:
		return cmd, vmserrors.New(vmserrors.CLI_EXPSYN, "/LOCAL/GLOBAL")
	case local:
		cmd.scope = scopeLocal
	case global:
		cmd.scope = scopeGlobal
	}

	return cmd, nil
}

// delete is DELETE/SYMBOL on t, given the command's text after the verb
// (rest). The table is the current level's local one unless /GLOBAL says
// the global one (DCL's default is /LOCAL). The name may be any
// abbreviation the symbol allows; /ALL, with no name, deletes every
// symbol in the table. Unconfirmed against VMS: that a name given with
// /ALL is an error (CLI_EXPSYN).
func (t *dclSymbolTable) delete(rest string) error {
	cmd, err := parseSymbolCommand(rest)
	if err != nil {
		return err
	}

	table := t.local()
	if cmd.scope == scopeGlobal {
		table = t.globals()
	}

	switch {
	case cmd.all && cmd.name != "":
		return vmserrors.New(vmserrors.CLI_EXPSYN, cmd.name)
	case cmd.all:
		clear(table)

		return nil
	case cmd.name == "":
		return vmserrors.New(vmserrors.CLI_MISSINGPARAMETER, "symbol")
	}

	sym, ok := table.lookup(cmd.name)
	if !ok {
		return vmserrors.New(vmserrors.CLI_UNDSYM)
	}

	delete(table, sym.name)

	return nil
}

// clone returns a copy of t, every table of it: what a spawned
// subprocess's CLI starts with (subcli.go), as LIB$SPAWN copies both
// the local and the global symbols. The subprocess starts at its own
// interactive level, so the local symbols of every level are copied
// into its one level, an inner level's replacing an outer one's.
func (t *dclSymbolTable) clone() dclSymbolTable {
	c := dclSymbolTable{global: dclSymbols{}, levels: []dclSymbols{{}}}

	for name, sym := range t.global {
		c.global[name] = sym
	}

	for _, level := range t.levels {
		for name, sym := range level {
			c.levels[0][name] = sym
		}
	}

	return c
}

// showDCLSymbols is the console's SHOW SYMBOL, as DCL's: cmd is the
// command's qualifiers and symbol name (see show). Each symbol is a line
//
//	FO*RTH == "$DUA0:[TOOLS]FORTH.EXE"
//	COUNT = 42   Hex = 0000002A  Octal = 00000000052
//
// "==" is a global symbol's, "=" a local one's, and an "*" marks the
// shortest abbreviation. A quote in a string value is shown as it is, not
// doubled (the User's Manual's PROMPT example, 12.6.1). $STATUS and
// $SEVERITY are global symbols too (dclstatus.go).
// Unconfirmed against VMS: the integer line's spacing.
func (c *Interpreter) showDCLSymbols(cmd symbolCommand) error {
	shown, err := c.dclSymbols.show(cmd)
	if err != nil {
		return err
	}

	// SHOW SYMBOL leaves $STATUS alone when it succeeds (the User's
	// Manual, 13.15), so SHOW SYMBOL $SEVERITY after SHOW SYMBOL $STATUS
	// shows the same command's.
	c.keepStatus()

	for _, sym := range shown {
		c.Printf("%s\n", sym.showLine())
	}

	return nil
}

// show returns the symbols SHOW SYMBOL shows for cmd, by DCL's rules:
//
//   - A name (or an abbreviation the symbol allows) is looked up in the
//     table /LOCAL or /GLOBAL names, or, with neither, in DCL's search
//     order (the local tables from the current level out, then the
//     global table); the first symbol found is shown.
//   - A name with the wildcards "*" and "%" shows every symbol it
//     matches in that table, or, with neither qualifier, in the current
//     level's local table and then the global table, each in name order.
//   - /ALL shows every symbol in the table /LOCAL or /GLOBAL names, the
//     current level's local table with neither; a name given too limits
//     it to the symbols the name matches.
//
// A name that finds nothing is CLI_UNDSYM; no name and no /ALL is
// CLI_MISSINGPARAMETER. /ALL of an empty table shows nothing.
// Unconfirmed against VMS: which tables a wildcard name searches with
// neither qualifier (the outer levels' local tables aren't searched),
// and that a name may be given with /ALL.
func (t *dclSymbolTable) show(cmd symbolCommand) ([]dclSymbol, error) {
	var tables []dclSymbols

	switch cmd.scope {
	case scopeLocal:
		tables = []dclSymbols{t.local()}
	case scopeGlobal:
		tables = []dclSymbols{t.global}
	case scopeDefault:
		switch {
		case cmd.all:
			tables = []dclSymbols{t.local()}
		case lnm.HasWildcards(cmd.name):
			tables = []dclSymbols{t.local(), t.global}
		default:
			tables = t.searchOrder()
		}
	}

	if cmd.name == "" && !cmd.all {
		return nil, vmserrors.New(vmserrors.CLI_MISSINGPARAMETER, "symbol")
	}

	var shown []dclSymbol

	if cmd.all || lnm.HasWildcards(cmd.name) {
		for _, table := range tables {
			shown = append(shown, table.matching(cmd.name)...)
		}
	} else {
		for _, table := range tables {
			if sym, ok := table.lookup(cmd.name); ok {
				shown = []dclSymbol{sym}

				break
			}
		}
	}

	if len(shown) == 0 && cmd.name != "" {
		return nil, vmserrors.New(vmserrors.CLI_UNDSYM)
	}

	return shown, nil
}

// matching returns the symbols in t whose names pattern (in upper case,
// with VMS wildcards) matches, every one for an empty pattern, in name
// order.
func (t dclSymbols) matching(pattern string) []dclSymbol {
	var shown []dclSymbol

	for _, sym := range t {
		if pattern == "" || lnm.Match(pattern, sym.name) {
			shown = append(shown, sym)
		}
	}

	sort.Slice(shown, func(i, j int) bool { return shown[i].name < shown[j].name })

	return shown
}

// showLine is sym's line in SHOW SYMBOL.
func (sym dclSymbol) showLine() string {
	name := sym.name
	if sym.minLength < len(name) {
		name = name[:sym.minLength] + "*" + name[sym.minLength:]
	}

	op := "="
	if sym.global {
		op = "=="
	}

	if sym.integer {
		v, _ := strconv.ParseInt(sym.value, 10, 32)

		return fmt.Sprintf("  %s %s %d   Hex = %08X  Octal = %011o", name, op, v, uint32(v), uint32(v))
	}

	return fmt.Sprintf("  %s %s \"%s\"", name, op, sym.value)
}
