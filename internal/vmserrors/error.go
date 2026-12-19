package vmserrors

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
)

// argFormatters maps a message-text substitution marker (the character(s)
// following '!') to a function that renders one Argument as text. Two-
// character markers are tried before one-character ones (see Error below),
// so "!XL"/"!XW"/"!XB" are matched in preference to the bare "!X".
//
// This is deliberately a table, not a switch, so a new marker is one map
// entry rather than another branch (see feedback on table-driven dispatch
// for the instruction/RTL/shim tables elsewhere in this codebase).
var argFormatters = map[string]func(a any) (string, bool){
	// Hexadecimal, no padding.
	"X": func(a any) (string, bool) {
		v, ok := toUint64(a)
		if !ok {
			return "", false
		}

		return strconv.FormatUint(v, 16), true
	},
	// Hexadecimal, zero-padded to a byte/word/longword width -- VMS FAO-
	// style !XB/!XW/!XL, used for addresses and register/status dumps
	// where fixed width matters more than a shortest-form fidelity.
	"XB": func(a any) (string, bool) { return fixedHex(a, 2) },
	"XW": func(a any) (string, bool) { return fixedHex(a, 4) },
	"XL": func(a any) (string, bool) { return fixedHex(a, 8) },
	// Decimal, no padding.
	"D": func(a any) (string, bool) {
		v, ok := toInt64(a)
		if !ok {
			return "", false
		}

		return strconv.FormatInt(v, 10), true
	},
	// Unsigned decimal (longword) -- VMS FAO-style !UL.
	"UL": func(a any) (string, bool) {
		v, ok := toUint64(a)
		if !ok {
			return "", false
		}

		return strconv.FormatUint(v, 10), true
	},
	// String, verbatim.
	"S": func(a any) (string, bool) {
		v, ok := a.(string)

		return v, ok
	},
	// String, double-quoted -- for token/symbol/name arguments where the
	// original Go error text used %q.
	"Q": func(a any) (string, bool) {
		v, ok := a.(string)
		if !ok {
			return "", false
		}

		return strconv.Quote(v), true
	},
	// A single character, from a rune/byte/integer argument.
	"C": func(a any) (string, bool) {
		v, ok := toInt64(a)
		if !ok {
			return "", false
		}

		return string(rune(v)), true
	},
}

// fixedHex renders a as zero-padded lowercase hex, width hex digits wide
// (wider values are not truncated, matching Go's own %0*x behavior).
func fixedHex(a any, width int) (string, bool) {
	v, ok := toUint64(a)
	if !ok {
		return "", false
	}

	return fmt.Sprintf("%0*X", width, v), true
}

// toUint64 converts any of Go's integer types (signed or unsigned, any
// width) to a uint64 for formatting. This is deliberately more permissive
// than requiring callers to construct a uint32 argument by hand.
func toUint64(a any) (uint64, bool) {
	switch v := a.(type) {
	case int:
		return uint64(v), true
	case int8:
		return uint64(v), true
	case int16:
		return uint64(v), true
	case int32:
		return uint64(v), true
	case int64:
		return uint64(v), true
	case uint:
		return uint64(v), true
	case uint8:
		return uint64(v), true
	case uint16:
		return uint64(v), true
	case uint32:
		return uint64(v), true
	case uint64:
		return v, true
	case uintptr:
		return uint64(v), true
	default:
		return 0, false
	}
}

// toInt64 converts any of Go's integer types to an int64 for formatting.
func toInt64(a any) (int64, bool) {
	switch v := a.(type) {
	case int:
		return int64(v), true
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case uint:
		return int64(v), true
	case uint8:
		return int64(v), true
	case uint16:
		return int64(v), true
	case uint32:
		return int64(v), true
	case uint64:
		return int64(v), true
	case uintptr:
		return int64(v), true
	default:
		return 0, false
	}
}

func (e VMSError) Error() string {
	if e.Segment == "" {
		return e.message()
	}

	return e.message() + "\n" + segmentLine(e.Segment)
}

