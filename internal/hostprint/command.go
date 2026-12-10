package hostprint

import (
	"strings"
)

// fileToken stands for the host file in a printer's command, in any case.
const fileToken = "%FILE%"

// CommandFor is the printer's command for the host file at path, as its
// shell runs it: each %FILE% (in any case) replaced by the path, quoted
// as the shell needs it where the token stands. A command without the
// token gets the quoted path as its last word.
//
// The path is quoted, not just inserted, because the queue directory is
// any host path (one with a space, or a quote) and the shell would split
// it or take its characters as its own. Where %FILE% is bare, the path
// becomes a quoted word; where the command already puts it inside double
// quotes ("%FILE%", as the Windows default does) or single quotes, the
// path's characters that mean something there are escaped, so the
// quotes the command has stay as they are.
func (p Printer) CommandFor(path string) string {
	q := quoterFor(p.GOOS)

	var (
		b     strings.Builder
		found bool
		state = quoteNone
	)

	cmd := p.Command
	for i := 0; i < len(cmd); {
		if len(cmd)-i >= len(fileToken) && strings.EqualFold(cmd[i:i+len(fileToken)], fileToken) {
			b.WriteString(q.inside(state, path))

			i += len(fileToken)
			found = true

			continue
		}

		c := cmd[i]
		b.WriteByte(c)
		i++

		// The shell's escape character takes the next character as it
		// is, outside single quotes: write it too, and skip it.
		if c == q.escape && state != quoteSingle && i < len(cmd) {
			b.WriteByte(cmd[i])
			i++

			continue
		}

		state = q.next(state, c)
	}

	if !found {
		b.WriteString(" " + q.inside(quoteNone, path))
	}

	return b.String()
}

// quoteState is where a scan of a command stands: in no quotes, or inside
// double or single quotes.
type quoteState int

const (
	quoteNone quoteState = iota
	quoteDouble
	quoteSingle
)

// quoter is one shell's quoting rules.
type quoter struct {
	// escape is the character that takes the next one as it is: "\" for
	// a POSIX shell, "`" for PowerShell.
	escape byte

	// doubleSpecial are the characters that mean something inside double
	// quotes, and so are escaped there.
	doubleSpecial string

	// singleQuote is what a "'" in a path becomes inside single quotes:
	// for a POSIX shell, close the quotes, an escaped quote, and open
	// them again; for PowerShell, the quote doubled.
	singleQuote string
}

// quoterFor is the quoting of the shell a command runs in on goos.
func quoterFor(goos string) quoter {
	if goos == "windows" {
		return quoter{escape: '`', doubleSpecial: "`\"$", singleQuote: "''"}
	}

	return quoter{escape: '\\', doubleSpecial: "\\\"$`", singleQuote: `'\''`}
}

// next is the state after character c, in state s.
func (q quoter) next(s quoteState, c byte) quoteState {
	switch {
	case c == '"' && s == quoteNone:
		return quoteDouble
	case c == '"' && s == quoteDouble:
		return quoteNone
	case c == '\'' && s == quoteNone:
		return quoteSingle
	case c == '\'' && s == quoteSingle:
		return quoteNone
	}

	return s
}

// inside is path written where a command stands in state s: a word in
// single quotes where it is bare, its special characters escaped inside
// double quotes, its single quotes made safe inside single quotes.
func (q quoter) inside(s quoteState, path string) string {
	switch s {
	case quoteDouble:
		var b strings.Builder

		for i := range len(path) {
			if strings.IndexByte(q.doubleSpecial, path[i]) >= 0 {
				b.WriteByte(q.escape)
			}

			b.WriteByte(path[i])
		}

		return b.String()
	case quoteSingle:
		return strings.ReplaceAll(path, "'", q.singleQuote)
	}

	return "'" + strings.ReplaceAll(path, "'", q.singleQuote) + "'"
}

// shell is the program and arguments that run command on goos: the POSIX
// shell, or on Windows PowerShell without a profile or prompts.
func shell(goos, command string) []string {
	if goos == "windows" {
		return []string{"powershell", "-NoProfile", "-NonInteractive", "-Command", command}
	}

	return []string{"/bin/sh", "-c", command}
}
