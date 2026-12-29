package termscript

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// This file is the expander (docs/planning/PHASE-176 - script
// language.md, Decisions 2 to 4 and 9 to 10). Some of a script's
// constructs shape the script before it runs: INCLUDE, PROCEDURE and its
// calls, FOR, REPEAT, and IF. The expander carries them out when the
// script is loaded, so what Run sees is the same flat list of Statements
// a script without them gives. Everything is therefore checked before
// anything boots, and the list is exactly what will be typed.
//
// It works in two passes:
//
//  1. collect reads the script and every file it includes. It checks that
//     each block is closed by its END (checkBlocks), records each
//     PROCEDURE's body without expanding it, and keeps the main script's
//     other lines.
//  2. expandLines walks those lines. A FOR, REPEAT, or IF is carried out
//     on its body; a line naming a procedure is a call, whose body is
//     expanded in turn with the call's arguments; any other line is an
//     ordinary statement, read by parseLine.
//
// Before a line is read in pass 2, each <$name> in it is replaced by the
// value of the procedure parameter or FOR variable of that name (subst).
// <$1> to <$9>, WAIT MATCH's groups, and the names WAIT MATCH's INTO
// gives, are left for the run.

// The targets a script can test with IF TARGET (Decision 9): govax
// itself, or a real VMS however it is reached (Decision 17).
const (
	TargetGovax = "GOVAX"
	TargetVMS   = "VMS"
)

// maxExpanded bounds the statements a script may expand to, so that
// nested REPEATs written by mistake are caught when loading, not by a
// run that never ends.
const maxExpanded = 200000

// An Includer reads a file an INCLUDE names. name is as the INCLUDE gives
// it, and from is the name (as an Includer returned it) of the file the
// INCLUDE is in. It returns the file's name, which identifies it for
// messages and for reading each file once, and its text.
type Includer func(name, from string) (file, src string, err error)

// LoadOptions are ParseWith's settings.
type LoadOptions struct {
	// Include reads included files; nil means HostIncluder, files on the
	// host beside the file that includes them. A file it can't read is
	// looked for in the built-in library after it (library.go).
	Include Includer

	// Target is TargetGovax, TargetVMS, or "" when the run doesn't say;
	// IF TARGET needs it.
	Target string

	// Connection, if set, is the connection the run reaches VMS by
	// (connection.go): loaded with the script, its procedures callable
	// from it, its TARGET the run's when Target is "".
	Connection *ConnectionFile

	// Console is the account govax's console is logged in as, for a run
	// at govax's console (--script, multitest, TRANSPORT GOVAX): a LOGIN
	// of it is a SYNC on DCL's prompt (login.go). With no Connection, a
	// Console says the run is at govax's console; "" with a TRANSPORT
	// GOVAX connection means SYSTEM.
	Console string

	// ReadFile reads a TYPE FILE's file (typefile.go); nil means HostFile,
	// a file on the host from the main script's directory.
	ReadFile Includer

	// Columns is the screen's width the run starts with (80 when zero),
	// for TYPE FILE's check of its lines; a SET SIZE in the script changes
	// it for the lines after.
	Columns int

	// Exchange is the host path of the run's exchange volume, <$EXCHANGE>
	// (connection.go), "" for none.
	Exchange string

	// FetchDir is the directory a probe's FETCH host paths are from, the
	// probe file's own when "" (probe.go): multitest's, so that a test
	// writes nothing into testdata.
	FetchDir string

	// TapeDir is the directory a probe's reels are made in (probe.go's
	// TAPE), each named for its probe and itself: the root's exchange
	// directory for `govax probe`, a test's own for multitest. "" names
	// them from the probe's directory, which is enough for a check.
	TapeDir string

	// tapes, set by LoadProbe, are the probe's reels' host paths by
	// name, for <$TAPE_name>.
	tapes map[string]string

	// disks, set by LoadProbe, are the probe's disks' host paths by
	// name, for <$DISK_name>.
	disks map[string]string

	// printers, set by LoadProbe, are the probe's printer files' host
	// paths by name, for <$PRINTER_name>.
	printers map[string]string

	// probe, set by LoadProbe, has the probe's own lists expanded with
	// the script: probe in and probe out (probe.go).
	probe *probeSteps
}

// blockWords are the blocks the expander knows. A block opens with its
// word and closes with END and the same word (Decision 3); WAIT FIRST
// closes with END WAIT. CASE, SETUP (cases.go), RECOVER, WAIT FIRST
// (flow.go), and CLEANUP (ends.go) stay in the expanded list, bracketed by statements that mark
// their parts; the others are carried out when loading.
var blockWords = []string{"CASE", "CLEANUP", "FOR", "IF", "PROCEDURE", "RECOVER", "REPEAT", "SETUP", "WAIT"}

// reservedWords may not name a procedure: the block words, the words
// that close or divide blocks, and the words that the statements for
// cases, recovery, connections, and logins take (Decision 17).
var reservedWords = []string{
	"CALL", "CASE", "CLEANUP", "CONNECT", "CONNECTION", "DISCONNECT", "ELSE", "END",
	"FOR", "IF", "INCLUDE", "LOGIN", "LOGOUT", "PROCEDURE", "RECOVER", "REPEAT",
	"REQUIRES", "SETUP", "SYNC", "TARGET", "WATCH", "WHEN",
}

