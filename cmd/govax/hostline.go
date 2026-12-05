package main

import (
	"os"

	"golang.org/x/term"
)

// hostLine is the terminal govax was started at as a corevms.Line
// (docs/planning/PHASE-141 - multiuser.md, subtask 7): its keys are
// attentionStdin's, which handles the control keys on the way, and its
// output promptOutput's, which keeps what's written from garbling a line
// being typed. Its size is the host terminal's window, its type the
// host's TERM, and hanging it up ends its reads.
//
// The console's Terminal reads and writes the console's In and Out, which
// are these same two (main.go), and asks the hostLine only for its size,
// its type, its hang-up, and its wake-up (dclshell's consoleLine).
type hostLine struct {
	in       *attentionStdin
	out      *promptOutput
	termType string
}

// newHostLine returns the host terminal's line, whose keys come from in
// and whose output goes to out.
func newHostLine(in *attentionStdin, out *promptOutput) *hostLine {
	return &hostLine{in: in, out: out, termType: os.Getenv("TERM")}
}

func (l *hostLine) Read(p []byte) (int, error)  { return l.in.Read(p) }
func (l *hostLine) Write(p []byte) (int, error) { return l.out.Write(p) }

// Ready makes hostLine a corevms.TerminalSource: attentionStdin's.
func (l *hostLine) Ready() bool { return l.in.Ready() }

// Size is the host terminal window's width and height, or 0, 0 when the
// output isn't a terminal.
func (l *hostLine) Size() (columns, rows int) {
	fd := l.out.Fd()
	if fd == ^uintptr(0) {
		return 0, 0
	}

	w, h, err := term.GetSize(int(fd))
	if err != nil {
		return 0, 0
	}

	return w, h
}

// Type is the host's TERM, or "".
func (l *hostLine) Type() string { return l.termType }

// HangUp ends the line's reads (attentionStdin.Close).
func (l *hostLine) HangUp() { _ = l.in.Close() }

// SetWakeUp gives the pump the function it calls when a key comes or the
// input ends.
func (l *hostLine) SetWakeUp(wake func()) { l.in.setWakeUp(wake) }
