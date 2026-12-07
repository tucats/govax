package corevms

import (
	"bytes"
	"io"
	"slices"
	"sync"
)

// Messages to the console (govax's own, not a process's): SET DEBUG's
// trace lines in a multiuser system. There, the console is OPA0:, a
// driven terminal (driven.go) whose host terminal is raw with no output
// processing, so a bare line feed written straight to it moves the cursor
// down without returning it. And a program's terminal output follows
// VMS's carriage control, "line feed, text, carriage return", which
// leaves the cursor at the start of the row the text is on: a message
// written there would overwrite it. So each message goes through the
// console's driver, which knows where its cursor is.

// ConsoleMessages returns a writer of messages to sys's console terminal
// (ConsoleTerminal): each complete line written to it is shown on a row
// of its own, through the terminal's driver (drivenState.message), when
// the console is a driven terminal; otherwise it goes to fallback as it
// is. A line is held until its newline is written. The machine's, as
// the CPU's debug writer.
func (sys *System) ConsoleMessages(fallback io.Writer) io.Writer {
	return &consoleMessages{sys: sys, fallback: fallback}
}

// consoleMessages is ConsoleMessages' writer: partial is a line not yet
// ended by its newline.
type consoleMessages struct {
	sys      *System
	fallback io.Writer

	mu      sync.Mutex
	partial []byte
}

// Write sends the complete lines p ends, with any part of a line written
// before them, to the console, and keeps what follows the last newline.
// It never fails: a message the console can't show is lost, as a
// broadcast is.
func (w *consoleMessages) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.partial = append(w.partial, p...)

	end := bytes.LastIndexByte(w.partial, '\n')
	if end < 0 {
		return len(p), nil
	}

	lines := w.partial[:end+1]

	if t := w.sys.ConsoleTerminal(); t != nil && t.drv != nil {
		t.refreshChars()
		t.drv.message(lines[:end])
	} else if w.fallback != nil {
		_, _ = w.fallback.Write(lines)
	}

	w.partial = slices.Clone(w.partial[end+1:])

	return len(p), nil
}

// message shows text, lines separated by newlines, on rows of their own,
// whatever holds the terminal's output (a started read, the water mark,
// Ctrl/O), as a breakthrough write is shown. It starts on a new row
// unless the cursor is at the start of an empty one (a carriage return
// alone leaves it on a row that may hold text).
//
// What comes after it may follow either of two conventions: a program's
// write, "line feed, text, carriage return", or DCL's, "text, carriage
// return, line feed". So the message leaves the cursor at the start of
// its last row, as a program's write does, and onMessage set: the next
// output, if it doesn't start with a line feed of its own, is given one
// (queue), so neither leaves a blank row nor writes over the message. A
// line being edited is shown again below it.
func (d *drivenState) message(text []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.hung {
		return
	}

	d.onMessage = false

	out := make([]byte, 0, len(text)+3)

	if d.cursor.col != 0 || d.cursor.afterCR {
		out = append(out, '\n')
	}

	out = append(out, text...)
	out = append(out, '\r')

	editing := d.editor != nil && !d.spec.noEcho
	if editing {
		out = append(out, '\n')
	}

	formatted, cursor := format(out, d.cursor, d.outFormat(false))
	d.cursor = cursor
	d.queue(formatted, false)

	// Not in PASTHRU (the I/O User's Reference Manual, 5.3.1).
	if editing && !d.chars.passThru {
		d.echoEditor(d.editor.Redisplay())
	}

	d.onMessage = !editing
}