// srcLine is one line of a script file, with where it was read.
type srcLine struct {
	file string // the file's name, as given to ParseWith or returned by the Includer
	line int    // its number in the file, from 1
	text string

	// conn begins the label of a line of a connection's CONNECT or
	// DISCONNECT block: the connection file's name and a colon,
	// "simh.connection:" (connection.go); "" for any other line.
	conn string
}

// A procedure is a PROCEDURE block, recorded in pass 1 and expanded at
// each call.
type procedure struct {
	name   string    // in capitals
	file   string    // where it is defined
	line   int       // the PROCEDURE line's number
	params []string  // the positional parameters, in capitals
	rest   string    // the parameter written name... that takes the rest of the line, or ""
	quals  []qualDef // the qualifiers, with their defaults
	body   []srcLine

	header  string // the PROCEDURE line after PROCEDURE, without its comment (lint.go)
	summary string // the first line of the comment above it, or ""
}

// A qualDef is a procedure's qualifier, written NAME=default.
type qualDef struct {
	name string // in capitals
	def  string
}

// A frame is a call being expanded: the procedure, and where it was
// called from.
type frame struct {
	proc   *procedure
	label  string // the call's label: "40", or "40.3" for a call inside a procedure
	from   srcLine
	outer  int // the line in the main script that the outermost call is on
	parent *frame
}

// A scope holds the names a line may use: a procedure's parameters, and
// the variables of the FORs around the line. Names are case-blind, kept
// in capitals.
type scope struct {
	vars   map[string]string
	parent *scope
}

func (sc *scope) lookup(name string) (string, bool) {
	for ; sc != nil; sc = sc.parent {
		if v, ok := sc.vars[name]; ok {
			return v, true
		}
	}

	return "", false
}

// loadError is an error found while loading, at a line of some file, with
// the context that led there (included from, called from). ParseWith
// turns it into a SyntaxError.
type loadError struct {
	file    string
	line    int
	reason  string
	context []string

	// unmet says the error is a REQUIRES the run doesn't meet (ends.go),
	// which ParseWith gives as a RequirementError.
	unmet bool
}

func (e *loadError) Error() string { return e.reason }

// expander holds the state of one ParseWith.
type expander struct {
	opts     LoadOptions
	procs    map[string]*procedure
	included map[string]bool
	out      []*Statement

	// The cases and the SETUP block met so far (cases.go): the cases in
	// order, by id, the case being expanded (nil outside one), and whether
	// the SETUP block is being expanded.
	cases   []*span
	caseIDs map[string]*span
	inCase  *span
	setup   *span
	inSetup bool

	// The RECOVER block, whether it is being expanded, and how many WAIT
	// FIRST blocks the line being expanded is in (flow.go).
	recover   *span
	inRecover bool
	inWait    int

	// The CLEANUP block, and whether it is being expanded (ends.go).
	cleanup   *span
	inCleanup bool

	// runVars are the names WAIT MATCH's INTO has given so far, which a
	// later line may use as <$name> (flow.go).
	runVars map[string]bool

	// name is the main script's name, which TYPE FILE's files are found
	// from, and columns the screen's width as the statements so far leave
	// it (typefile.go).
	name    string
	columns int

	// called are the procedures some call has expanded, for the lint.
	called map[string]bool

	// inConn is the connection file's name while its CONNECT or
	// DISCONNECT block is expanded, "" otherwise (connection.go); conn
	// is the connection, nil for none. A probe's lists are expanded as
	// those blocks are, inConn the probe file's name (probe.go).
	inConn string
	conn   *Connection

	// globals are the names every line may substitute, whatever its
	// scope: EXCHANGE, and a probe's TAPE_name.
	globals map[string]string
}