// maxSegmentLine is the longest segment line VMS shows: 255 characters,
// " \" and the closing "\" among them, which a longer one loses (VMS 7.3's
// TKNOVF of a 300-character value, testdata/dcl50's F10).
const maxSegmentLine = 255

// SegmentLine is the line under a message that shows the part of the
// command it is about: " \SEGMENT\".
func SegmentLine(segment string) string { return segmentLine(segment) }

// segmentLine is SegmentLine.
func segmentLine(segment string) string {
	line := " \\" + segment + "\\"

	return line[:min(len(line), maxSegmentLine)]
}

// message is the error's message, without its segment line.
func (e VMSError) message() string {
	msg, ok := Messages[e.Status]
	if !ok {
		msg = "SYSTEM-F-UNKNOWNERR, Unknown error " + fmt.Sprintf("%08X", e.Status)

		if len(e.Arguments) > 0 {
			msg = msg + " ["

			for idx, arg := range e.Arguments {
				if idx > 0 {
					msg = msg + ", "
				}

				if t, ok := arg.(string); ok {
					msg = msg + strconv.Quote(t)
				} else {
					msg = msg + fmt.Sprintf("%v", arg)
				}
			}

			msg = msg + "]"
		}

		return appendCause(msg, e.Cause)
	}

	if len(e.Arguments) == 0 {
		return appendCause(msg, e.Cause)
	}

	// Scan over the message, and insert positional substitutions from
	// the error string using arguments. The argument must be a type
	// accepted by the marker's formatter (see argFormatters); a mismatch
	// (e.g. a string argument for a numeric marker) leaves the marker
	// text in place rather than substituting garbage, since the error
	// string has no way to know the memory contents a real VMS !S/!AS
	// argument would dereference.
	var b strings.Builder

	argIndex := 0

	for i := 0; i < len(msg); i++ {
		// FAO's !%S: an "s" when the last number formatted isn't 1, in
		// the case of the letter before it ("1 user file", "2 user
		// files"). It takes no argument of its own.
		if strings.HasPrefix(msg[i:], "!%S") && argIndex > 0 {
			if n, ok := toUint64(e.Arguments[argIndex-1]); ok && n != 1 {
				if i > 0 && msg[i-1] >= 'A' && msg[i-1] <= 'Z' {
					b.WriteByte('S')
				} else {
					b.WriteByte('s')
				}
			}

			i += 2

			continue
		}

		if msg[i] != '!' || i+1 >= len(msg) || argIndex >= len(e.Arguments) {
			b.WriteByte(msg[i])

			continue
		}

		arg := e.Arguments[argIndex]

		// Try the longest marker first (two characters after '!') so
		// "!XL" isn't misread as "!X" followed by a literal "L".
		markerLen := 0
		rendered := ""
		matched := false

		if i+2 < len(msg) {
			if fn, ok := argFormatters[msg[i+1:i+3]]; ok {
				if text, ok := fn(arg); ok {
					rendered, matched, markerLen = text, true, 2
				}
			}
		}

		if !matched {
			if fn, ok := argFormatters[msg[i+1:i+2]]; ok {
				if text, ok := fn(arg); ok {
					rendered, matched, markerLen = text, true, 1
				}
			}
		}

		if !matched {
			b.WriteByte(msg[i])

			continue
		}

		b.WriteString(rendered)

		argIndex++
		i += markerLen
	}

	return appendCause(b.String(), e.Cause)
}

// showCause says whether a message shows the Go error it wraps
// (ShowCause).
var showCause atomic.Bool

// CauseSetting is the configuration key that shows a message's Go cause
// (ShowCause).
const CauseSetting = "vax.messages.cause"

// ShowCause sets whether a VMSError's message is followed by the Go error
// it wraps, on a line of its own, for debugging:
//
//	%DCL-E-LINKING, ...
//	-GOVAX-I-CAUSE, rms: reading X.OBJ: ...
//
// Off, the default, a message holds only its VMS text: Go's text is never
// part of what a user is shown (docs/planning/PHASE-157 - normalized
// messages.md, D.4). The cause stays reachable by errors.Is and
// errors.As either way. The configuration key CauseSetting sets it as
// govax starts.
func ShowCause(on bool) { showCause.Store(on) }

