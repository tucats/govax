package termscript

import (
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/vtscreen"
)

// This file is the script's grammar (the phase doc's Decision 2): Parse
// reads a script's text into a list of Statements, each tied to the row
// of the statement table that says what it looks like and which Session
// method carries it out. Script.Run calls those methods in turn.
//
// To add a statement: write its Session method (session.go), add a row
// to statements below with its words, arguments, qualifiers, and a run
// function that calls the method, test it (script_test.go), and describe
// it in SCRIPTING.md (its section 7, the language).

// argKind is the shape of one positional argument.
type argKind int

const (
	argString argKind = iota // a string in the key notation
	argRegexp                // a string in the key notation that is a Go regular expression
	argNumber                // a number of seconds (or milliseconds, for KEYDELAY): digits [. digits]
	argCount                 // a whole number from 1 up: a row or a column
	argKeys                  // one or more key names, each with an optional *n
	argWord                  // one of the row's choices, a word: WATCH's FAIL or STOP
	argName                  // a name (letters, digits, _, and $), for a qualifier: WAIT MATCH's INTO
	argUser                  // a VMS user name, in capitals in Words: TYPE PASSWORD's account
)

// stmtDef is one row of the statement table.
type stmtDef struct {
	words []string           // the keyword and any words after it, in capitals: "WAIT", "MATCH"
	args  []argKind          // the positional arguments, in order
	quals map[string]argKind // the qualifier words allowed after them (TIMEOUT, ROW), each with its value
	run   func(s *Session, st *Statement) error

	// choices are the words an argWord argument may be, in capitals.
	choices []string

	// orElse says the statement may end with ELSE and a statement to run
	// if it isn't met: the waits (flow.go).
	orElse bool

	// check, if set, checks a statement parseLine has read, for what its
	// arguments' forms alone can't say.
	check func(st *Statement) error
}