// ParseWith reads a script's text as Parse does, carrying out INCLUDE,
// PROCEDURE, FOR, REPEAT, and IF as it loads it. name is the script's
// name for messages, and the file includes are looked for beside.
func ParseWith(name, src string, opts LoadOptions) (*Script, error) {
	if opts.Include == nil {
		opts.Include = HostIncluder
	}

	if opts.ReadFile == nil {
		opts.ReadFile = HostFile
	}

	if opts.Columns == 0 {
		opts.Columns = 80
	}

	x := &expander{opts: opts, procs: map[string]*procedure{}, included: map[string]bool{name: true},
		caseIDs: map[string]*span{}, runVars: map[string]bool{}, name: name, columns: opts.Columns,
		called: map[string]bool{}, globals: map[string]string{"EXCHANGE": opts.Exchange}}

	// A probe's reels are <$TAPE_name> (probe.go).
	for name, path := range opts.tapes {
		x.globals["TAPE_"+name] = path
	}

	for name, path := range opts.disks {
		x.globals["DISK_"+name] = path
	}

	for name, path := range opts.printers {
		x.globals["PRINTER_"+name] = path
	}

	var (
		conn *connLoad
		err  error
	)

	if opts.Connection != nil {
		conn, err = x.loadConnection(opts.Connection)
		if err == nil {
			x.conn = conn.c

			if x.opts.Target == "" {
				x.opts.Target = conn.c.Target
			}
		}
	}

	var top []srcLine

	if err == nil {
		top, err = x.collect(name, src, false)
	}

	// In the order they run: the connection's CONNECT, the script, its
	// DISCONNECT.
	if err == nil && conn != nil {
		conn.c.Connect, err = x.expandConnection(conn.c, conn.connect)
	}

	// A probe's steps (probe.go): its mount and probe in before the
	// script, probe out and its dismount after.
	var steps [probeLists][]*Statement

	for i := probeMount; i <= probeIn && err == nil && opts.probe != nil; i++ {
		steps[i], err = x.expandProbe(opts.probe, opts.probe.lists[i])
	}

	if err == nil {
		err = x.expandLines(top, nil, nil)
	}

	for i := probeOut; i <= probeDismount && err == nil && opts.probe != nil; i++ {
		steps[i], err = x.expandProbe(opts.probe, opts.probe.lists[i])
	}

	if err == nil && conn != nil {
		if err = checkForbidden(conn.c, name, x.out); err == nil {
			conn.c.Disconnect, err = x.expandConnection(conn.c, conn.disconnect)
		}

		if err == nil {
			conn.c.Halted, err = x.expandConnection(conn.c, conn.halted)
		}
	}

	if err != nil {
		var le *loadError
		if !errors.As(err, &le) {
			return nil, err
		}

		reason := le.reason
		if len(le.context) > 0 {
			reason += " (" + strings.Join(le.context, ", ") + ")"
		}

		if le.unmet {
			return nil, &RequirementError{Script: le.file, Line: le.line, Reason: reason}
		}

		return nil, &SyntaxError{Script: le.file, Line: le.line, Reason: reason}
	}

	sc := &Script{Name: name, Statements: x.out, cases: x.cases, setup: x.setup, recover: x.recover,
		cleanup: x.cleanup, warnings: x.lint(name), procedures: x.procedureList(),
		probeSteps: steps}

	sc.loggedIn, _ = x.loggedInAs()

	if conn != nil {
		sc.Connection = conn.c
		sc.passwords = passwordAccounts(conn.c.Connect, steps[probeMount], steps[probeIn], x.out,
			steps[probeOut], steps[probeDismount], conn.c.Disconnect, conn.c.Halted)
	} else {
		sc.passwords = passwordAccounts(steps[probeMount], steps[probeIn], x.out, steps[probeOut], steps[probeDismount])
	}

	return sc, nil
}

// splitLines makes a file's text into srcLines.
func splitLines(file, src string) []srcLine {
	src = strings.ReplaceAll(src, "\r\n", "\n")

	var out []srcLine
	for i, text := range strings.Split(src, "\n") {
		out = append(out, srcLine{file: file, line: i + 1, text: text})
	}

	return out
}

// errAt makes a loadError at a line.
func errAt(ln srcLine, format string, args ...any) *loadError {
	return &loadError{file: ln.file, line: ln.line, reason: fmt.Sprintf(format, args...)}
}

// firstWord is a line's first token in capitals, or "" when the line is
// blank, a comment, or starts with a string.
func firstWord(toks []lexeme) string {
	if len(toks) == 0 || toks[0].string {
		return ""
	}

	return strings.ToUpper(toks[0].text)
}

// lineWord is a line's first word in capitals, or "" as firstWord says.
// It needs no lexing, so it also reads a PROCEDURE line, whose NAME="text"
// defaults the lexer doesn't take.
func lineWord(text string) string {
	text = strings.TrimLeft(text, " \t")

	end := strings.IndexAny(text, " \t!")
	if end < 0 {
		end = len(text)
	}

	if end == 0 || text[0] == '"' {
		return ""
	}

	return strings.ToUpper(text[:end])
}

// collect is pass 1 for one file: it checks the file's blocks, reads its
// INCLUDEs and PROCEDUREs, and returns its other lines (the main script's
// statements and its FOR, REPEAT, and IF blocks). An included file may
// hold only procedures and INCLUDEs.
func (x *expander) collect(file, src string, included bool) ([]srcLine, error) {
	only := ""
	if included {
		only = "an included file holds"
	}

	return x.collectLines(splitLines(file, src), only)
}

// collectLines is collect over a file's lines. only, when not "", says
// the lines may hold only procedures and INCLUDEs, and begins the error
// that says so ("an included file holds"); a connection file's lines
// outside its CONNECTION block are read so (connection.go). A main
// script's CONNECTION line is refused: a connection is a file of its own.
func (x *expander) collectLines(lines []srcLine, only string) ([]srcLine, error) {
	included := only != ""

	// Before the blocks are checked, which would find its END CONNECTION
	// first.
	for _, ln := range lines {
		if lineWord(ln.text) == "CONNECTION" && !included {
			return nil, errAt(ln, "a CONNECTION is a file of its own, NAME.connection, which a run names (govax script --connection NAME)")
		}
	}

	if err := checkBlocks(lines); err != nil {
		return nil, err
	}

	var top []srcLine

	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		toks, _, _ := lexLine(ln.text) // checkBlocks has lexed every line but PROCEDURE lines

		switch lineWord(ln.text) {
		case "":
			if len(toks) > 0 {
				if included {
					return nil, errAt(ln, "%s only PROCEDURE blocks and INCLUDEs", only)
				}

				top = append(top, ln) // parseLine will say what's wrong
			}

		case "INCLUDE":
			if err := x.include(ln, toks); err != nil {
				return nil, err
			}

		case "PROCEDURE":
			_, end := matchEnd(lines, i)

			proc, err := readProcedure(ln, lines[i+1:end])
			if err != nil {
				return nil, err
			}

			proc.summary = docComment(lines, i)

			if err := x.define(proc); err != nil {
				return nil, err
			}

			i = end

		default:
			if included {
				return nil, errAt(ln, "%s only PROCEDURE blocks and INCLUDEs", only)
			}

			if openWord(ln.text) != "" {
				_, end := matchEnd(lines, i)
				top = append(top, lines[i:end+1]...)
				i = end

				continue
			}

			top = append(top, ln)
		}
	}

	return top, nil
}