// CauseShown reports whether ShowCause is on: whether a message that
// reports an error should follow it with the error's Go text, on a
// -GOVAX-I-CAUSE line.
func CauseShown() bool { return showCause.Load() }

// Reason is a fact a message's text has no room for, written for the
// user: a VMSError that wraps one (Wrap) shows it on a line of its own
// under the message, as VMS shows a second condition, whatever ShowCause
// says:
//
//	%GOVAX-W-SYSGRAMMAR, DUA0:[SYSTEM.SYSMGR]CONSOLE.DCL on the system volume not used
//	-GOVAX-I-REASON, it has no EXIT
type Reason string

func (r Reason) Error() string { return string(r) }

// Detail is a cause whose lines are already written to go under a
// message, as VMS shows a second condition there ("-RMS-E-FNF, file not
// found"), and the error they were written from, which errors.Is and
// errors.As still reach (rms.Explain makes one):
//
//	%GOVAX-W-PAGEFILE, page file not closed
//	-RMS-F-WER, file write error
type Detail struct {
	// Lines are the lines under the message, without a final newline.
	Lines string

	// Err is the error the lines say.
	Err error
}

func (d Detail) Error() string { return d.Lines }

// Unwrap is the error the lines say.
func (d Detail) Unwrap() error { return d.Err }

// appendCause is msg, followed on lines of their own by what cause says
// for the user: a Detail's lines, another message (a VMSError or a
// ConditionError) as a second condition, or a Reason. Go's own text of cause
// never follows, unless ShowCause is on, when it comes last, on a
// -GOVAX-I-CAUSE line, for debugging (docs/planning/PHASE-157 -
// normalized messages.md, D.4). A Detail's lines are complete as they
// are: whoever wrote them added that line already, if it was wanted.
func appendCause(msg string, cause error) string {
	if cause == nil {
		return msg
	}

	var (
		detail    Detail
		message   VMSError
		condition ConditionError
	)

	switch {
	case errors.As(cause, &detail):
		return msg + "\n" + detail.Lines
	case errors.As(cause, &message):
		// Another message is a second condition, on a line that starts
		// with "-" (its own Reason, if it has one, under it).
		return msg + "\n-" + strings.TrimPrefix(message.Error(), "%")
	case errors.As(cause, &condition):
		return msg + "\n-" + strings.TrimPrefix(condition.Text, "%")
	}

	var reason Reason
	if errors.As(cause, &reason) {
		msg += "\n-GOVAX-I-REASON, " + string(reason)
	}

	if !showCause.Load() || cause.Error() == string(reason) {
		return msg
	}

	return msg + "\n-GOVAX-I-CAUSE, " + cause.Error()
}

// AsReason is err as the cause of a message (Wrap), for an error whose
// text is a sentence govax wrote for the user ("lbr: module X is already
// in the library"): a Detail that shows it as a Reason, its Go package's
// prefix ("lbr: ") taken off, and that errors.Is and errors.As see
// through to err. A message, a Detail, or a Reason already is returned as
// it is; nil is nil. (rms.ExplainOwn shows a file's failure as RMS's
// condition instead.)
func AsReason(err error) error {
	if err == nil || IsMessage(err) {
		return err
	}

	return Detail{Lines: "-GOVAX-I-REASON, " + packagePrefix.ReplaceAllString(err.Error(), ""), Err: err}
}

// IsMessage reports whether err already says itself to the user: a
// message (a VMSError or a ConditionError), lines written to go under one
// (a Detail), or a Reason.
func IsMessage(err error) bool {
	var (
		message   VMSError
		condition ConditionError
		detail    Detail
		reason    Reason
	)

	return errors.As(err, &message) || errors.As(err, &condition) ||
		errors.As(err, &detail) || errors.As(err, &reason)
}

// packagePrefix is the name of the Go package an error's text starts
// with, by Go's custom ("lbr: "), which a user has no use for.
var packagePrefix = regexp.MustCompile(`^[a-z][a-z0-9]*: `)