// statements is the statement table. Parse picks the row whose words
// match the most of the line's leading words, so WAIT MATCH is chosen
// over WAIT for `WAIT MATCH "..."`.
var statements = []*stmtDef{
	{words: []string{"SEND"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
		return s.sendNotation(st.Strings[0])
	}},
	{words: []string{"TYPE"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
		return s.typeNotation(st.Strings[0])
	}},
	{words: []string{"KEY"}, args: []argKind{argKeys}, run: func(s *Session, st *Statement) error {
		return s.Key(st.Keys...)
	}},
	{words: []string{"WAIT"}, args: []argKind{argString}, quals: timeoutQual, orElse: true, run: func(s *Session, st *Statement) error {
		text, err := s.decode(st.Strings[0])
		if err != nil {
			return err
		}

		return s.WaitFor(string(text), st.timeout(s))
	}},
	{words: []string{"WAIT", "MATCH"}, args: []argKind{argRegexp}, quals: matchQuals, orElse: true, run: func(s *Session, st *Statement) error {
		expr, err := s.decode(st.Strings[0])
		if err != nil {
			return err
		}

		found, err := s.WaitMatch(string(expr), st.timeout(s))
		if err == nil && st.Names["INTO"] != "" {
			s.vars[st.Names["INTO"]] = found
		}

		return err
	}},
	{words: []string{"WAIT", "SCREEN"}, args: []argKind{argString}, quals: screenWaitQuals, orElse: true, run: func(s *Session, st *Statement) error {
		text, err := s.decode(st.Strings[0])
		if err != nil {
			return err
		}

		return s.WaitScreen(string(text), st.row(), st.timeout(s))
	}},
	{words: []string{"WAIT", "INPUT"}, quals: timeoutQual, orElse: true, run: func(s *Session, st *Statement) error {
		return s.WaitInput(st.timeout(s))
	}},
	{words: []string{"WAIT", "QUIET"}, args: []argKind{argNumber}, quals: timeoutQual, orElse: true, run: func(s *Session, st *Statement) error {
		return s.WaitQuiet(seconds(st.Numbers[0]), st.timeout(s))
	}},
	{words: []string{"SYNC"}, args: []argKind{argString}, quals: timeoutQual, orElse: true, run: func(s *Session, st *Statement) error {
		text, err := s.decode(st.Strings[0])
		if err != nil {
			return err
		}

		return s.Sync(string(text), st.timeout(s))
	}},
	{words: []string{"SYNC", "QUIET"}, args: []argKind{argNumber}, quals: timeoutQual, orElse: true, run: func(s *Session, st *Statement) error {
		return s.SyncQuiet(seconds(st.Numbers[0]), st.timeout(s))
	}},
	typeFileDef,
	attachReelDef,
	detachReelDef,
	attachDiskDef,
	detachDiskDef,
	{words: []string{"WAIT", "END"}, quals: timeoutQual, orElse: true, run: func(s *Session, st *Statement) error {
		return s.WaitEnd(st.timeout(s))
	}},
	{words: []string{"EXPECT"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
		text, err := s.decode(st.Strings[0])
		if err != nil {
			return err
		}

		return s.Expect(string(text))
	}},
	{words: []string{"EXPECT", "SCREEN"}, args: []argKind{argString}, quals: rowQual, run: func(s *Session, st *Statement) error {
		text, err := s.decode(st.Strings[0])
		if err != nil {
			return err
		}

		return s.ExpectScreen(string(text), st.row())
	}},
	{words: []string{"EXPECT", "CURSOR"}, args: []argKind{argCount, argCount}, run: func(s *Session, st *Statement) error {
		return s.ExpectCursor(int(st.Numbers[0]), int(st.Numbers[1]))
	}},
	{words: []string{"WATCH"}, args: []argKind{argString, argWord}, choices: []string{"FAIL", "STOP"}, check: checkWatch,
		run: func(s *Session, st *Statement) error {
			text, err := s.decode(st.Strings[0])
			if err != nil {
				return err
			}

			s.Watch(string(text), st.Words[0] == "STOP")

			return nil
		}},
	{words: []string{"SCREEN"}, run: func(s *Session, _ *Statement) error {
		s.Screen()

		return nil
	}},
	{words: []string{"SAY"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
		return s.messageNotation(st.Strings[0], s.Say)
	}},
	{words: []string{"NOTE"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
		return s.messageNotation(st.Strings[0], s.Note)
	}},
	{words: []string{"PAUSE"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
		return s.messageNotation(st.Strings[0], s.Pause)
	}},
	{words: []string{"INTERACT"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
		text, err := s.decode(st.Strings[0])
		if err != nil {
			return err
		}

		return s.Interact(string(text))
	}},
	{words: []string{"SLEEP"}, args: []argKind{argNumber}, run: func(s *Session, st *Statement) error {
		return s.Sleep(seconds(st.Numbers[0]))
	}},
	{words: []string{"CAPTURE", "OFF"}, run: func(s *Session, _ *Statement) error {
		s.Capture(false)

		return nil
	}},
	{words: []string{"CAPTURE", "ON"}, run: func(s *Session, _ *Statement) error {
		s.Capture(true)

		return nil
	}},
	{words: []string{"SET", "TIMEOUT"}, args: []argKind{argNumber}, run: func(s *Session, st *Statement) error {
		s.SetTimeout(seconds(st.Numbers[0]))

		return nil
	}},
	{words: []string{"SET", "KEYDELAY"}, args: []argKind{argNumber}, run: func(s *Session, st *Statement) error {
		s.SetKeyDelay(milliseconds(st.Numbers[0]))

		return nil
	}},
	{words: []string{"SET", "KEYNAMES", "EDT"}, run: func(s *Session, _ *Statement) error {
		s.SetEDTKeyNames(true)

		return nil
	}},
	{words: []string{"SET", "KEYNAMES", "VT100"}, run: func(s *Session, _ *Statement) error {
		s.SetEDTKeyNames(false)

		return nil
	}},
	{words: []string{"SET", "SIZE"}, args: []argKind{argCount, argCount}, run: func(s *Session, st *Statement) error {
		return s.SetSize(int(st.Numbers[0]), int(st.Numbers[1]))
	}},
	{words: []string{"SET", "FAILURE", "STOP"}, run: func(s *Session, _ *Statement) error {
		s.SetFailureStop(true)

		return nil
	}},
	{words: []string{"SET", "FAILURE", "CONTINUE"}, run: func(s *Session, _ *Statement) error {
		s.SetFailureStop(false)

		return nil
	}},
	{words: []string{"SET", "TRACE", "CALLS"}, run: func(s *Session, _ *Statement) error {
		s.SetTraceCalls(true)

		return nil
	}},
	{words: []string{"SET", "TRACE", "STATEMENTS"}, run: func(s *Session, _ *Statement) error {
		s.SetTraceCalls(false)

		return nil
	}},
	{words: []string{"HANGUP"}, run: func(s *Session, _ *Statement) error {
		s.HangUp()

		return nil
	}},
	{words: []string{"EXIT"}, run: func(s *Session, _ *Statement) error {
		s.begin(nil)

		return errExit
	}},
	typePasswordDef,
	failDef,
	receiveFileDef,
}

