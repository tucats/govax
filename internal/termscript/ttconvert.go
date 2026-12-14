package termscript

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Converting a ttprobe script (docs/planning/PHASE-178 - running
// probes.md, Decision 6). Before Phase 178 a probe was typed at VMS by
// testdata/tt143/ttprobe.py, from a script of its own:
//
//	CASE id title        a case begins
//	NEEDS ctrl-e         the case needs a key the driver won't type
//	SEND "keys"          type keys (Python's string escapes: \r, \x1b, ...)
//	WAIT "text" [secs]   wait for text (20 seconds unless given)
//	WAITOR "text" secs "keys"
//	                     wait for text; if it hasn't come in secs, type
//	                     keys and wait for it again
//	WAITRE "regex" [secs]
//	                     wait for a match, keeping its groups
//	SENDF "keys"         SEND, {1} to {9} the last WAITRE's groups
//	SLEEP secs           wait
//
// ConvertTTProbe writes the same script in this package's language, each
// ttprobe case a CASE block:
//
//	SEND "MK\r"              TYPE "MK"                 (text and a Return)
//	SEND "\x1a"              KEY CTRL/Z                (one key)
//	SEND "\x1b[A"            SEND "<ESC>[A"            (anything else)
//	WAIT "$ "                WAIT "$ "                 (SET TIMEOUT 20 at the top)
//	WAIT "ENDMARK" 60        WAIT "ENDMARK" TIMEOUT 60
//	WAITRE "No\. (\d+)" 30   WAIT MATCH "No\. (\d+)" TIMEOUT 30
//	SENDF "REPLY/TO={1}\r"   TYPE "REPLY/TO=<$1>"
//	WAITOR "$ " 5 "\r"       WAIT FIRST TIMEOUT 5 ... WHEN TIMEOUT, the keys,
//	                         and the WAIT again (WAIT ... ELSE runs only one
//	                         statement, and WAITOR is two)
//	SLEEP 2                  SLEEP 2
//
// ttprobe typed keys --gap seconds apart (0.05 by default) and waited as
// long after a SEND's last key: the script sets SET KEYDELAY 50, and each
// send is followed by a SLEEP of the gap, so a WAIT after it sees what
// ttprobe's saw. A case that NEEDS something is left out, with a comment
// saying why; the script's comments are kept, as "!" comments.

// ConvertOptions shape ConvertTTProbe's script.
type ConvertOptions struct {
	// Header is the script's opening: its comments and settings. "" is
	// a comment naming the source and the settings ttprobe's pacing
	// needs (KEYDELAY 50, TIMEOUT 20).
	Header string

	// Source names the ttprobe script, for the default Header.
	Source string

	// Gap is the SLEEP after each send, in seconds: ttprobe's --gap. 0
	// means ttprobe's default, 0.05; less than 0 means none.
	Gap float64

	// Quiet are the cases whose WAIT with a TIMEOUT of its own becomes
	// WAIT QUIET 2 with that TIMEOUT: a wait for output that may come
	// before the keys it follows (ttprobe's wait looked at all the
	// case's output; this package's looks past the last keys).
	Quiet map[string]bool

	// Until is a case to stop before, its id; "" converts every case.
	Until string
}

// ttStatement matches a ttprobe statement: its word and the rest.
var ttStatement = regexp.MustCompile(`^(CASE|NEEDS|SEND|WAIT|SLEEP|SENDF|WAITRE|WAITOR)(?:\s+(.*))?$`)

// ttToken is one of a statement's arguments: a string in double quotes,
// or a word.
var ttToken = regexp.MustCompile(`"(?:\\.|[^"\\])*"|\S+`)

// ConvertTTProbe converts a ttprobe script, src, into this package's
// language.
func ConvertTTProbe(src string, opts ConvertOptions) (string, error) {
	gap := opts.Gap
	if gap == 0 {
		gap = 0.05
	}

	var out strings.Builder

	header := opts.Header
	if header == "" {
		name := opts.Source
		if name == "" {
			name = "a ttprobe script"
		}

		header = "! Converted from " + name + " by tools/ttconvert.\n" +
			"SET KEYDELAY 50\nSET TIMEOUT 20\n"
	}

	out.WriteString(header)

	var (
		cur      strings.Builder // the case being converted
		id       string
		needs    []string // what the case needs, which leaves it out
		comments []string // comments before the next statement
	)

	end := func() {
		if id == "" {
			return
		}

		if len(needs) > 0 {
			what := make([]string, len(needs))
			for i, n := range needs {
				what[i] = n
				if strings.EqualFold(n, "ctrl-e") {
					what[i] = "Ctrl/E, simh's stop key"
				}
			}

			fmt.Fprintf(&out, "! %s is left out: it needs %s.\n", id, strings.Join(what, " and "))
		} else {
			out.WriteString(cur.String())
			out.WriteString("END CASE\n")
		}

		cur.Reset()
	}

	// send writes a statement that types keys, then ttprobe's gap.
	send := func(statement string) {
		cur.WriteString("    " + statement + "\n")

		if gap > 0 {
			cur.WriteString("    SLEEP " + strconv.FormatFloat(gap, 'f', -1, 64) + "\n")
		}
	}

	for n, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(raw)

		switch {
		case line == "" && id == "" && len(comments) > 0:
			// A block of comments before the first case, a blank line
			// after it: the script's own opening, kept apart.
			out.WriteString("\n" + strings.Join(comments, "\n") + "\n")

			comments = nil

			continue
		case line == "":
			continue
		case strings.HasPrefix(line, "#"):
			comments = append(comments, "!"+strings.TrimPrefix(line, "#"))

			continue
		}

		m := ttStatement.FindStringSubmatch(line)
		if m == nil {
			return "", fmt.Errorf("line %d: not a statement: %s", n+1, line)
		}

		word, rest := m[1], strings.TrimSpace(m[2])

		if word == "CASE" {
			end()

			caseID, title, _ := strings.Cut(rest, " ")
			if caseID == "" {
				return "", fmt.Errorf("line %d: CASE has no id", n+1)
			}

			if opts.Until != "" && strings.EqualFold(caseID, opts.Until) {
				id = ""

				return out.String(), nil
			}

			id, needs = caseID, nil

			out.WriteString("\n")

			for _, c := range comments {
				out.WriteString(c + "\n")
			}

			comments = nil

			fmt.Fprintf(&cur, "CASE %s", id)

			if title = strings.TrimSpace(title); title != "" {
				cur.WriteString(" " + quote(title))
			}

			cur.WriteString("\n")

			continue
		}

		if id == "" {
			return "", fmt.Errorf("line %d: %s before the first CASE", n+1, word)
		}

		for _, c := range comments {
			cur.WriteString("    " + c + "\n")
		}

		comments = nil

		args := ttToken.FindAllString(rest, -1)

		str := func(i int) ([]byte, error) {
			if i >= len(args) || len(args[i]) < 2 || args[i][0] != '"' {
				return nil, fmt.Errorf("line %d: %s: a string expected", n+1, word)
			}

			b, err := pythonEscapes(args[i][1 : len(args[i])-1])
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", n+1, err)
			}

			return b, nil
		}

		num := func(i int) (string, error) {
			if i >= len(args) {
				return "", nil
			}

			if _, err := strconv.ParseFloat(args[i], 64); err != nil {
				return "", fmt.Errorf("line %d: %s: a number expected, not %s", n+1, word, args[i])
			}

			return args[i], nil
		}

		switch word {
		case "NEEDS":
			needs = append(needs, rest)

		case "SLEEP":
			secs, err := num(0)
			if err != nil || secs == "" {
				return "", fmt.Errorf("line %d: SLEEP needs a number of seconds", n+1)
			}

			cur.WriteString("    SLEEP " + secs + "\n")

		case "SEND", "SENDF":
			b, err := str(0)
			if err != nil {
				return "", err
			}

			if word == "SENDF" {
				send(groupsFilled(sendStatement(b)))
			} else {
				send(sendStatement(b))
			}

		case "WAIT", "WAITRE":
			b, err := str(0)
			if err != nil {
				return "", err
			}

			secs, err := num(1)
			if err != nil {
				return "", err
			}

			timeout := ""
			if secs != "" && secs != "20" {
				timeout = " TIMEOUT " + secs
			}

			switch {
			case word == "WAITRE":
				cur.WriteString("    WAIT MATCH " + notationString(b) + timeout + "\n")
			case secs != "" && opts.Quiet[strings.ToUpper(id)]:
				cur.WriteString("    WAIT QUIET 2 TIMEOUT " + secs + "\n")
			default:
				cur.WriteString("    WAIT " + notationString(b) + timeout + "\n")
			}

		case "WAITOR":
			text, err := str(0)
			if err != nil {
				return "", err
			}

			secs, err := num(1)
			if err != nil || secs == "" {
				return "", fmt.Errorf("line %d: WAITOR needs its seconds", n+1)
			}

			keys, err := str(2)
			if err != nil {
				return "", err
			}

			fmt.Fprintf(&cur, "    WAIT FIRST TIMEOUT %s\n        WHEN %s\n        WHEN TIMEOUT\n", secs, notationString(text))
			fmt.Fprintf(&cur, "            %s\n", sendStatement(keys))
			fmt.Fprintf(&cur, "            WAIT %s\n    END WAIT\n", notationString(text))
		}
	}

	end()

	return out.String(), nil
}

