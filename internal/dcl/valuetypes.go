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
}

// readQuoted reads a $QUOTED_STRING value: a string in quotation marks,
// "" standing for one inside it, returned with its quotation marks.
// Anything else is CLI$_IVVALU (unconfirmed: VMS's message for an
// unquoted one is the probe's P3).
func readQuoted(s string) (token, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(s, `"`) {
		segment, _, _ := readValueToken(s)

		return "", "", vmserrors.NewSegment(vmserrors.CLI_IVVALU, segment)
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
// ")", quoted text skipped, returned with its parentheses. Anything else
// is CLI$_NOPAREN.
func readParenValue(s string) (token, rest string, err error) {
	s = strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(s, "(") {
		segment, _, _ := readValueToken(s)

		return "", "", vmserrors.NewSegment(vmserrors.CLI_NOPAREN, segment)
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

	if quoted {
		return "", "", vmserrors.New(vmserrors.CLI_UNTERMSTR)
	}

	return s, "", nil
}

// parseNumber reads a $NUMBER: a decimal integer, or one in octal or
// hexadecimal after %O or %X (%D is decimal), with an optional sign
// before it. A bad one is CLI$_NUMBER, its segment the value. Whether VMS
// takes a sign is unconfirmed (P3).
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
// with its missing fields zeros, as $BINTIM reads a delta time: "3
// 04:00:00.00". A day count is under 10,000, and the others in range;
// one that isn't is CLI$_IVDTIME, its segment the value. (The form VMS
// gives is unconfirmed until the probe's P3.)
func convertDeltaTime(token string) (string, error) {
	bad := vmserrors.NewSegment(vmserrors.CLI_IVDTIME, token)

	days, clock := "0", token
	if d, rest, ok := strings.Cut(token, "-"); ok {
		clock = rest
		if d != "" {
			days = d
		}
	}

	nDays, err := strconv.Atoi(days)
	if err != nil || nDays < 0 || nDays > 9999 {
		return "", bad
	}

	seconds, fraction, hasFraction := strings.Cut(clock, ".")

	fields := strings.Split(seconds, ":")
	if len(fields) > 3 || hasFraction && len(fields) < 3 {
		return "", bad
	}

	limits := []int{23, 59, 59}
	values := []int{0, 0, 0}

	for i, f := range fields {
		if f == "" {
			continue
		}

		n, err := strconv.Atoi(f)
		if err != nil || n < 0 || n > limits[i] {
			return "", bad
		}

		values[i] = n
	}

	hundredths := 0

	if fraction != "" {
		n, err := strconv.Atoi((fraction + "00")[:2])
		if err != nil || strings.Trim(fraction, "0123456789") != "" {
			return "", bad
		}

		hundredths = n
	}

	return fmt.Sprintf("%d %02d:%02d:%02d.%02d", nDays, values[0], values[1], values[2], hundredths), nil
}

// convertExpression is a $dcl_expression value's value, by opts' Evaluate
// (kept as typed without one).
func convertExpression(token string, opts *ParseOptions) (string, error) {
	if opts == nil || opts.Evaluate == nil {
		return token, nil
	}

	return opts.Evaluate(token)
}