// The qualifier sets the table shares.
var (
	timeoutQual     = map[string]argKind{"TIMEOUT": argNumber}
	rowQual         = map[string]argKind{"ROW": argCount}
	screenWaitQuals = map[string]argKind{"TIMEOUT": argNumber, "ROW": argCount}
	matchQuals      = map[string]argKind{"TIMEOUT": argNumber, "INTO": argName}
)

// errExit is EXIT's way of ending Run's loop; it isn't a failure.
var errExit = errors.New("EXIT")

// A Statement is one parsed line of a script.
type Statement struct {
	// Line is the line's number in the script, from 1. A statement from a
	// procedure has the line of the outermost call that led to it.
	Line int

	// Label is how the capture and the failures name the statement: the
	// line's number, or, for a statement in a procedure, the call's label,
	// a dot, and the line's number counted from the PROCEDURE line ("40.3",
	// line 3 of the procedure called at line 40; expand.go).
	Label string

	Text string // the statement as written, without its comment, its <$names> substituted

	// Source is the connection file a statement of its CONNECT or
	// DISCONNECT block comes from (connection.go), "" for the script's
	// own statements. Line is then a line of that file.
	Source string

	// fromConn says the connection's own lines typed the statement: its
	// CONNECT or DISCONNECT, a probe's steps, or the body of a procedure
	// the connection file defines (TAPE_LOAD, which types simh's Ctrl/E),
	// even when the script called it. A key the connection forbids
	// (FORBID KEY) is the script's to avoid, not the connection's.
	fromConn bool

	def     *stmtDef
	Strings []string           // the string arguments, as written (in the notation, not yet decoded)
	Numbers []float64          // the number and count arguments, in order
	Keys    []KeyPress         // KEY's keys
	Words   []string           // the word arguments, in capitals (WATCH's FAIL or STOP)
	Quals   map[string]float64 // the qualifiers given, by name in capitals
	Names   map[string]string  // the qualifiers whose value is a name (INTO), the name in capitals

	span   *span      // for a CASE, SETUP, or RECOVER line, or its END, the block (cases.go, flow.go)
	login  *loginPart // for a LOGIN or LOGOUT, its parts (login.go)
	orElse *span   // for a wait with ELSE, the ELSE's statements, which follow it (flow.go)
	choice *choice // for a WAIT FIRST, its arms (flow.go)
}

// A KeyPress is one of KEY's words: a key's name and how many times it is
// pressed (DOWN*5).
type KeyPress struct {
	Name  string
	Count int
}

// timeout is the statement's TIMEOUT, or the session's default.
func (st *Statement) timeout(s *Session) time.Duration {
	if v, ok := st.Quals["TIMEOUT"]; ok {
		return seconds(v)
	}

	return s.timeout
}

// row is the statement's ROW, or 0 for the whole screen.
func (st *Statement) row() int {
	return int(st.Quals["ROW"])
}