// include reads an INCLUDE's file, once however often it is included.
func (x *expander) include(ln srcLine, toks []lexeme) error {
	if len(toks) != 2 || !toks[1].string {
		return errAt(ln, "INCLUDE needs a file's name in quotes, and nothing after it")
	}

	file, src, err := x.readInclude(toks[1].text, ln.file)
	if err != nil {
		return errAt(ln, "%v", err)
	}

	if x.included[file] {
		return nil
	}

	x.included[file] = true

	if _, err := x.collect(file, src, true); err != nil {
		var le *loadError
		if errors.As(err, &le) {
			le.context = append(le.context, fmt.Sprintf("included from line %d of %s", ln.line, ln.file))
		}

		return err
	}

	return nil
}

// define records a procedure, refusing a second of the same name.
func (x *expander) define(proc *procedure) error {
	if old := x.procs[proc.name]; old != nil {
		return &loadError{file: proc.file, line: proc.line,
			reason: fmt.Sprintf("procedure %s is already defined at line %d of %s", proc.name, old.line, old.file)}
	}

	x.procs[proc.name] = proc

	return nil
}

// checkBlocks checks that every block in a file is closed by its own END,
// that ELSE is only in an IF, that PROCEDURE, INCLUDE, SETUP, RECOVER,
// and CLEANUP stand outside every block, and that no CASE is inside another. It also finds
// any line the lexer can't read.
func checkBlocks(lines []srcLine) error {
	type open struct {
		word    string
		at      srcLine
		gotElse bool
		gotWhen bool // a WAIT FIRST's first WHEN has been met
	}

	var stack []open

	for _, ln := range lines {
		word := lineWord(ln.text)

		var toks []lexeme

		var err error

		if word == "PROCEDURE" {
			_, err = headerWords(ln.text) // readProcedure reads it in full
		} else {
			toks, _, err = lexLine(ln.text)
		}

		if err != nil {
			return errAt(ln, "%v", err)
		}

		if len(stack) > 0 && stack[len(stack)-1].word == "WAIT" && !stack[len(stack)-1].gotWhen &&
			len(toks) > 0 && word != "WHEN" && word != "END" {
			return errAt(ln, "the WAIT FIRST begun at line %d starts with a WHEN", stack[len(stack)-1].at.line)
		}

		if word == "WAIT" && openWord(ln.text) == "" {
			word = "" // a WAIT statement, not WAIT FIRST
		}

		switch word {
		case "PROCEDURE", "INCLUDE", "SETUP", "RECOVER", "CLEANUP":
			if len(stack) > 0 {
				top := stack[len(stack)-1]

				return errAt(ln, "%s can't be inside a block (the %s begun at line %d)", word, top.word, top.at.line)
			}

			if word != "INCLUDE" {
				stack = append(stack, open{word: word, at: ln})
			}

		case "CASE":
			for _, o := range stack {
				switch o.word {
				case "CASE":
					return errAt(ln, "a CASE can't be inside another (the CASE begun at line %d)", o.at.line)
				case "WAIT":
					return errAt(ln, "a CASE can't be inside a WAIT FIRST (the one begun at line %d)", o.at.line)
				}
			}

			stack = append(stack, open{word: word, at: ln})

		case "FOR", "IF", "REPEAT", "WAIT":
			stack = append(stack, open{word: word, at: ln})

		case "WHEN":
			if len(stack) == 0 || stack[len(stack)-1].word != "WAIT" {
				return errAt(ln, "WHEN is only in a WAIT FIRST block")
			}

			stack[len(stack)-1].gotWhen = true

		case "ELSE":
			if len(toks) != 1 {
				return errAt(ln, "ELSE stands alone on its line")
			}

			if len(stack) == 0 || stack[len(stack)-1].word != "IF" {
				return errAt(ln, "ELSE is only in an IF block")
			}

			if stack[len(stack)-1].gotElse {
				return errAt(ln, "the IF begun at line %d has an ELSE already", stack[len(stack)-1].at.line)
			}

			stack[len(stack)-1].gotElse = true

		case "END":
			if len(toks) != 2 || toks[1].string || !slices.Contains(blockWords, strings.ToUpper(toks[1].text)) {
				return errAt(ln, "END must be followed by the block it ends: %s", orList(blockWords))
			}

			what := strings.ToUpper(toks[1].text)

			if len(stack) == 0 {
				return errAt(ln, "END %s, but no %s block is open", what, what)
			}

			top := stack[len(stack)-1]
			if top.word == "WAIT" && !top.gotWhen {
				return errAt(top.at, "the WAIT FIRST block has no WHEN")
			}

			if top.word != what {
				return errAt(ln, "END %s, but the block open is the %s begun at line %d (END %s ends it)",
					what, top.word, top.at.line, top.word)
			}

			stack = stack[:len(stack)-1]
		}
	}

	if len(stack) > 0 {
		top := stack[len(stack)-1]

		return errAt(top.at, "the %s block has no END %s", top.word, top.word)
	}

	return nil
}

