package edt

import (
	"sort"
	"strings"
)

// This file reads the nokeypad command language (the EDT Reference
// Manual's Part IV): the commands typed at hardcopy change mode's C*
// prompt, and the strings a keypad key's definition holds (keypadmode.go).
// A line is read one command at a time, each command run before the next
// is read (the phase doc's Decision 3), so that a line stops at its first
// error with the commands before it done: "3C ZZZ" moves three
// characters, then says "Invalid subcommand" (testdata/edt168's P01).
//
// A command is
//
//	[+|-][count] verb [+|-][count]entity [=buffer]
//
// with no blanks inside it and blanks between commands optional, so that
// "3C2L" is two commands. A word is matched as the longest verb or entity
// it begins with: "DEW" is D with the entity EW, "CHG" is C and then "HG",
// which is no command. A repeat group, count(commands), is read whole to
// its ")" before any of it runs.

// The messages a command line's errors give (P01).
const (
	nkErrSubcommand  = "Invalid subcommand"
	nkErrEntity      = "Invalid entity"
	nkErrParenthesis = "Parenthesis mismatch"
	nkErrNumeric     = "Numeric value illegal"
)

// maxCount is the largest count a command or an entity takes; a larger
// one is "Numeric value illegal" (P01: 32767C, then 32768C and 99999C).
const maxCount = 32767

// nkSyntax is what a verb takes after its name.
type nkSyntax int

const (
	// synNone is a verb that takes nothing more: ADV, SEL, UNDC.
	synNone nkSyntax = iota

	// synEntity is a verb that takes an entity: D, R, CHGC, FILL, TADJ.
	synEntity

	// synEntityBuffer is an entity and then, if "=" follows, a buffer:
	// CUT and APPEND.
	synEntityBuffer

	// synBuffer is a buffer if "=" follows: PASTE.
	synBuffer

	// synText is text to "^Z" or the line's end: I.
	synText

	// synRest is the rest of the line: EXT's line commands, and what
	// follows QUIT, which is never read (testdata/edt168's E02).
	synRest

	// synString is a string right after the verb: SSEL.
	synString

	// synSubstitute is S's delimited strings.
	synSubstitute
)

// nkVerbs are the nokeypad verbs, with what each takes. GOLD, RESET, and
// the prompt form ?'text' are words of a key's definition only, refused
// at the C* prompt (P02: GOLD is "Invalid subcommand", RESET is R with
// the entity "ESET"); keypad mode reads them in definitions.
var nkVerbs = map[string]nkSyntax{
	"ADV": synNone, "APPEND": synEntityBuffer, "ASC": synNone,
	"BACK": synNone, "BELL": synNone,
	"CHGC": synEntity, "CHGL": synEntity, "CHGU": synEntity, "CLSS": synNone, "CUT": synEntityBuffer,
	"D": synEntity, "DATE": synNone, "DEFK": synNone, "DESEL": synNone, "DLWC": synNone,
	"DMOV": synNone, "DUPC": synNone,
	"EX": synNone, "EXT": synRest,
	"FILL": synEntity, "HELP": synNone, "I": synText, "KS": synNone,
	"PASTE": synBuffer, "QUIT": synRest,
	"R": synEntity, "REF": synNone,
	"S": synSubstitute, "SEL": synNone, "SHL": synNone, "SHR": synNone, "SN": synNone,
	"SSEL": synString,
	"TAB":  synNone, "TADJ": synEntity, "TC": synNone, "TD": synNone, "TGSEL": synNone,
	"TI": synNone, "TOP": synNone,
	"UNDC": synNone, "UNDL": synNone, "UNDW": synNone, "XLATE": synNone,
}

// nkEntities are the entity words (SR is the select range, V the
// vertical move). A string is an entity too.
var nkEntities = []string{
	"C", "L", "BL", "EL", "NL", "W", "BW", "EW", "SEN", "BSEN", "ESEN",
	"PAR", "BPAR", "EPAR", "PAGE", "BPAGE", "EPAGE", "BR", "ER", "SR", "V",
}

// nkWords and nkEntityWords are the words a command and an entity are
// matched against, the longest first.
var nkWords, nkEntityWords = func() ([]string, []string) {
	var all []string
	for v := range nkVerbs {
		all = append(all, v)
	}

	all = append(all, nkEntities...)
	ents := append([]string(nil), nkEntities...)

	byLength := func(w []string) {
		sort.Slice(w, func(i, j int) bool {
			if len(w[i]) != len(w[j]) {
				return len(w[i]) > len(w[j])
			}

			return w[i] < w[j]
		})
	}

	byLength(all)
	byLength(ents)

	return all, ents
}()

