package macgen

import (
	"strconv"
	"strings"
)

// ASCII is a text as .ASCII operands, each short enough for a
// line: runs of printing characters between delimiters (a character the
// run doesn't hold), and any other character as its code in angle
// brackets: /IT'S/<9>/DONE/. An empty text is no pieces: MACRO refuses a
// .ASCII with no operand (DIRSYNX, as VMS 7.1's MACRO showed), so a caller
// writes no .ASCII for it. Both compilers write their character constants
// with it.
func ASCII(text string) []string {
	const perLine = 64

	var (
		pieces []string
		b      strings.Builder
		run    []byte
	)

	flushRun := func() {
		if len(run) == 0 {
			return
		}

		if d := delimiter(string(run)); d != "" {
			b.WriteString(d + string(run) + d)
		} else {
			for _, c := range run {
				b.WriteString("<" + strconv.Itoa(int(c)) + ">")
			}
		}

		run = run[:0]
	}

	for i := 0; i < len(text); i++ {
		c := text[i]

		if c >= ' ' && c <= '~' {
			run = append(run, c)
		} else {
			flushRun()
			b.WriteString("<" + strconv.Itoa(int(c)) + ">")
		}

		if len(run)+b.Len() >= perLine {
			flushRun()
			pieces = append(pieces, b.String())
			b.Reset()
		}
	}

	flushRun()

	if b.Len() > 0 {
		pieces = append(pieces, b.String())
	}

	return pieces
}

// delimiter is a delimiter for a .ASCII string of the text: the first
// of MACRO's usual ones the text doesn't hold, or "" if it holds them
// all.
func delimiter(text string) string {
	for _, d := range []string{"/", "\"", "|", "!", "#", "%", "&", "*", "+", "?", "@", "^", "~", "`", "{", "}"} {
		if !strings.Contains(text, d) {
			return d
		}
	}

	return ""
}
