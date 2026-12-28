package termscript

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Records as cases (docs/planning/PHASE-178 - running probes.md,
// Decision 6). A probe's record is what VMS sent while a script typed at
// it, in one of two forms:
//
//   - a ttprobe log (vax/NAME.raw), the form testdata/tt143/ttprobe.py
//     wrote before Phase 178: VMS's bytes between marker lines,
//
//     \n#### CASE id title\n
//     \n#### SEND 'repr of the keys'\n   (Python's repr of the keys typed)
//     \n#### TIMEOUT 'what it waited for'\n
//     \n#### END\n                        (also STOPPED ... and SKIP ...)
//
//   - a capture (vax/NAME.capture), this package's: each statement noted
//     on a "#" line before the output after it (capture.go), a case's
//     start and end among them ("# 12 CASE X01 "title"", "# 20 END CASE
//     X01 passed").
//
// ReadRecord gives either as a Record: its cases in order, each with its
// id, its title, and its pieces, a piece being the keys sent and the
// bytes VMS sent after them, up to the next keys (a log's next marker; a
// capture's next statement that types keys, or the case's end). What a
// case received before its first keys is its Lead. A case run more than
// once (a log keeps every run) is its last run, in the place of its
// first. An oracle reads a case's pieces and holds govax's output to
// them, each in its own way.

// A Record is a probe's record as cases.
type Record struct {
	Name  string // the file it was read from
	Cases []*RecordCase

	byID map[string]*RecordCase
}

// A RecordCase is one case of a record.
type RecordCase struct {
	ID     string // as the record writes it
	Title  string // "" when it has none
	Lead   []byte // what came before the case's first keys
	Pieces []RecordPiece

	// After and Early are a capture's output at the two places where no
	// statement of the script stands between it and the case's edge:
	// After, what came straight after the case's END CASE, before the
	// capture's next note of anything; Early, what came straight after
	// its CASE statement (it is the start of Lead too). They are almost
	// always empty. A case that ends with keys still typed ahead has
	// their echo come when the system gets to them, which may be then:
	// see Settled. A ttprobe log's are always empty.
	After, Early []byte

	// follows is the case whose END CASE is the capture's line just
	// before this case's CASE statement, output aside: nil when anything
	// else is noted between the two, or for the first case. keysFirst
	// says the case's first keys are the capture's next line after its
	// CASE statement, output aside.
	follows   *RecordCase
	keysFirst bool
}

// A RecordPiece is keys sent in a case and what came after them.
type RecordPiece struct {
	// Keys are the keys typed: a log's SEND's, or, in a capture, a TYPE
	// statement's text and its Return; "" for keys a capture doesn't
	// spell out (KEY, TYPE FILE, TYPE PASSWORD).
	Keys string

	// Sent is what the record says sent them: a log's marker ("SEND
	// 'SHOW TIME\r'"), or a capture's statement ("TYPE "SHOW TIME"").
	Sent string

	// Output is the bytes VMS sent after the keys, up to the next keys,
	// marker, or the case's end.
	Output []byte

	// TimedOut says a log's wait after these keys timed out (its TIMEOUT
	// marker); Late is what came after that marker, up to the next.
	TimedOut bool
	Late     []byte
}

// Case is the case of the id given (in any case), or nil.
func (r *Record) Case(id string) *RecordCase { return r.byID[strings.ToUpper(id)] }

// Bytes is everything the case received: its Lead, then each piece's
// Output and Late, in order.
func (c *RecordCase) Bytes() []byte {
	out := append([]byte(nil), c.Lead...)

	for _, p := range c.Pieces {
		out = append(out, p.Output...)
		out = append(out, p.Late...)
	}

	return out
}

// Outputs are each piece's Output, in order, as strings.
func (c *RecordCase) Outputs() []string {
	out := make([]string, len(c.Pieces))
	for i, p := range c.Pieces {
		out[i] = string(p.Output)
	}

	return out
}

// Settled is each case's output, by its id as the record writes it, with
// the output a case left owing counted with that case wherever it fell.
//
// A case's output is its pieces' (what came after its keys). Most cases
// end by waiting for the last thing the system will write, and for them
// that is all there is to say. But a case that leaves keys typed ahead
// (a Return after the key that ended a read, say) ends with output still
// to come: the keys' echo, what the system does with them, another
// prompt. Where that output falls in the record is a matter of timing,
// not of what the system wrote. A slow line or a busy system puts it
// after the next case's first keys; a fast one puts it in the case that
// owes it, or in the moment after its END CASE (After), or in the moment
// before the next case's first keys (Early). Two records of the same
// bytes, VMS's and govax's or two runs of govax, then differ case by
// case though nothing differs.
//
// Settled puts it in one place: with the case that owes it. A case has
// its After added. And where the next case's CASE statement is the
// capture's very next line, what that case has before the echo of its
// first keys is moved back too: its Early, and, if its first keys are
// the next line after its CASE statement, what its first piece's output
// has before the line the keys typed (when they typed a line of two
// characters or more, and it is echoed).
//
// Only output with no statement between it and the case's edge is moved.
// What follows a statement outside any case, or one a case makes before
// its first keys (a reel loaded at a simulator's console, say), is that
// statement's doing, not owed by the case before, and stays where it is:
// outside any case it is in no case's output.
func (r *Record) Settled() map[string][]byte {
	out := make(map[string][]byte, len(r.Cases))

	for _, c := range r.Cases {
		var own []byte
		for _, p := range c.Pieces {
			own = append(own, p.Output...)
		}

		if prev := c.follows; prev != nil {
			owed := bytes.Clone(c.Early)

			if line := c.firstLine(); line != "" && c.keysFirst {
				if i := bytes.Index(c.Pieces[0].Output, []byte(line)); i > 0 {
					owed = append(owed, own[:i]...)
					own = own[i:]
				}
			}

			out[prev.ID] = append(out[prev.ID], owed...)
		}

		out[c.ID] = append(own, c.After...)
	}

	return out
}

// firstLine is the line the case's first piece typed, without its
// Return, when it is one a terminal echoes as typed: two characters or
// more, none a control character; "" otherwise.
func (c *RecordCase) firstLine() string {
	if len(c.Pieces) == 0 {
		return ""
	}

	line, ok := strings.CutSuffix(c.Pieces[0].Keys, "\r")
	if !ok || len(line) < 2 {
		return ""
	}

	for _, b := range []byte(line) {
		if b < 0x20 || b == 0x7F {
			return ""
		}
	}

	return line
}

// ReadRecord reads the record at path, a ttprobe log or a capture.
func ReadRecord(path string) (*Record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return ParseRecord(path, data)
}

// logMarker begins a ttprobe log's marker line.
const logMarker = "\n#### "

// ParseRecord reads a record's text, name being where it came from: a
// ttprobe log when it holds a marker line, and otherwise a capture.
func ParseRecord(name string, data []byte) (*Record, error) {
	r := &Record{Name: name, byID: map[string]*RecordCase{}}

	if bytes.Contains(data, []byte(logMarker)) || bytes.HasPrefix(data, []byte(logMarker[1:])) {
		return r, r.readLog(data)
	}

	return r, r.readCapture(string(data))
}

// start begins a case's run: a new case, or a later run of one already
// read, which takes its place.
func (r *Record) start(id, title string) *RecordCase {
	c := &RecordCase{ID: id, Title: title}
	key := strings.ToUpper(id)

	if old, ok := r.byID[key]; ok {
		*old = *c

		return old
	}

	r.byID[key] = c
	r.Cases = append(r.Cases, c)

	return c
}

// readLog reads a ttprobe log: the bytes after each marker line, up to
// the next, belong to what the marker began. What comes before the first
// case, and after an END, a STOPPED, or a SKIP, is no case's.
func (r *Record) readLog(data []byte) error {
	if bytes.HasPrefix(data, []byte(logMarker[1:])) {
		data = append([]byte{'\n'}, data...)
	}

	var cur *RecordCase

	for _, part := range bytes.Split(data, []byte(logMarker))[1:] {
		marker, body, _ := bytes.Cut(part, []byte("\n"))
		text := string(marker)
		word, rest, _ := strings.Cut(text, " ")

		switch word {
		case "CASE":
			id, title, _ := strings.Cut(rest, " ")
			cur = r.start(id, strings.TrimSpace(title))
			cur.Lead = bytes.Clone(body)

		case "SEND":
			if cur == nil {
				continue
			}

			keys, err := pythonString(rest)
			if err != nil {
				return fmt.Errorf("%s: SEND in case %s: %w", r.Name, cur.ID, err)
			}

			cur.Pieces = append(cur.Pieces, RecordPiece{Keys: keys, Sent: text, Output: bytes.Clone(body)})

		case "TIMEOUT":
			switch {
			case cur == nil:
			case len(cur.Pieces) == 0:
				cur.Lead = append(cur.Lead, body...)
			default:
				p := &cur.Pieces[len(cur.Pieces)-1]
				p.TimedOut = true
				p.Late = append(p.Late, body...)
			}

		default: // END, STOPPED, SKIP
			cur = nil
		}
	}

	return nil
}

// captureEvent matches a capture's note of a statement: its label (a
// line, "12.3" in a procedure, or "file:12" in a connection's or a
// probe's lists) and the statement.
var captureEvent = regexp.MustCompile(`^# ((?:[^\s:]+:)?[0-9]+(?:\.[0-9]+)*) (.*)$`)

// captureCase matches a CASE statement: its id and its title, if any.
var captureCase = regexp.MustCompile(`^CASE (\S+)(?: "((?:[^"]|"")*)")?$`)

// readCapture reads a capture: a case from its CASE statement to its END
// CASE, a piece at each statement that types keys.
func (r *Record) readCapture(text string) error {
	var (
		cur  *RecordCase
		part strings.Builder // the output since the last piece began

		// The output since the capture's last line that isn't output
		// (window), and what that line was: a case's END CASE (ended is
		// the case), a CASE statement (cur is the case), or anything
		// else. For After, Early, follows, and keysFirst.
		window strings.Builder
		ended  *RecordCase
		begun  bool
	)

	// flush puts the output gathered into the case's last piece, or its
	// Lead before its first.
	flush := func() error {
		defer part.Reset()

		if cur == nil {
			return nil
		}

		b, err := DecodeCapture(part.String())
		if err != nil {
			return fmt.Errorf("%s: case %s: %w", r.Name, cur.ID, err)
		}

		if n := len(cur.Pieces); n > 0 {
			cur.Pieces[n-1].Output = append(cur.Pieces[n-1].Output, b...)
		} else {
			cur.Lead = append(cur.Lead, b...)
		}

		return nil
	}

	// note is called at each line that isn't output, before the line is
	// read: the output since the last such line is the After of the case
	// that line ended, or the Early of the case it began. It returns the
	// case the last line ended and whether it began one, and forgets
	// both.
	note := func() (after *RecordCase, early bool) {
		b, err := DecodeCapture(window.String())
		window.Reset()

		after, early = ended, begun
		ended, begun = nil, false

		if err != nil {
			return after, early
		}

		switch {
		case after != nil:
			after.After = b
		case early && cur != nil:
			cur.Early = b
		}

		return after, early
	}

	for _, line := range strings.SplitAfter(text, "\n") {
		if !strings.HasPrefix(line, "#") {
			part.WriteString(line)
			window.WriteString(line)

			continue
		}

		after, early := note()

		m := captureEvent.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
		if m == nil {
			continue
		}

		statement := m[2]

		switch word, _, _ := strings.Cut(statement, " "); {
		case captureCase.MatchString(statement):
			if err := flush(); err != nil {
				return err
			}

			c := captureCase.FindStringSubmatch(statement)
			cur = r.start(c[1], strings.ReplaceAll(c[2], `""`, `"`))
			cur.follows, begun = after, true

		case strings.HasPrefix(statement, "END CASE "):
			if err := flush(); err != nil {
				return err
			}

			ended, cur = cur, nil

		case word == "TYPE" || word == "KEY" || word == "SEND":
			if err := flush(); err != nil {
				return err
			}

			if cur != nil {
				cur.keysFirst = cur.keysFirst || early && len(cur.Pieces) == 0
				cur.Pieces = append(cur.Pieces, RecordPiece{Keys: statementKeys(statement), Sent: statement})
			}
		}
	}

	note()

	return flush()
}

// statementKeys are the keys a capture's statement typed, when it spells
// them out: TYPE "text" (and a Return), SEND "keys"; "" otherwise.
func statementKeys(statement string) string {
	word, rest, _ := strings.Cut(statement, " ")

	s, ok := unquote(rest)
	if !ok || (word != "TYPE" && word != "SEND") {
		return ""
	}

	b, err := DecodeString(s, nil)
	if err != nil {
		return ""
	}

	if word == "TYPE" {
		b = append(b, '\r')
	}

	return string(b)
}

// pythonString is the string Python's repr() of a str writes: in single
// or double quotes, with \\, \', \", \n, \r, \t, and \xHH escapes.
func pythonString(s string) (string, error) {
	if len(s) < 2 || s[0] != s[len(s)-1] || (s[0] != '\'' && s[0] != '"') {
		return "", fmt.Errorf("not a quoted string: %s", s)
	}

	b, err := pythonEscapes(s[1 : len(s)-1])

	return string(b), err
}

// pythonEscapes is the bytes of a Python string literal's body, with the
// escapes ttprobe's scripts and logs use: \r, \n, \t, \\, \", \', and
// \xHH; any other escaped character is itself.
func pythonEscapes(s string) ([]byte, error) {
	var b []byte

	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b = append(b, s[i])

			continue
		}

		i++
		if i == len(s) {
			return nil, fmt.Errorf("a string ends with \\")
		}

		switch s[i] {
		case 'r':
			b = append(b, '\r')
		case 'n':
			b = append(b, '\n')
		case 't':
			b = append(b, '\t')
		case 'x':
			if i+3 > len(s) {
				return nil, fmt.Errorf("a short \\x escape")
			}

			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return nil, err
			}

			b = append(b, byte(v))
			i += 2
		default:
			b = append(b, s[i])
		}
	}

	return b, nil
}