// isNKEntity reports whether w is an entity word.
func isNKEntity(w string) bool {
	for _, e := range nkEntities {
		if e == w {
			return true
		}
	}

	return false
}

// nkEntity is an entity as read: its sign (+1, -1, 0 for none), its
// count (-1 for none), and its word, or the string it searches for.
type nkEntity struct {
	sign  int
	count int
	name  string

	// isString says the entity is a string, str its text; "" is the
	// search string again ("" or '').
	isString bool
	str      string

	// way is the direction a move to a string gives with ADV or BACK
	// right after it ("x"BACK), 0 for none: the search goes that way,
	// and the direction is set to it if the string is found (M02: after
	// a failed "Delta"BACK, C still went forward).
	way int
}

// nkCommand is one command as read.
type nkCommand struct {
	// sign and count are the command's own, before its verb: +1, -1, or 0
	// for none, and -1 for no count.
	sign  int
	count int

	// verb is the verb, "" for the move command (an entity alone), "("
	// for a repeat group, whose commands are group.
	verb  string
	group []nkCommand

	// ent is the entity of the move command and of a verb that takes one.
	ent nkEntity

	// buf is the buffer named after "=", "" for none (CUT, APPEND, PASTE).
	buf string

	// text is I's text, EXT's line, and SSEL's string; at is where EXT's
	// line begins in the command line. open says I's text ran to the
	// line's end, with no ^Z.
	text string
	at   int
	open bool

	// S's delimited strings: s1 and s2, and parts, how many of the three
	// delimiters were there (0 for S alone).
	s1, s2 string
	parts  int

	// code is ^c's character.
	code byte
}

// nkError is a command line's error, said with a BEL before it.
type nkError struct{ msg string }

func (e *nkError) Error() string { return e.msg }

// nkReader reads a command line's commands one at a time.
type nkReader struct {
	text string
	pos  int

	// stale is the terminal's read buffer, whose bytes past the line are
	// those an earlier, longer read left there: "^" at the line's end
	// takes the next one (Decision 11).
	stale []byte

	// started says a command has been read: a blank before the line's
	// end is an error after one, not before (P01's " 3C" and "3C ").
	started bool
}

// newNKReader reads text, with stale as the read buffer it was read into.
func newNKReader(text string, stale []byte) *nkReader {
	return &nkReader{text: text, stale: stale}
}

func (r *nkReader) peek() byte {
	if r.pos >= len(r.text) {
		return 0
	}

	return r.text[r.pos]
}

func (r *nkReader) atEnd() bool { return r.pos >= len(r.text) }

func (r *nkReader) blanks() bool {
	start := r.pos
	for !r.atEnd() && (r.text[r.pos] == ' ' || r.text[r.pos] == '\t') {
		r.pos++
	}

	return r.pos > start
}

// next reads the next command, nil at the line's end. A ")" outside a
// group ends the line, as nothing after it is read (P01's "3C)" moves
// three; what follows a ")" is unconfirmed).
func (r *nkReader) next() (*nkCommand, *nkError) {
	blank := r.blanks()

	if r.atEnd() {
		if blank && r.started {
			return nil, &nkError{nkErrSubcommand}
		}

		return nil, nil
	}

	if r.peek() == ')' {
		r.pos = len(r.text)

		return nil, nil
	}

	r.started = true

	return r.command()
}