// A Script is a parsed script, ready to run.
type Script struct {
	Name       string // the script's name, for messages: its file's name, usually
	Statements []*Statement

	cases   []*span // the CASE blocks, in order (cases.go)
	setup   *span   // the SETUP block, or nil
	recover *span   // the RECOVER block, or nil (flow.go)
	cleanup *span   // the CLEANUP block, or nil (ends.go)

	warnings   []Warning       // what the lint found (lint.go)
	procedures []ProcedureInfo // the procedures it can call
	selected   []bool          // which cases run, by index; nil for all (Select)

	// probeSteps are a probe's lists, when LoadProbe loaded the script
	// to expand them (probe.go).
	probeSteps [probeLists][]*Statement

	// Connection is the connection the script was loaded with
	// (LoadOptions.Connection), nil when it was loaded without one.
	Connection *Connection

	// loggedIn is the account the session is logged in as when the
	// script's statements start, "" when a LOGIN logs in (login.go); and
	// passwords the accounts whose passwords TYPE PASSWORD types.
	loggedIn  string
	passwords []string
}

// Passwords are the accounts whose passwords the run types (TYPE
// PASSWORD, in a login dialog or a connection's block), in the order they
// come: the passwords to ask for before it starts (Decision 5).
func (sc *Script) Passwords() []string { return slices.Clone(sc.passwords) }

// A SyntaxError is a script Parse can't read. Its text is the
// SCRIPTSYNTAX message's: "syntax error in script NAME at line N", and
// Reason is its REASON line, such as `"WAITT" is not a statement`.
type SyntaxError struct {
	Script string
	Line   int
	Reason string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("syntax error in script %s at line %d", e.Script, e.Line)
}

// Parse reads a script's text. name is the script's name for messages.
// The whole script is read before anything runs, so a syntax error stops
// it at once, with nothing done. Parse is ParseWith with the default
// options: includes read from the host, and no target.
func Parse(name, src string) (*Script, error) {
	return ParseWith(name, src, LoadOptions{})
}

// lexeme is one of a line's tokens: a word, or a string with its quotes
// taken off and its doubled quotes made single.
type lexeme struct {
	text   string
	string bool
}

// lexLine splits a line into its tokens, stopping at a comment ("!"
// outside a string). It also returns the line's text without the
// comment, trimmed, for the capture's events.
func lexLine(line string) ([]lexeme, string, error) {
	var out []lexeme

	i := 0
	end := len(line)

	for i < len(line) {
		c := line[i]

		switch {
		case c == ' ' || c == '\t':
			i++

		case c == '!':
			end = i
			i = len(line)

		case c == '"':
			var sb strings.Builder

			j := i + 1

			for {
				if j >= len(line) {
					return nil, "", errors.New("a string has no closing quote")
				}

				if line[j] == '"' {
					if j+1 < len(line) && line[j+1] == '"' {
						sb.WriteByte('"')

						j += 2

						continue
					}

					break
				}

				sb.WriteByte(line[j])
				j++
			}

			out = append(out, lexeme{text: sb.String(), string: true})
			i = j + 1

			if i < len(line) && line[i] != ' ' && line[i] != '\t' && line[i] != '!' {
				return nil, "", errors.New("a string must be followed by a space")
			}

		default:
			j := i
			for j < len(line) && line[j] != ' ' && line[j] != '\t' && line[j] != '!' {
				if line[j] == '"' {
					return nil, "", errors.New("a quote must start a string, not stand in a word")
				}

				j++
			}

			out = append(out, lexeme{text: line[i:j]})
			i = j
		}
	}

	return out, strings.TrimSpace(line[:end]), nil
}

