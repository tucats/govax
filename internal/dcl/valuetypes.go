package dcl

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The value types CLD has beyond govax's own (the CDU manual, 1.4.2.1;
// docs/planning/PHASE-142 - DCL API support.md, Decision 12): how each is
// read off the command line, and what it becomes.

// ParseOptions are what a parse asks of its caller, which knows the
// process: the terminal, the clock, and DCL's symbols.
type ParseOptions struct {
	// Ask, when not nil, asks at the terminal for a required parameter the
	// line doesn't give (ParsePrompting).
	Ask func(prompt string) (reply string, ok bool)

	// ParseTime reads a $DATETIME value as DCL reads an absolute or
	// combination time, as a VMS time. Without it the value is kept as
	// typed.
	ParseTime func(text string) (uint64, bool)

	// Evaluate evaluates a $dcl_expression value as DCL evaluates an
	// expression, its value as text. Without it the value is kept as
	// typed.
	Evaluate func(text string) (string, error)

	// Verb, when not "", is the verb the line's first word means, already
	// matched by the caller (a process's command table, which matches
	// among its own verbs and the grammar's: MatchVerbName); its name or
	// an alias's.
	Verb string

	// edits collects, for the parse under way, the values it converted
	// (Result.edits).
	edits *[]lineEdit
}

// edit records that the value typed as from was converted to to, for
// $LINE.
func (o *ParseOptions) edit(from, to string) {
	if o != nil && o.edits != nil && from != to {
		*o.edits = append(*o.edits, lineEdit{from: from, to: to})
	}
}

// readQuoted reads a $QUOTED_STRING value: a string in quotation marks,
// "" standing for one inside it, returned with its quotation marks; or,
// without them, a plain value, as VMS 7.1 took one (the probe's T23,
// "bare" giving "BARE").
func readQuoted(s string) (token, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(s, `"`) {
		return readValueToken(s)
	}

	for i := 1; i < len(s); i++ {
		if s[i] != '"' {
			continue
		}

		if i+1 < len(s) && s[i+1] == '"' {
			i++

			continue
		}

		return s[:i+1], s[i+1:], nil
	}

	return "", "", vmserrors.New(vmserrors.CLI_UNTERMSTR)
}

// readParenValue reads a $PARENTHESIZED_VALUE: "(" to its matching
// ")", quoted text skipped, returned with its parentheses; or, without
// them, a plain value, as VMS 7.1 took one (the probe's T25).
func readParenValue(s string) (token, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(s, "(") {
		return readValueToken(s)
	}

	end, ok := matchingParen(s)
	if !ok {
		return "", "", vmserrors.NewSegment(vmserrors.CLI_NOPAREN, s)
	}

	return s[:end+1], s[end+1:], nil
}

// matchingParen is the index of the ")" that closes s's opening "(",
// quoted text skipped.
func matchingParen(s string) (int, bool) {
	depth, quoted := 0, false

	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}

	return 0, false
}

// readDCLExpression reads a $dcl_expression value: a parenthesized one
// whole, else a token up to a blank, "/", ",", or (in a list) ")", its
// quoted strings whole and kept.
func readDCLExpression(s string, paren bool) (token, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if strings.HasPrefix(s, "(") {
		if end, ok := matchingParen(s); ok {
			return s[:end+1], s[end+1:], nil
		}

		return "", "", vmserrors.NewSegment(vmserrors.CLI_NOPAREN, s)
	}

	quoted := false

	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == ' ' || c == '\t' || c == '/' || c == ',' || paren && c == ')':
			return s[:i], s[i:], nil
		}
	}

	// A quoted string with no closing quotation mark runs to the end of
	// the line (readValueToken).
	return s, "", nil
}

// parseNumber reads a $NUMBER: a decimal integer, or one in octal or
// hexadecimal after %O or %X (%D is decimal), with an optional sign
// before it (VMS 7.1 took "-5", T04). A bad one is CLI$_NUMBER, its
// segment the value (T05); digits followed by something that isn't one,
// a letter or a digit, CLI$_PARMDEL, its segment what follows ("1+2"
// gave \+2\, T06).
func parseNumber(token string) (int64, error) {
	text, negative := token, false

	if len(text) > 0 && (text[0] == '-' || text[0] == '+') {
		negative, text = text[0] == '-', text[1:]
	}

	base := 10

	if len(text) >= 2 && text[0] == '%' {
		switch text[1] {
		case 'X':
			base = 16
		case 'O':
			base = 8
		case 'D':
		default:
			return 0, vmserrors.NewSegment(vmserrors.CLI_NUMBER, token)
		}

		text = text[2:]
	}

	end := 0
	for end < len(text) && isSymbolChar(text[end]) && text[end] != '$' && text[end] != '_' {
		end++
	}

	if end > 0 && end < len(text) {
		return 0, vmserrors.NewSegment(vmserrors.CLI_PARMDEL, text[end:])
	}

	n, err := strconv.ParseUint(text, base, 32)
	if err != nil || text == "" {
		return 0, vmserrors.NewSegment(vmserrors.CLI_NUMBER, token)
	}

	if negative {
		return -int64(n), nil
	}

	return int64(n), nil
}

