package corevms

import (
	"bytes"
	"fmt"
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
//
// With several users logged in, every process's trace comes to the one
// console, so each line starts with the PID of the process that was
// current when the line was begun, 00000000 when none was:
//
//	00000204 DEBUG(DCL): parsing "DIRECTORY"

// ConsoleMessages returns a writer of messages to sys's console terminal
// (ConsoleTerminal): each complete line written to it is shown on a row
// of its own, through the terminal's driver (drivenState.message), when
// the console is a driven terminal; otherwise it goes to fallback as it
// is. Each line starts with the current process's PID (see above). A
// line is held until its newline is written. The machine's, as the CPU's
// debug writer.
func (sys *System) ConsoleMessages(fallback io.Writer) io.Writer {
	return &consoleMessages{sys: sys, fallback: fallback}
}

// consoleMessages is ConsoleMessages' writer: partial is a line not yet
// ended by its newline, already starting with its PID; empty when no
// line has been begun.
type consoleMessages struct {
	sys      *System
	fallback io.Writer

	mu      sync.Mutex
	partial []byte
}

// currentPID is the PID of sys's current process, or 0 when there is
// none (before the first process starts, or after the current one is
// deleted).
func (w *consoleMessages) currentPID() uint32 {
	if env := w.sys.Current(); env != nil {
		return env.Process.PID
	}

	return 0
}

// appendLines adds p to the partial line, starting each new line with
// the current process's PID. A line begun in an earlier Write keeps the
// PID it was begun with.
func (w *consoleMessages) appendLines(p []byte) {
	for len(p) > 0 {
		if len(w.partial) == 0 || w.partial[len(w.partial)-1] == '\n' {
			w.partial = fmt.Appendf(w.partial, "%08X ", w.currentPID())
		}

		n := bytes.IndexByte(p, '\n') + 1
		if n == 0 {
			n = len(p)
		}

		w.partial = append(w.partial, p[:n]...)
		p = p[n:]
	}
}

// Write sends the complete lines p ends, with any part of a line written
// before them, to the console, and keeps what follows the last newline.
// It never fails: a message the console can't show is lost, as a
// broadcast is.
func (w *consoleMessages) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.appendLines(p)

	end := bytes.LastIndexByte(w.partial, '\n')
	if end < 0 {
		return len(p), nil
	}

	lines := w.partial[:end+1]

	if t := w.sys.ConsoleTerminal(); t != nil && t.drv != nil {
		t.refreshChars()
		t.drv.message(lines[:end])
	} else if t := w.sys.idleConsoleTerminal(); t != nil {
		t.write(string(lines))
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

	// A message ends a read-verify read, as a write does (emit).
	if d.editor != nil && d.editor.Verifying() {
		d.abortVerify()
	}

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
