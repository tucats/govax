package logindialog

// The username's line editing. VMS's terminal driver edits a line for the
// program reading it, and at a login it edited as it does on a hardcopy
// terminal (a printer with a keyboard, where nothing printed can be taken
// back), though the terminal was a VT100 (web180's D02, web180b's B05):
//
//   - DEL can't erase what is printed, so it prints the character it
//     erases, after a backslash that opens the erasure: typing ABC and
//     DEL twice shows "ABC\CB".
//   - The next key that prints anything else closes the erasure with a
//     backslash first: then X shows "ABC\CB\X", and the line is AX.
//   - Ctrl/U starts the line again on a new row, the prompt first;
//     Ctrl/R shows the prompt and the line again on a new row.
//
// govax's terminal driver (internal/ttline) edits only as a video
// terminal does, and the dialog needs only these few keys, so it has
// its own editor (Decision 8).

// Keys the dialog knows by name.
const (
	keyCtrlC = 0x03
	keyCtrlR = 0x12
	keyCtrlU = 0x15
	keyCtrlY = 0x19
	keyCtrlZ = 0x1A
	keyCR    = '\r'
	keyDEL   = 0x7F
)

// maxLine is the most characters the username's line takes; keys past
// it are dropped (Decision 8, unconfirmed: VMS echoed 70 whole).
const maxLine = 255

// hardcopy is a line being typed and edited as on a hardcopy terminal.
type hardcopy struct {
	// prompt is the line's prompt, which Ctrl/U and Ctrl/R write again.
	prompt string

	// line is the text typed so far.
	line []byte

	// erasing says an erasure is open: the last thing echoed was a
	// character DEL erased.
	erasing bool
}

// close is the echo that closes an open erasure, before the next key
// that echoes anything else: a backslash, or nothing.
func (h *hardcopy) close() string {
	if !h.erasing {
		return ""
	}

	h.erasing = false

	return `\`
}

// char takes a printable character, and returns its echo.
func (h *hardcopy) char(c byte) string {
	if len(h.line) >= maxLine {
		return ""
	}

	h.line = append(h.line, c)

	return h.close() + string(c)
}

// erase takes DEL: the last character goes, and is echoed, after a
// backslash if it opens the erasure. At the start of the line it does
// nothing (unconfirmed).
func (h *hardcopy) erase() string {
	if len(h.line) == 0 {
		return ""
	}

	c := h.line[len(h.line)-1]
	h.line = h.line[:len(h.line)-1]

	open := ""
	if !h.erasing {
		open, h.erasing = `\`, true
	}

	return open + string(c)
}

// cancel takes Ctrl/U: the line is dropped, and the prompt written on a
// new row.
func (h *hardcopy) cancel() string {
	out := h.close() + "\r\n" + h.prompt
	h.line = nil

	return out
}

// retype takes Ctrl/R: the prompt and the line on a new row.
func (h *hardcopy) retype() string {
	return h.close() + "\r\n" + h.prompt + string(h.line)
}

// end takes Return: the line is done, and the echo starts a new row.
func (h *hardcopy) end() string {
	return h.close() + "\r\n"
}