// parseLine reads one line: nil for a blank line or a comment.
func parseLine(line string) (*Statement, error) {
	toks, text, err := lexLine(line)
	if err != nil || len(toks) == 0 {
		return nil, err
	}

	if toks[0].string {
		return nil, errors.New("a statement must start with a keyword")
	}

	def, used := lookup(toks)
	if def == nil {
		return nil, notStatement(toks)
	}

	st := &Statement{Text: text, def: def, Quals: map[string]float64{}}
	name := strings.Join(def.words, " ")
	rest := toks[used:]

	for _, kind := range def.args {
		if kind == argKeys {
			if err := st.readKeys(name, rest); err != nil {
				return nil, err
			}

			rest = nil

			continue
		}

		if len(rest) == 0 {
			return nil, fmt.Errorf("%s needs %s", name, argWhat(def, kind))
		}

		if err := st.readArg(def, kind, rest[0]); err != nil {
			return nil, err
		}

		rest = rest[1:]
	}

	for len(rest) > 0 {
		word := strings.ToUpper(rest[0].text)

		kind, ok := def.quals[word]
		if !ok || rest[0].string {
			return nil, fmt.Errorf("%s does not take %s", name, describe(rest[0]))
		}

		if _, dup := st.Quals[word]; dup {
			return nil, fmt.Errorf("%s is given twice", word)
		}

		if len(rest) < 2 || rest[1].string {
			return nil, fmt.Errorf("%s needs %s", word, kindName(kind))
		}

		if kind == argName {
			if !isName(rest[1].text) {
				return nil, fmt.Errorf("%s needs a name, letters, digits, _, and $, not %q", word, rest[1].text)
			}

			if st.Names == nil {
				st.Names = map[string]string{}
			}

			st.Quals[word] = 0 // so that a second one is caught as given twice
			st.Names[word] = strings.ToUpper(rest[1].text)
			rest = rest[2:]

			continue
		}

		v, err := readNumber(rest[1].text, kind)
		if err != nil {
			return nil, fmt.Errorf("%s needs %s, not %q", word, kindName(kind), rest[1].text)
		}

		st.Quals[word] = v
		rest = rest[2:]
	}

	if def.check != nil {
		if err := def.check(st); err != nil {
			return nil, err
		}
	}

	return st, nil
}

// argWhat says what an argument of the kind is, for an error: an argWord
// names the row's choices.
func argWhat(def *stmtDef, kind argKind) string {
	if kind == argWord {
		return strings.Join(def.choices, " or ")
	}

	return kindName(kind)
}

// lookup finds the table's row whose words match the most leading words
// of toks, returning it and how many tokens its words took.
func lookup(toks []lexeme) (*stmtDef, int) {
	var best *stmtDef

	for _, def := range statements {
		if len(def.words) > len(toks) || best != nil && len(def.words) <= len(best.words) {
			continue
		}

		match := true

		for i, w := range def.words {
			if toks[i].string || !strings.EqualFold(toks[i].text, w) {
				match = false

				break
			}
		}

		if match {
			best = def
		}
	}

	if best == nil {
		return nil, 0
	}

	return best, len(best.words)
}

// notStatement explains a line no row of the table matches. When its
// first words begin some statements (SET, SET FAILURE), it says which
// words may follow them.
func notStatement(toks []lexeme) error {
	var prefix []string

	var next []string

	for n := 1; n <= len(toks) && !toks[n-1].string; n++ {
		var words []string

		for _, def := range statements {
			if len(def.words) <= n {
				continue
			}

			match := true

			for i := range n {
				if !strings.EqualFold(toks[i].text, def.words[i]) {
					match = false

					break
				}
			}

			if match && !slices.Contains(words, def.words[n]) {
				words = append(words, def.words[n])
			}
		}

		if len(words) == 0 {
			break
		}

		prefix = upperWords(toks[:n])
		next = words
	}

	if prefix == nil {
		return fmt.Errorf("%q is not a statement", strings.ToUpper(toks[0].text))
	}

	slices.Sort(next)

	choice := next[len(next)-1]
	if len(next) > 1 {
		choice = strings.Join(next[:len(next)-1], ", ") + " or " + choice
	}

	return fmt.Errorf("%s must be followed by %s", strings.Join(prefix, " "), choice)
}

// upperWords is the tokens' words in capitals.
func upperWords(toks []lexeme) []string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = strings.ToUpper(t.text)
	}

	return out
}

