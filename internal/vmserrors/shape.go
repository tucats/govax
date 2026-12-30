package vmserrors

import (
	"regexp"
	"strings"
)

// The fields of a message, as bits. They are the message flags of $GETMSG
// and $PUTMSG, and the bits of a process's message mask (JPI$_MSGMASK),
// which SET MESSAGE changes:
//
//	%FACILITY-S-IDENT, text
//
// FieldFacility selects FACILITY, FieldSeverity the letter S, FieldIdent
// IDENT, and FieldText the text.
const (
	FieldText     = 1
	FieldIdent    = 2
	FieldSeverity = 4
	FieldFacility = 8

	// AllFields is every field: what a process starts with.
	AllFields = FieldText | FieldIdent | FieldSeverity | FieldFacility
)

// messageLine matches one line that is a message: "%" or "-", the
// facility's name, the severity's letter, the identification, and then,
// after a comma and a blank, the text. A line of anything else is not
// taken for a message.
var messageLine = regexp.MustCompile(`^([%-])([A-Z0-9$_]+)-([WSEIF?])-([A-Z0-9$_]+)(?:, (.*))?$`)

// Shape rewrites the messages in block with only the fields that fields
// selects, as VMS shows a message to a process that has changed its
// message mask with SET MESSAGE. block is one or more lines, the first a
// message that begins with "%", the others messages that begin with "-"
// or lines that continue a message's text.
//
// The rules are VMS 7.1's (testdata/msg214b, cases Q01 to Q12):
//
//   - The selected fields of the first three are joined by hyphens after
//     the line's first character, and the text follows them after a comma
//     and a blank: "%TYPE-W, error searching for X".
//   - A line after the first begins with "-" only when the facility is
//     shown. Otherwise it begins with "%": "%E-FNF, file not found".
//   - The text alone has no first character, and its first letter is a
//     capital: "File not found".
//   - With the text off, a line that continues a message's text goes too.
//     Such a line begins with a blank, as " \NOSUCHVERB\" does.
//   - A message with no field selected is not shown at all.
//
// A line that is not a message and continues none is kept as it is. With
// every field selected the block is returned unchanged.
//
// Shape keeps the block's line ends: a block that ends with a newline
// still does, unless nothing of it is left, when the result is empty.
func Shape(block string, fields uint32) string {
	fields &= AllFields
	if fields == AllFields || block == "" {
		return block
	}

	body := strings.TrimSuffix(block, "\n")
	ended := body != block

	var (
		out       []string
		inMessage bool // the last message line seen, for a continuation
	)

	for _, line := range strings.Split(body, "\n") {
		// A carriage return before the newline stays with its line.
		text := strings.TrimSuffix(line, "\r")
		cr := line[len(text):]

		m := messageLine.FindStringSubmatch(text)
		if m == nil {
			// A continuation of the message above it, or other text.
			if inMessage && (strings.HasPrefix(text, " ") || strings.HasPrefix(text, "\t")) {
				if fields&FieldText != 0 {
					out = append(out, line)
				}

				continue
			}

			inMessage = false

			out = append(out, line)

			continue
		}

		inMessage = true

		if shaped, shown := shapeLine(m, fields); shown {
			out = append(out, shaped+cr)
		}
	}

	if len(out) == 0 {
		return ""
	}

	result := strings.Join(out, "\n")
	if ended {
		result += "\n"
	}

	return result
}

// shapeLine is one message line with the fields that fields selects. m is
// messageLine's match: the first character, the facility, the severity,
// the identification, and the text. shown is false when nothing of the
// line is left.
func shapeLine(m []string, fields uint32) (line string, shown bool) {
	var parts []string

	if fields&FieldFacility != 0 {
		parts = append(parts, m[2])
	}

	if fields&FieldSeverity != 0 {
		parts = append(parts, m[3])
	}

	if fields&FieldIdent != 0 {
		parts = append(parts, m[4])
	}

	text := m[5]
	if fields&FieldText == 0 {
		text = ""
	}

	if len(parts) == 0 {
		return Capitalize(text), text != ""
	}

	// A later line keeps its "-" only beside its facility's name.
	first := m[1]
	if fields&FieldFacility == 0 {
		first = "%"
	}

	head := first + strings.Join(parts, "-")
	if text == "" {
		return head, true
	}

	return head + ", " + text, true
}

// Capitalize makes the first letter of a message's text a capital, as
// VMS writes the text of a message that is shown with no other field.
func Capitalize(text string) string {
	if text == "" {
		return text
	}

	if c := text[0]; c >= 'a' && c <= 'z' {
		return string(c-'a'+'A') + text[1:]
	}

	return text
}