// orList joins words as "A, B, C, or D", or "A or B".
func orList(words []string) string {
	switch len(words) {
	case 1:
		return words[0]
	case 2:
		return words[0] + " or " + words[1]
	}

	return strings.Join(words[:len(words)-1], ", ") + ", or " + words[len(words)-1]
}

// matchEnd finds the END of the block lines[open] begins, and the ELSE at
// the block's own level (an IF's), or -1. checkBlocks has made sure there
// is one.
func matchEnd(lines []srcLine, open int) (elseAt, end int) {
	depth := 0
	elseAt = -1

	for i := open + 1; i < len(lines); i++ {
		if openWord(lines[i].text) != "" {
			depth++

			continue
		}

		switch lineWord(lines[i].text) {
		case "ELSE":
			if depth == 0 {
				elseAt = i
			}

		case "END":
			if depth == 0 {
				return elseAt, i
			}

			depth--
		}
	}

	return elseAt, len(lines) // not reached once checkBlocks has passed
}

// isName says whether s can name a procedure, a parameter, or a variable:
// letters, digits, "_", and "$", starting with a letter, "_", or "$".
func isName(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}

	for i := range len(s) {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '$') {
			return false
		}
	}

	return true
}

// isKeyword says whether a word begins a statement or is reserved, and so
// can't name a procedure.
func isKeyword(word string) bool {
	if slices.Contains(reservedWords, word) {
		return true
	}

	for _, def := range statements {
		if def.words[0] == word {
			return true
		}
	}

	return false
}

// readProcedure reads a PROCEDURE line:
//
//	PROCEDURE name [param ...] [rest...] [QUALIFIER=default ...]
//
// A default is a word or a string in quotes: TIMEOUT=60, PROMPT="<CR>*".
func readProcedure(ln srcLine, body []srcLine) (*procedure, error) {
	words, err := headerWords(ln.text)
	if err != nil {
		return nil, errAt(ln, "%v", err)
	}

	words = words[1:] // PROCEDURE itself

	if len(words) == 0 {
		return nil, errAt(ln, "PROCEDURE needs a name")
	}

	name := strings.ToUpper(words[0])

	switch {
	case !isName(name):
		return nil, errAt(ln, "%q can't name a procedure: a name is letters, digits, _, and $", words[0])
	case isKeyword(name):
		return nil, errAt(ln, "%s can't name a procedure: it is a statement's keyword", name)
	}

	proc := &procedure{name: name, file: ln.file, line: ln.line, body: body, header: strings.Join(words, " ")}
	seen := map[string]bool{}

	for _, w := range words[1:] {
		pname, def, isQual := strings.Cut(w, "=")
		pname = strings.ToUpper(pname)

		isRest := !isQual && strings.HasSuffix(pname, "...")
		if isRest {
			pname = strings.TrimSuffix(pname, "...")
		}

		switch {
		case !isName(pname):
			return nil, errAt(ln, "%q can't name a parameter: a name is letters, digits, _, and $", w)
		case seen[pname]:
			return nil, errAt(ln, "the parameter %s is named twice", pname)
		case !isQual && len(proc.quals) > 0:
			return nil, errAt(ln, "the parameter %s comes after a qualifier: positional parameters come first", pname)
		case !isQual && proc.rest != "":
			return nil, errAt(ln, "the parameter %s comes after %s..., which takes the rest of the line", pname, proc.rest)
		}

		seen[pname] = true

		switch {
		case isQual:
			if v, ok := unquote(def); ok {
				def = v
			}

			proc.quals = append(proc.quals, qualDef{name: pname, def: def})
		case isRest:
			proc.rest = pname
		default:
			proc.params = append(proc.params, pname)
		}
	}

	return proc, nil
}

// headerWords splits a PROCEDURE line at its blanks, stopping at a
// comment. Unlike lexLine it lets a word end in a string, as NAME="text"
// does; the string keeps its quotes, for unquote.
func headerWords(line string) ([]string, error) {
	var out []string

	var word strings.Builder

	inString := false

	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}

	for i := 0; i < len(line); i++ {
		c := line[i]

		switch {
		case c == '"':
			word.WriteByte(c)

			if inString && i+1 < len(line) && line[i+1] == '"' {
				word.WriteByte('"')
				i++

				continue
			}

			inString = !inString
		case inString:
			word.WriteByte(c)
		case c == '!':
			flush()

			return out, nil
		case c == ' ' || c == '\t':
			flush()
		default:
			word.WriteByte(c)
		}
	}

	if inString {
		return nil, errors.New("a string has no closing quote")
	}

	flush()

	return out, nil
}

// unquote takes the quotes off a string written "text", with doubled
// quotes made single; ok is false if s isn't such a string.
func unquote(s string) (string, bool) {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s, false
	}

	return strings.ReplaceAll(s[1:len(s)-1], `""`, `"`), true
}

// quote writes s as a string in quotes, its quotes doubled.
func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// label is a line's label in the capture: its number in the main script,
// or, in a procedure, the call's label, a dot, and the line's number
// counted from the PROCEDURE line ("40.3": line 3 of the procedure called
// at line 40).
func label(ln srcLine, fr *frame) string {
	if fr == nil {
		return ln.conn + strconv.Itoa(ln.line)
	}

	return fr.label + "." + strconv.Itoa(ln.line-fr.proc.line)
}