// command reads one command: its sign and count, then a verb, an entity,
// a string, ^c, or a repeat group.
func (r *nkReader) command() (*nkCommand, *nkError) {
	cmd := &nkCommand{count: -1}

	cmd.sign = r.signs()

	count, err := r.count()
	if err != nil {
		return nil, err
	}

	cmd.count = count

	if c := r.peek(); count >= 0 && (c == '+' || c == '-') {
		// A count before a signed entity is the entity's: keypad mode puts
		// a GOLD count before a key's definition, so GOLD 10 DOWN is
		// 10+V (testdata/edt170's G01; unconfirmed at the C* prompt).
		sign := r.signs()

		word := r.longest(nkEntityWords)
		if word == "" {
			return nil, &nkError{nkErrSubcommand}
		}

		cmd.ent = nkEntity{sign: sign, count: count, name: word}
		cmd.sign, cmd.count = 0, -1

		return cmd, nil
	}

	switch c := r.peek(); {
	case c == '(':
		// A sign before a group is ignored (P01's -2(C) went forward).
		r.pos++
		cmd.verb = "("
		cmd.sign = 0

		group, err := r.group()
		if err != nil {
			return nil, err
		}

		cmd.group = group

		return cmd, nil

	case r.atQuote():
		cmd.ent = nkEntity{sign: cmd.sign, count: cmd.count, isString: true, str: r.quoted()}
		cmd.sign, cmd.count = 0, -1

		switch save := r.pos; r.longest(nkWords) {
		case "ADV":
			cmd.ent.way = 1
		case "BACK":
			cmd.ent.way = -1
		default:
			r.pos = save
		}

		return cmd, nil

	case c == '^':
		r.pos++
		cmd.verb = "^"
		cmd.code = r.circumflex()

		return cmd, nil
	}

	word := r.longest(nkWords)
	if word == "" {
		return nil, &nkError{nkErrSubcommand}
	}

	if isNKEntity(word) {
		// The move command: the count and sign are the entity's.
		cmd.ent = nkEntity{sign: cmd.sign, count: cmd.count, name: word}
		cmd.sign, cmd.count = 0, -1

		return cmd, nil
	}

	cmd.verb = word

	return cmd, r.operands(cmd, nkVerbs[word])
}

// signs reads the signs before a count, the last one winning (P01: -+3C
// went forward, +-C and --C backward).
func (r *nkReader) signs() int {
	sign := 0

	for {
		switch r.peek() {
		case '+':
			sign = 1
		case '-':
			sign = -1
		default:
			return sign
		}

		r.pos++
	}
}

// count reads a count, -1 for none; leading zeros are taken (00003C).
func (r *nkReader) count() (int, *nkError) {
	start := r.pos
	n := 0

	for !r.atEnd() && isDigit(r.peek()) {
		if n <= maxCount {
			n = n*10 + int(r.peek()-'0')
		}

		r.pos++
	}

	switch {
	case r.pos == start:
		return -1, nil
	case n > maxCount:
		return 0, &nkError{nkErrNumeric}
	}

	return n, nil
}

// longest reads the longest of words (in capitals, the longest first)
// that the text at the reader begins with, in either case; "" for none.
func (r *nkReader) longest(words []string) string {
	end := r.pos
	for end < len(r.text) && isLetter(r.text[end]) {
		end++
	}

	letters := strings.ToUpper(r.text[r.pos:end])

	for _, w := range words {
		if strings.HasPrefix(letters, w) {
			r.pos += len(w)

			return w
		}
	}

	return ""
}

// group reads a repeat group's commands, after its "(", to its ")".
// Blanks are taken anywhere between them (P01's "3( C )").
func (r *nkReader) group() ([]nkCommand, *nkError) {
	var cmds []nkCommand

	for {
		r.blanks()

		switch r.peek() {
		case 0:
			return nil, &nkError{nkErrParenthesis}
		case ')':
			r.pos++

			return cmds, nil
		}

		cmd, err := r.command()
		if err != nil {
			return nil, err
		}

		cmds = append(cmds, *cmd)
	}
}

// atQuote reports whether a string's opening quote is at the reader: ',
// ", or a NUL, which FIND's preset quotes its prompt's answer with
// (testdata/edt170's K01, the phase doc's Decision 2).
func (r *nkReader) atQuote() bool {
	if r.atEnd() {
		return false
	}

	c := r.peek()

	return c == '"' || c == '\'' || c == 0
}

// quoted reads a string in quotes, at its opening quote: the text to the
// same quote again, or to the line's end if it isn't closed. A quote
// doubled is no escape: 'it”s' is 'it' and then 's' (M07).
func (r *nkReader) quoted() string {
	q := r.text[r.pos]
	r.pos++

	end := strings.IndexByte(r.text[r.pos:], q)
	if end < 0 {
		s := r.text[r.pos:]
		r.pos = len(r.text)

		return s
	}

	s := r.text[r.pos : r.pos+end]
	r.pos += end + 1

	return s
}

// circumflex reads ^c's character, after the "^": the next byte, a small
// letter made a capital, less 64, wrapping past zero (I01: ^G, ^[ for
// ESC, ^z as ^Z, ^? as <XFF>, which is "?" less 64). At the line's end
// the byte is the one after the line in the read buffer (Y06), a NUL past
// it, so <XC0> (edt168d's Z05, twice). A digit or other sign less 64
// is unconfirmed.
func (r *nkReader) circumflex() byte {
	var c byte

	switch {
	case !r.atEnd():
		c = r.text[r.pos]
		r.pos++
	case r.pos < len(r.stale):
		c = r.stale[r.pos]
	}

	if c >= 'a' && c <= 'z' {
		c -= 'a' - 'A'
	}

	return c - 0x40
}