// The months as VMS abbreviates them.
var vmsMonths = [12]string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}

// absoluteTimeText writes a VMS time as DCL gives a $DATETIME value:
// "9-OCT-2026 14:23:45.12", the form $BINTIM reads. (Unconfirmed until
// the probe's P3: whether VMS pads the day with a blank, as $ASCTIM does,
// or puts a colon after the date.)
func absoluteTimeText(v uint64) string {
	t := vmsdef.GoTime(v)

	return fmt.Sprintf("%d-%s-%04d %02d:%02d:%02d.%02d", t.Day(), vmsMonths[t.Month()-1], t.Year(),
		t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/10_000_000)
}

// convertDateTime is a $DATETIME value as the absolute time it names, by
// opts' ParseTime (kept as typed without one); one it can't read is
// CLI$_IVATIME, its segment the value.
func convertDateTime(token string, opts *ParseOptions) (string, error) {
	if opts == nil || opts.ParseTime == nil {
		return token, nil
	}

	v, ok := opts.ParseTime(token)
	if !ok {
		return "", vmserrors.NewSegment(vmserrors.CLI_IVATIME, token)
	}

	return absoluteTimeText(v), nil
}

// convertDeltaTime is a $DELTATIME value, [dddd-][hh[:mm[:ss[.cc]]]],
// as VMS 7.1's DCL gave one (the probe's T13, R02, R07): the day count, a
// blank, and the time, each field as typed; a missing day count "0", a
// missing hour "0", the other missing fields "00" ("0:10" is "0
// 0:10:00.00", "1-" "1 0:00:00.00"). A bad one is CLI$_IVDTIME, its
// segment the text so rebuilt as far as VMS showed it (round 2's R01 to
// R06; a rule that fits those six, unconfirmed beyond them): cut at a
// misplaced "." ("1:2.5" is \0 1:2\); whole for a field out of range (a
// day count over 9,999, an hour over 23: \10000 0\, \1 25:00\); and for
// a field that isn't a number, without its last two characters ("AB:CD"
// is \0 AB:\, "X" \0\, and "XYZ" \0 X\, RUN/DELAY=XYZ in
// docs/planning/PHASE-174 - RUN process.md, A.7, 7).
func convertDeltaTime(token string) (string, error) {
	fail := func(segment string) error {
		return vmserrors.NewSegment(vmserrors.CLI_IVDTIME, strings.TrimRight(segment, " "))
	}

	days, clock := "0", token
	if d, rest, ok := strings.Cut(token, "-"); ok {
		clock = rest
		if d != "" {
			days = d
		}
	}

	if clock == "" {
		clock = "0"
	}

	seconds, fraction, hasFraction := strings.Cut(clock, ".")
	fields := strings.Split(seconds, ":")
	built := days + " "

	if len(fields) > 3 || hasFraction && len(fields) < 3 {
		return "", fail(built + seconds)
	}

	whole := built + clock

	digits := func(f string) bool { return f != "" && strings.Trim(f, "0123456789") == "" }

	numeric := digits(days) && (!hasFraction || digits(fraction))
	for _, f := range fields {
		numeric = numeric && (f == "" || digits(f))
	}

	if !numeric {
		return "", fail(whole[:max(0, len(whole)-2)])
	}

	limits := []int{23, 59, 59}
	text := []string{"0", "00", "00"}

	for i, f := range fields {
		if f == "" {
			continue
		}

		if n, err := strconv.Atoi(f); err != nil || n > limits[i] {
			return "", fail(whole)
		}

		text[i] = f
	}

	if n, err := strconv.Atoi(days); err != nil || n > 9999 || len(fraction) > 2 {
		return "", fail(whole)
	}

	hundredths := "00"
	if fraction != "" {
		hundredths = fraction
	}

	return days + " " + text[0] + ":" + text[1] + ":" + text[2] + "." + hundredths, nil
}

// convertExpression is a $dcl_expression value's value, by opts' Evaluate
// (kept as typed without one).
func convertExpression(token string, opts *ParseOptions) (string, error) {
	if opts == nil || opts.Evaluate == nil {
		return token, nil
	}

	return opts.Evaluate(token)
}