// outerLine is the line of the main script a line's statement is
// counted at: its own, or the outermost call's.
func outerLine(ln srcLine, fr *frame) int {
	if fr == nil {
		return ln.line
	}

	return fr.outer
}

// callContext says which calls led to a line in a procedure, for an
// error: "in procedure DCL, called from line 20 of edt.inc, called from
// line 40 of probe.script".
func callContext(fr *frame) []string {
	if fr == nil {
		return nil
	}

	parts := []string{"in procedure " + fr.proc.name}
	for ; fr != nil; fr = fr.parent {
		parts = append(parts, fmt.Sprintf("called from line %d of %s", fr.from.line, fr.from.file))
	}

	return []string{strings.Join(parts, ", ")}
}

// inFrame adds a frame's calls to an error found in its body.
func inFrame(err error, fr *frame) error {
	var le *loadError
	if errors.As(err, &le) && len(le.context) == 0 {
		le.context = callContext(fr)
	}

	return err
}

// expandLines is pass 2 over some lines: the main script's, a FOR's or
// REPEAT's body, an IF's chosen part, or a procedure's body. sc is the
// names the lines may use, and fr the call they are in (nil in the main
// script).
func (x *expander) expandLines(lines []srcLine, sc *scope, fr *frame) error {
	for i := 0; i < len(lines); i++ {
		ln := lines[i]

		word := lineWord(ln.text)
		if word == "" {
			if raw, _, _ := lexLine(ln.text); len(raw) == 0 {
				continue // a blank line or a comment
			}
		}

		text, err := subst(ln, sc, x.runVars, x.globals)
		if err != nil {
			return inFrame(err, fr)
		}

		toks, _, err := lexLine(text)
		if err != nil {
			return inFrame(errAt(ln, "%v", err), fr)
		}

		switch openWord(ln.text) {
		case "FOR", "REPEAT", "IF":
			elseAt, end := matchEnd(lines, i)

			if err := x.block(word, ln, toks, lines[i+1:end], elseAt-i-1, sc, fr); err != nil {
				return err
			}

			i = end

			continue

		case "CASE", "SETUP", "RECOVER", "CLEANUP", "WAIT":
			if word != "WAIT" && x.inConn != "" {
				return inFrame(errAt(ln, "a connection's CONNECT and DISCONNECT can't hold a %s block", word), fr)
			}

			_, end := matchEnd(lines, i)

			var err error

			switch word {
			case "CASE":
				err = x.caseBlock(ln, lines[end], toks, lines[i+1:end], sc, fr)
			case "SETUP":
				err = x.setupBlock(ln, lines[end], toks, lines[i+1:end], sc, fr)
			case "RECOVER":
				err = x.recoverBlock(ln, lines[end], toks, lines[i+1:end], sc, fr)
			case "CLEANUP":
				err = x.cleanupBlock(ln, lines[end], toks, lines[i+1:end], sc, fr)
			default:
				err = x.waitFirstBlock(ln, lines[end], toks, lines[i+1:end], sc, fr)
			}

			if err != nil {
				return err
			}

			i = end

			continue
		}

		switch word {
		case "PROCEDURE", "INCLUDE":
			// Only in a procedure's body could these reach here, and
			// checkBlocks refuses them there.
			return inFrame(errAt(ln, "%s can't be inside a block", word), fr)
		}

		if err := x.statementLine(ln, text, toks, sc, fr); err != nil {
			return err
		}
	}

	return nil
}

// statementLine expands one line that isn't a block: a call, a wait with
// ELSE (flow.go), or a statement. text is the line with its names
// substituted, and toks its tokens.
func (x *expander) statementLine(ln srcLine, text string, toks []lexeme, sc *scope, fr *frame) error {
	if head, tail, ok := splitElse(text); ok {
		return x.elseLine(ln, text, head, tail, sc, fr)
	}

	if proc := x.procs[firstWord(toks)]; proc != nil {
		return x.call(ln, text, toks, proc, sc, fr)
	}

	switch firstWord(toks) {
	case "LOGIN", "LOGOUT":
		return x.loginLine(ln, text, toks, sc, fr)
	case "REQUIRES":
		return x.requires(ln, toks, fr)
	}

	st, err := parseLine(text)
	if err != nil {
		return inFrame(errAt(ln, "%v", err), fr)
	}

	if st.def == typePasswordDef {
		if !x.mayTypePassword(ln) {
			return inFrame(errAt(ln, "TYPE PASSWORD types a password, and only a login dialog may: it stands in a connection file or in govax's library's %s", vmsInc), fr)
		}

		if err := x.checkAccount(st.Words[0]); err != nil {
			return inFrame(errAt(ln, "%v", err), fr)
		}
	}

	if st.def == receiveFileDef && !x.mayReceive(ln) {
		return inFrame(errAt(ln, "RECEIVE FILE writes a host file, and only a probe's own steps may: it stands in govax's library's files"), fr)
	}

	if err := x.intoName(ln, st, sc, fr); err != nil {
		return err
	}

	switch {
	case st.def == typeFileDef:
		return x.typeFile(ln, st, fr)
	case slices.Equal(st.def.words, []string{"SET", "SIZE"}):
		x.columns = int(st.Numbers[0]) // for the TYPE FILEs after it
	}

	return x.emit(ln, fr, st)
}