// operands reads what a verb takes after its name.
func (r *nkReader) operands(cmd *nkCommand, syn nkSyntax) *nkError {
	switch syn {
	case synEntity, synEntityBuffer:
		ent, err := r.entity()
		if err != nil {
			return err
		}

		cmd.ent = *ent

		if syn == synEntityBuffer {
			return r.bufferName(cmd)
		}

	case synBuffer:
		return r.bufferName(cmd)

	case synText:
		// I's text runs to ^Z, which may be followed by more commands, or
		// to the line's end; a "^" before anything else is text (I01's
		// Ix^My^Z inserted x^My). A Ctrl/Z character ends it too (edt170c's
		// K03: Ctrl/K's `IDr. ` and Ctrl/Z).
		rest := r.text[r.pos:]

		end, n := strings.Index(strings.ToUpper(rest), "^Z"), 2
		if z := strings.IndexByte(rest, 0x1A); z >= 0 && (end < 0 || z < end) {
			end, n = z, 1
		}

		if end < 0 {
			cmd.text, cmd.open = rest, true
			r.pos = len(r.text)
		} else {
			cmd.text = rest[:end]
			r.pos += end + n
		}

	case synRest:
		r.blanks()
		cmd.text, cmd.at = r.text[r.pos:], r.pos
		r.pos = len(r.text)

	case synString:
		// SSEL takes a string right after it, nothing else (B01: SSEL alone
		// and SSEL 'x' are "Invalid entity").
		if c := r.peek(); c != '"' && c != '\'' {
			return &nkError{nkErrEntity}
		}

		cmd.text = r.quoted()

	case synSubstitute:
		return r.substitute(cmd)
	}

	return nil
}

// entity reads a verb's entity: its sign, count, and word or string.
// Anything else, a count with no word after it included, is "Invalid
// entity" (P01's D, DZ, D3; P02's D?'What? ').
func (r *nkReader) entity() (*nkEntity, *nkError) {
	ent := &nkEntity{sign: r.signs()}

	count, err := r.count()
	if err != nil {
		return nil, err
	}

	ent.count = count

	if r.atQuote() {
		ent.isString = true
		ent.str = r.quoted()

		return ent, nil
	}

	ent.name = r.longest(nkEntityWords)
	if ent.name == "" {
		return nil, &nkError{nkErrEntity}
	}

	return ent, nil
}

// bufferName reads "=name" after CUT's, APPEND's, or PASTE's entity, if
// "=" is there: no blank may come before it (B01's "PASTE =SAVE" is PASTE
// and then "Invalid subcommand"). A name that isn't one is "Invalid
// subcommand" (unconfirmed).
func (r *nkReader) bufferName(cmd *nkCommand) *nkError {
	if r.peek() != '=' {
		return nil
	}

	r.pos++
	start := r.pos

	if !isLetter(r.peek()) {
		return &nkError{nkErrSubcommand}
	}

	for !r.atEnd() {
		c := r.peek()
		if !isLetter(c) && !isDigit(c) && c != '_' {
			break
		}

		r.pos++
	}

	cmd.buf = strings.ToUpper(r.text[start:r.pos])

	return nil
}

// substitute reads S's /s1/s2/: a delimiter that isn't a letter (a digit
// may be: B02's S1x1y1) and the strings between three of them. S alone,
// at the line's end or before a blank, takes both from the search and
// substitute buffers; a letter after S is "Invalid subcommand" (Sapb).
// An unclosed S/x/y takes y to the line's end (unconfirmed: B02 found no
// x to show it).
func (r *nkReader) substitute(cmd *nkCommand) *nkError {
	d := r.peek()

	switch {
	case d == 0 || d == ' ' || d == '\t':
		return nil
	case isLetter(d):
		return &nkError{nkErrSubcommand}
	}

	r.pos++
	cmd.parts = 1

	part := func() string {
		rest := r.text[r.pos:]

		end := strings.IndexByte(rest, d)
		if end < 0 {
			r.pos = len(r.text)

			return rest
		}

		r.pos += end + 1
		cmd.parts++

		return rest[:end]
	}

	cmd.s1 = part()
	if cmd.parts == 2 {
		cmd.s2 = part()
	}

	return nil
}
