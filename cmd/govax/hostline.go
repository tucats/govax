package main

import (
	"io"
	"os"

	"golang.org/x/term"
)

// hostLine is govax's standard input and output as a corevms.Line
// (docs/planning/PHASE-141 - multiuser.md, subtask 7) when the console
// isn't a driven terminal: input from a pipe or a file, or a one-shot
// command whose output isn't the terminal (main.go). Its keys are
// attentionStdin's, which handles the control keys on the way; its size
// is the output's window, if the output is a terminal; its type the
// host's TERM; and hanging it up ends its reads.
//
// The console's Terminal reads and writes the console's In and Out, which
// are these same two (main.go), and asks the hostLine only for its size,
// its type, its hang-up, and its wake-up (dclshell's consoleLine).
type hostLine struct {
	in       *attentionStdin
	out      io.Writer
	outFd    int
	termType string
}

// newHostLine returns the host's line, whose keys come from in and whose
// output goes to out; outFd is out's file descriptor, for the window's
// size.
func newHostLine(in *attentionStdin, out io.Writer, outFd int) *hostLine {
	return &hostLine{in: in, out: out, outFd: outFd, termType: os.Getenv("TERM")}
}

func (l *hostLine) Read(p []byte) (int, error)  { return l.in.Read(p) }
func (l *hostLine) Write(p []byte) (int, error) { return l.out.Write(p) }

// Ready makes hostLine a corevms.TerminalSource: attentionStdin's.
func (l *hostLine) Ready() bool { return l.in.Ready() }

// Size is the window's width and height, or 0, 0 when the output isn't a
// terminal.
func (l *hostLine) Size() (columns, rows int) {
	w, h, err := term.GetSize(l.outFd)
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