// emit adds a statement to the list, with its line and label.
func (x *expander) emit(ln srcLine, fr *frame, st *Statement) error {
	if len(x.out) >= maxExpanded {
		return inFrame(errAt(ln, "the script expands to more than %d statements", maxExpanded), fr)
	}

	st.Line = outerLine(ln, fr)
	st.Label = label(ln, fr)
	st.Source = x.inConn
	st.fromConn = x.connectionOwned(fr)
	x.out = append(x.out, st)

	return nil
}

// connectionOwned says whether a line expanded in the frame fr is the
// connection's own: one of its blocks (or a probe's steps), or a line of
// a procedure the connection file defines, or of one such a procedure
// calls, however deep. The frames are the chain of calls the line is
// in, innermost first.
func (x *expander) connectionOwned(fr *frame) bool {
	if x.inConn != "" {
		return true
	}

	if x.conn == nil {
		return false
	}

	for f := fr; f != nil; f = f.parent {
		if f.proc.file == x.conn.File {
			return true
		}
	}

	return false
}

// block carries out a FOR, REPEAT, or IF whose header (its names
// substituted) is toks and whose body is body; for an IF, elseAt is the
// ELSE's index in body, or negative.
func (x *expander) block(word string, ln srcLine, toks []lexeme, body []srcLine, elseAt int, sc *scope, fr *frame) error {
	fail := func(format string, args ...any) error {
		return inFrame(errAt(ln, format, args...), fr)
	}

	switch word {
	case "REPEAT":
		if len(toks) != 2 || toks[1].string {
			return fail("REPEAT needs a count, and nothing after it")
		}

		n, err := readNumber(toks[1].text, argCount)
		if err != nil {
			return fail("REPEAT needs a whole number from 1 to 1000, not %q", toks[1].text)
		}

		for range int(n) {
			if err := x.expandLines(body, sc, fr); err != nil {
				return err
			}
		}

	case "FOR":
		if len(toks) < 3 || toks[1].string || !strings.EqualFold(toks[2].text, "IN") || toks[2].string {
			return fail("FOR is written FOR name IN value ...")
		}

		name := strings.ToUpper(toks[1].text)
		if !isName(name) {
			return fail("%q can't name a variable: a name is letters, digits, _, and $", toks[1].text)
		}

		if _, used := sc.lookup(name); used {
			return fail("<$%s> is already in use here: give the FOR's variable another name", name)
		}

		if len(toks) == 3 {
			return fail("FOR needs at least one value after IN")
		}

		for _, v := range toks[3:] {
			inner := &scope{vars: map[string]string{name: v.text}, parent: sc}
			if err := x.expandLines(body, inner, fr); err != nil {
				return err
			}
		}

	case "IF":
		yes, err := x.condition(toks)
		if err != nil {
			return fail("%v", err)
		}

		part := body
		if elseAt >= 0 {
			if yes {
				part = body[:elseAt]
			} else {
				part = body[elseAt+1:]
			}
		} else if !yes {
			part = nil
		}

		return x.expandLines(part, sc, fr)
	}

	return nil
}

// condition reads and decides an IF's test, toks being the whole IF line:
//
//	IF TARGET GOVAX         (or VMS)
//	IF value EQ value       (or NE; a value is a string or a word)
func (x *expander) condition(toks []lexeme) (bool, error) {
	if len(toks) == 3 && !toks[1].string && strings.EqualFold(toks[1].text, "TARGET") {
		want := strings.ToUpper(toks[2].text)
		if toks[2].string || want != TargetGovax && want != TargetVMS {
			return false, errors.New("IF TARGET is followed by GOVAX or VMS")
		}

		if x.opts.Target == "" {
			return false, errors.New("IF TARGET needs to know the target, and this run doesn't say")
		}

		return x.opts.Target == want, nil
	}

	if len(toks) != 4 || toks[2].string {
		return false, errors.New(`IF is written IF value EQ value, IF value NE value, or IF TARGET GOVAX (or VMS)`)
	}

	switch strings.ToUpper(toks[2].text) {
	case "EQ":
		return toks[1].text == toks[3].text, nil
	case "NE":
		return toks[1].text != toks[3].text, nil
	}

	return false, fmt.Errorf("IF compares with EQ or NE, not %q", toks[2].text)
}

// call expands a call of proc: text is the call's line, its names
// substituted, and toks its tokens. The call is noted in the list as a
// statement of its own, so the capture shows it before its body's
// statements (Decision 12).
func (x *expander) call(ln srcLine, text string, toks []lexeme, proc *procedure, sc *scope, fr *frame) error {
	fail := func(format string, args ...any) error {
		return inFrame(errAt(ln, format, args...), fr)
	}

	var chain []string

	for f := fr; f != nil; f = f.parent {
		chain = append([]string{f.proc.name}, chain...)
		if f.proc == proc {
			return fail("procedure %s calls itself: %s, %s", proc.name, strings.Join(chain, ", "), proc.name)
		}
	}

	vars, err := bind(proc, toks[1:])
	if err != nil {
		return fail("%v", err)
	}

	x.called[proc.name] = true

	_, noted, _ := lexLine(text)

	note := &Statement{Text: noted, def: callDef, Quals: map[string]float64{}}
	if err := x.emit(ln, fr, note); err != nil {
		return err
	}

	inner := &frame{proc: proc, label: note.Label, from: ln, outer: outerLine(ln, fr), parent: fr}

	return x.expandLines(proc.body, &scope{vars: vars}, inner)
}

