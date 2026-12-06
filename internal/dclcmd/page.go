package dclcmd

import (
	"io"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"golang.org/x/term"
)

// This file shows long text a screenful at a time, as VMS's TYPE/PAGE
// does: after each screen it prompts "Press RETURN to continue" and waits.
// RETURN alone shows the next screen; anything typed before RETURN ends
// the display there (successfully: it's how the user says "enough").
//
// The screen's size is the real terminal's, when the console's output is
// one; otherwise (output redirected to a file or pipe, or a host where the
// size can't be read) the vax.console.lines setting gives the number of
// lines, and with that unset, a VT100's 24.

// ConsoleLinesSetting is the configuration key giving the screen's height
// when the terminal can't be asked.
const ConsoleLinesSetting = "vax.console.lines"

// DefaultScreenLines is a VT100's height, the last resort.
const DefaultScreenLines = 24

// PagePrompt is what VMS shows at the foot of each screen.
const PagePrompt = "Press RETURN to continue"

// TerminalSize returns the screen's height in lines and its width in
// columns. width is 0 when it isn't known, in which case long lines
// aren't counted as wrapping.
//
// ScreenSize, when set, overrides the terminal (tests use it).
func (c *Context) TerminalSize() (height, width int) {
	if c.ScreenSize != nil {
		return c.ScreenSize()
	}

	// c.Out has a file descriptor only when it's the process's real
	// standard output (or another real file, or cmd/govax's writer in
	// front of one); term.IsTerminal then says whether it's a terminal
	// whose size can be read.
	if fd, ok := outputTerminal(c.Out); ok {
		if w, h, err := term.GetSize(fd); err == nil && h > 1 {
			return h, w
		}
	}

	if n := settings.GetInt(ConsoleLinesSetting); n > 1 {
		return n, 0
	}

	return DefaultScreenLines, 0
}

// Page writes text to the console's output a screenful at a time. Each
// screen leaves its last line for the prompt. Reaching the end of the
// input while waiting at the prompt ends the display too.
func (c *Context) Page(text string) {
	height, width := c.TerminalSize()
	perPage := height - 1

	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	used := 0

	for i, line := range lines {
		rows := screenRows(line, width)

		// A screen is full: wait before showing this line. (A line too
		// long for even a whole screen is shown anyway, on a screen of
		// its own.)
		if used > 0 && used+rows > perPage {
			if !c.continuePaging() {
				return
			}

			used = 0
		}

		c.Printf("%s", line)

		used += rows

		// The text's last line may lack its newline; the prompt still
		// belongs on a line of its own.
		if i == len(lines)-1 && !strings.HasSuffix(line, "\n") {
			c.Printf("\n")
		}
	}
}

// screenRows is how many screen rows line takes on a screen width columns
// wide (1 if width is unknown).
func screenRows(line string, width int) int {
	n := len(strings.TrimRight(line, "\r\n"))
	if width <= 0 || n <= width {
		return 1
	}

	return (n + width - 1) / width
}

// continuePaging shows the prompt and reads the user's reply: true to show
// another screen (RETURN alone), false to stop (any text, or no more
// input).
func (c *Context) continuePaging() bool {
	// A session's terminal writes the prompt and echoes the reply's end.
	if c.AskReply != nil {
		reply, ok := c.AskReply(PagePrompt)

		return ok && strings.TrimSpace(reply) == ""
	}

	c.Printf("%s", PagePrompt)

	reply, ok := c.ReadReply()

	// The terminal echoed the RETURN; with no terminal (input from a
	// script or test) nothing did, so end the prompt's line here.
	if _, ok := outputTerminal(c.Out); !ok {
		c.Printf("\n")
	}

	return ok && strings.TrimSpace(reply) == ""
}

// outputTerminal returns the file descriptor of the terminal w writes to,
// and false if w isn't a terminal: w is one if it has a file descriptor
// (an *os.File has) that is a terminal's.
func outputTerminal(w io.Writer) (int, bool) {
	f, ok := w.(interface{ Fd() uintptr })
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return 0, false
	}

	return int(f.Fd()), true
}
