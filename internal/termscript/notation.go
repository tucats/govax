package termscript

import (
	"fmt"
	"strings"
)

// controlNames are the ASCII names of the control characters 0x00 to
// 0x1F, in order: the names the notation writes them by.
var controlNames = [32]string{
	"NUL", "SOH", "STX", "ETX", "EOT", "ENQ", "ACK", "BEL",
	"BS", "HT", "LF", "VT", "FF", "CR", "SO", "SI",
	"DLE", "DC1", "DC2", "DC3", "DC4", "NAK", "SYN", "ETB",
	"CAN", "EM", "SUB", "ESC", "FS", "GS", "RS", "US",
}

// Bytes that have names of their own beyond the control characters.
const (
	byteSP  = 0x20 // a space: written as itself, except at a line's end
	byteLT  = '<'  // the notation's own opening character
	byteDEL = 0x7F
	byteSS3 = 0x8F // the 8-bit single shift 3, ESC O as one byte
	byteCSI = 0x9B // the 8-bit control sequence introducer, ESC [ as one byte
)

// nameValues maps each name the notation knows, in capitals, to its byte.
// It is built once, from controlNames and the names above.
var nameValues = func() map[string]byte {
	m := map[string]byte{
		"SP":  byteSP,
		"LT":  byteLT,
		"DEL": byteDEL,
		"SS3": byteSS3,
		"CSI": byteCSI,
	}

	for i, name := range controlNames {
		m[name] = byte(i)
	}

	return m
}()

// token returns the notation for one byte: the byte itself when it is a
// printable ASCII character other than "<", and its name in angle
// brackets otherwise.
func token(b byte) string {
	switch {
	case b < 0x20:
		return "<" + controlNames[b] + ">"
	case b == byteLT:
		return "<LT>"
	case b < byteDEL:
		return string(rune(b))
	case b == byteDEL:
		return "<DEL>"
	case b == byteSS3:
		return "<SS3>"
	case b == byteCSI:
		return "<CSI>"
	default:
		return fmt.Sprintf("<x%02X>", b)
	}
}

// EncodeString writes bytes in the notation: what a script's string must
// say to send them, or what a capture shows of them (without the
// capture's line breaks and tags).
func EncodeString(b []byte) string {
	var sb strings.Builder

	for _, c := range b {
		sb.WriteString(token(c))
	}

	return sb.String()
}

// A NotationError is a string the notation can't read: Offset is the
// byte offset in the string of the "<" that starts the bad name.
type NotationError struct {
	Offset int
	Reason string
}

// Error gives the reason in the style of a message's REASON line:
// lowercase, with no period.
func (e *NotationError) Error() string { return e.Reason }

// DecodeString reads a string in the notation and returns the bytes it
// stands for. groups are the last WAIT MATCH's groups, groups[0] for
// <$1>; a <$n> beyond them is an error.
func DecodeString(s string, groups [][]byte) ([]byte, error) {
	return decode(s, groups, false)
}

// CheckString reports whether s can be read by DecodeString, taking any
// <$1> to <$9> as good: a script's strings are checked before the run,
// when no WAIT MATCH has yet set a group.
func CheckString(s string) error {
	_, err := decode(s, nil, true)

	return err
}

// decode is DecodeString and CheckString. With check, each <$n> is taken
// as good and stands for nothing.
func decode(s string, groups [][]byte, check bool) ([]byte, error) {
	out := make([]byte, 0, len(s))

	for i := 0; i < len(s); i++ {
		if s[i] != '<' {
			out = append(out, s[i])

			continue
		}

		// A name runs from the "<" to the next ">".
		end := strings.IndexByte(s[i+1:], '>')
		if end < 0 {
			return nil, &NotationError{Offset: i, Reason: "a < with no closing >, write <LT> for a less-than sign"}
		}

		name := s[i+1 : i+1+end]

		b, group, err := nameByte(name)
		if err != nil {
			return nil, &NotationError{Offset: i, Reason: err.Error()}
		}

		switch {
		case group == 0:
			out = append(out, b)
		case check:
			// A group is checked only for its form before the run.
		case group > len(groups):
			return nil, &NotationError{Offset: i, Reason: fmt.Sprintf("<$%d> has no value, no WAIT MATCH has set it", group)}
		default:
			out = append(out, groups[group-1]...)
		}

		i += end + 1
	}

	return out, nil
}

// nameByte reads one name (what came between "<" and ">"). It returns
// the byte it stands for, or, for <$1> to <$9>, the group's number.
func nameByte(name string) (b byte, group int, err error) {
	switch {
	case len(name) == 2 && name[0] == '$' && name[1] >= '1' && name[1] <= '9':
		// A WAIT MATCH group.
		return 0, int(name[1] - '0'), nil

	case len(name) == 2 && name[0] == '^':
		// A control character as Ctrl/key: <^A> is 0x01, <^[> is ESC,
		// <^?> is DEL. A letter may be in either case.
		c := name[1]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}

		switch {
		case c == '?':
			return byteDEL, 0, nil
		case c >= '@' && c <= '_':
			return c - '@', 0, nil
		}

	case len(name) == 3 && (name[0] == 'x' || name[0] == 'X'):
		// Any byte, as two hexadecimal digits.
		hi, ok1 := hexDigit(name[1])
		lo, ok2 := hexDigit(name[2])

		if ok1 && ok2 {
			return hi<<4 | lo, 0, nil
		}

	default:
		if v, ok := nameValues[strings.ToUpper(name)]; ok {
			return v, 0, nil
		}
	}

	return 0, 0, fmt.Errorf("<%s> is not a name the notation knows", name)
}

// hexDigit is the value of one hexadecimal digit, in either case.
func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}

	return 0, false
}