// callDef is the row a call's own statement runs: it only notes the call
// in the capture.
var callDef = &stmtDef{run: func(s *Session, _ *Statement) error {
	s.begin(nil)

	return nil
}}

// bind matches a call's arguments to the procedure's parameters:
// positional arguments first, in order, then (or, for a rest... parameter,
// the rest of the line's words) then qualifiers as NAME value. A
// qualifier not given takes its default.
func bind(proc *procedure, args []lexeme) (map[string]string, error) {
	vars := map[string]string{}

	isQual := func(w string) bool {
		return slices.ContainsFunc(proc.quals, func(q qualDef) bool { return q.name == w })
	}

	var rest []string

	n := 0

	for i := 0; i < len(args); i++ {
		a := args[i]
		word := strings.ToUpper(a.text)

		switch {
		case n >= len(proc.params) && !a.string && isQual(word):
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s's %s needs a value", proc.name, word)
			}

			if _, dup := vars[word]; dup {
				return nil, fmt.Errorf("%s is given twice", word)
			}

			vars[word] = args[i+1].text
			i++

		case n < len(proc.params):
			vars[proc.params[n]] = a.text
			n++

		case proc.rest != "":
			if a.string {
				rest = append(rest, quote(a.text))
			} else {
				rest = append(rest, a.text)
			}

		case a.string:
			return nil, fmt.Errorf("%s takes %s, not another string", proc.name, takes(proc))

		default:
			return nil, fmt.Errorf("%s takes %s, not %q", proc.name, takes(proc), word)
		}
	}

	if n < len(proc.params) {
		return nil, fmt.Errorf("%s needs %s", proc.name, takes(proc))
	}

	if proc.rest != "" {
		vars[proc.rest] = strings.Join(rest, " ")
	}

	for _, q := range proc.quals {
		if _, ok := vars[q.name]; !ok {
			vars[q.name] = q.def
		}
	}

	return vars, nil
}

// takes says what a procedure's arguments are, for an error: "1 argument
// (COMMAND), then TIMEOUT".
func takes(proc *procedure) string {
	var parts []string

	switch n := len(proc.params); {
	case n == 1:
		parts = append(parts, "1 argument ("+proc.params[0]+")")
	case n > 1:
		parts = append(parts, fmt.Sprintf("%d arguments (%s)", n, strings.Join(proc.params, ", ")))
	}

	if proc.rest != "" {
		parts = append(parts, proc.rest+"... (the rest of the line)")
	}

	if len(proc.quals) > 0 {
		names := make([]string, len(proc.quals))
		for i, q := range proc.quals {
			names[i] = q.name
		}

		parts = append(parts, "the qualifier"+plural(len(names))+" "+orList(names))
	}

	if len(parts) == 0 {
		return "no arguments"
	}

	return strings.Join(parts, ", then ")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}

	return "s"
}

// subst replaces each <$name> in a line with the value sc gives the name
// (Decision 4). Within a string the value's quotes are doubled, so the
// string still reads as the value; outside a string the value stands as
// it is, as words. <$1> to <$9> are WAIT MATCH's groups, left for the
// run, as are <$name> and <$name.n> for a name an earlier WAIT MATCH's
// INTO gave (runVars, flow.go); a comment is left as it is. A name no
// scope holds may be one of the run's (globals: EXCHANGE, the exchange
// volume's host path, connection.go). A value is put in once and not read
// again, so a value holding "<$x>" is just text.
func subst(ln srcLine, sc *scope, runVars map[string]bool, globals map[string]string) (string, error) {
	t := ln.text
	if !strings.Contains(t, "<$") {
		return t, nil
	}

	var b strings.Builder

	inString := false

	for i := 0; i < len(t); i++ {
		c := t[i]

		switch {
		case c == '"':
			if inString && i+1 < len(t) && t[i+1] == '"' {
				b.WriteString(`""`)
				i++

				continue
			}

			inString = !inString
			b.WriteByte(c)

		case c == '!' && !inString:
			b.WriteString(t[i:])

			return b.String(), nil

		case c == '<' && strings.HasPrefix(t[i:], "<$"):
			end := strings.IndexByte(t[i:], '>')
			if end < 0 {
				b.WriteString(t[i:])

				return b.String(), nil
			}

			name := strings.ToUpper(t[i+2 : i+end])

			r, isRef := readRef(name)
			if !isRef || r.name == "" {
				// <$1> to <$9>, or something the notation will reject.
				b.WriteString(t[i : i+end+1])
				i += end

				continue
			}

			v, ok := sc.lookup(r.name)
			if !ok {
				v, ok = globals[r.name]
			}

			switch {
			case ok && r.n > 0:
				return "", errAt(ln, "<$%s> has no groups: %s is a parameter or a FOR variable, not a WAIT MATCH's INTO name",
					name, r.name)
			case !ok && runVars[r.name]:
				// Set by a WAIT MATCH's INTO, for the run.
				b.WriteString(t[i : i+end+1])
				i += end

				continue
			case !ok:
				return "", errAt(ln, "<$%s> is not a parameter, a FOR variable, or an earlier WAIT MATCH's INTO name here", r.name)
			}

			if inString {
				v = strings.ReplaceAll(v, `"`, `""`)
			}

			b.WriteString(v)
			i += end

		default:
			b.WriteByte(c)
		}
	}

	return b.String(), nil
}