// sendStatement is the statement that types keys b: TYPE for text and a
// Return, KEY for one key with a name, and SEND otherwise.
func sendStatement(b []byte) string {
	if len(b) == 1 {
		if name := keyName(b[0]); name != "" {
			return "KEY " + name
		}
	}

	if n := len(b); n > 1 && b[n-1] == '\r' && printable(b[:n-1]) {
		return "TYPE " + notationString(b[:n-1])
	}

	return "SEND " + notationString(b)
}

// keyName is the KEY name of a key that sends one byte, "" for one with
// none (a printable character, a byte from 0x80 up).
func keyName(c byte) string {
	switch {
	case c == '\r':
		return "RETURN"
	case c == '\t':
		return "TAB"
	case c == 0x1b:
		return "ESCAPE"
	case c == 0x7f:
		return "DELETE"
	case c >= 1 && c <= 26:
		return "CTRL/" + string(rune('A'+c-1))
	}

	return ""
}

// printable says whether b is text with no control characters.
func printable(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c >= 0x7f {
			return false
		}
	}

	return true
}

// notationString is b as a script's string: in the notation, in quotes,
// its quotes doubled.
func notationString(b []byte) string { return quote(EncodeString(b)) }

// ttGroup matches SENDF's {1} to {9}.
var ttGroup = regexp.MustCompile(`\{([1-9])\}`)

// groupsFilled is a statement with SENDF's {n} made <$n>, WAIT MATCH's
// groups.
func groupsFilled(statement string) string { return ttGroup.ReplaceAllString(statement, "<$$$1>") }