// readArg reads one positional argument of the given kind.
func (st *Statement) readArg(def *stmtDef, kind argKind, tok lexeme) error {
	name := strings.Join(def.words, " ")

	switch kind {
	case argWord:
		word := strings.ToUpper(tok.text)
		if tok.string || !slices.Contains(def.choices, word) {
			return fmt.Errorf("%s needs %s, not %s", name, argWhat(def, kind), describe(tok))
		}

		st.Words = append(st.Words, word)

	case argUser:
		if tok.string || !isUserName(tok.text) {
			return fmt.Errorf("%s needs a VMS user name, 1 to 12 letters, digits, _, and $, not %s", name, describe(tok))
		}

		st.Words = append(st.Words, strings.ToUpper(tok.text))

	case argString, argRegexp:
		if !tok.string {
			return fmt.Errorf("%s needs a string in quotes, not %q", name, tok.text)
		}

		if err := CheckString(tok.text); err != nil {
			return err
		}

		if kind == argRegexp {
			// Checked with each <$n> standing for nothing, as it will
			// stand for some text at the run.
			expr, _ := decode(tok.text, values{}, true)
			if _, err := regexp.Compile(string(expr)); err != nil {
				return fmt.Errorf("the regular expression is not valid, %s", regexpReason(err))
			}
		}

		st.Strings = append(st.Strings, tok.text)

	default:
		if tok.string {
			return fmt.Errorf("%s needs %s, not a string", name, kindName(kind))
		}

		v, err := readNumber(tok.text, kind)
		if err != nil {
			return fmt.Errorf("%s needs %s, not %q", name, kindName(kind), tok.text)
		}

		st.Numbers = append(st.Numbers, v)
	}

	return nil
}

// maxKeyRepeat bounds KEY's *n, so that a slip such as DOWN*50000 is
// caught before the run.
const maxKeyRepeat = 1000

// readKeys reads KEY's key names.
func (st *Statement) readKeys(name string, toks []lexeme) error {
	if len(toks) == 0 {
		return fmt.Errorf("%s needs a key name", name)
	}

	for _, tok := range toks {
		if tok.string {
			return fmt.Errorf("%s takes key names, not a string (use SEND for text)", name)
		}

		key, count, err := vtscreen.ParseKeyRepeat(tok.text)
		if err != nil {
			return err
		}

		if !vtscreen.IsKey(key) && !isEDTKey(key) {
			return fmt.Errorf("%q is not a key name", strings.ToUpper(key))
		}

		if count > maxKeyRepeat {
			return fmt.Errorf("%s repeats a key more than %d times", tok.text, maxKeyRepeat)
		}

		st.Keys = append(st.Keys, KeyPress{Name: strings.ToUpper(key), Count: count})
	}

	return nil
}

// readNumber reads a number of the given kind: seconds (digits, with an
// optional fraction) or a count (a whole number from 1 up).
func readNumber(text string, kind argKind) (float64, error) {
	if text == "" || strings.Trim(text, "0123456789.") != "" || strings.Count(text, ".") > 1 ||
		text[0] == '.' || text[len(text)-1] == '.' {
		return 0, errors.New("not a number")
	}

	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, err
	}

	if kind == argCount && (strings.Contains(text, ".") || v < 1 || v > 1000) {
		return 0, errors.New("not a count")
	}

	return v, nil
}

// kindName says what an argument of the kind is, for an error.
func kindName(kind argKind) string {
	switch kind {
	case argString:
		return "a string in quotes"
	case argRegexp:
		return "a regular expression in quotes"
	case argNumber:
		return "a number"
	case argCount:
		return "a whole number from 1"
	case argName:
		return "a name"
	case argUser:
		return "a VMS user name"
	default:
		return "a key name"
	}
}

// describe names a token for an error.
func describe(tok lexeme) string {
	if tok.string {
		return "a string here"
	}

	return fmt.Sprintf("%q", strings.ToUpper(tok.text))
}

// regexpReason gives a regular expression's error without Go's prefix.
func regexpReason(err error) string {
	var re *syntax.Error
	if errors.As(err, &re) {
		return re.Code.String()
	}

	return err.Error()
}

// Keywords returns the statements' keywords as Parse knows them ("WAIT
// MATCH", "SET FAILURE STOP"), sorted, for documentation and its test.
func Keywords() []string {
	out := make([]string, 0, len(statements))
	for _, def := range statements {
		out = append(out, strings.Join(def.words, " "))
	}

	slices.Sort(out)

	return out
}
