package main

import (
	"io"
	"os"
	"os/exec"
	"sync/atomic"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/cpu"
	"golang.org/x/term"
)

// The single-user console on a driven line (docs/planning/PHASE-152 - one
// footing.md, D.1). Someone at a terminal gets the console as a multiuser
// system's operator does: the host
// terminal is raw for the whole session and is OPA0:'s line
// (hostKeyLine), so every read of it goes through govax's own terminal
// driver (internal/ttline's editing and echo). Process 1 stays the
// console's DCL (D.2): its reading loop is console.RunDriven, and its
// output goes through the driver (console.TerminalOutput), so that what
// other processes write while a line is typed is the driver's to fit
// around the line.
//
// Input that isn't a terminal, and a one-shot command whose output isn't
// the terminal, are read a line at a time as they stand
// (console.RunLines, attention.go).

// drivenConsole is the host terminal set up as the console's driven line.
type drivenConsole struct {
	// line is the host terminal as a driven line; out the console's
	// output, through the driver once process 1 has its terminal.
	line *hostKeyLine
	out  *console.TerminalOutput

	// lend is Console.LendTerminal's (hostKeyTerminal); restore puts the
	// terminal back as govax found it.
	lend    func(*exec.Cmd) error
	restore func()

	// c is the console bind gave the terminal to, nil before then.
	c *console.Console

	// terminating says a signal has asked govax to end (terminate): it
	// ends without asking about batch jobs.
	terminating atomic.Bool
}

// drivenTerminal reports whether govax's console is a driven line on the
// terminal at inFd: nothing given in place of the terminal (in), not
// --multiuser (whose console is a session's, multiuser.go), and inFd a
// terminal. A one-shot command (args) is driven only when its output,
// outFd, is the terminal too: output sent to a file or a pipe keeps its
// plain line ends, and the command's reads are the host's
// (cookedVMSMode).
func drivenTerminal(in io.Reader, args []string, inFd, outFd int) bool {
	if in != nil || multiuser.set || !term.IsTerminal(inFd) {
		return false
	}

	return len(args) == 0 || term.IsTerminal(outFd)
}

// startDrivenConsole makes the host terminal on fd the console's driven
// line, raw from now until restore. Its output goes to out, with each line
// ended by a carriage return and a line feed, as a raw terminal needs.
// ok is false, nothing changed, if fd's terminal can't be set up.
func startDrivenConsole(fd int, out io.Writer) (d *drivenConsole, ok bool) {
	line, lend, restore, ok := hostKeyTerminal(fd)
	if !ok {
		return nil, false
	}

	return &drivenConsole{
		line:    line,
		out:     console.NewTerminalOutput(out),
		lend:    lend,
		restore: restore,
	}, true
}

// bind gives c the terminal: its line as process 1's (HostLine), its
// output, the host programs' lend, and the second Ctrl/Y's exit.
func (d *drivenConsole) bind(c *console.Console) {
	c.HostLine = d.line
	c.LendTerminal = d.lend
	c.SetForceExit(d.forceExit)
	d.out.Bind(c)
	d.c = c
}

// close is govax's end at the terminal: it ends the row the cursor is
// on, if a one-shot command's last line left the cursor there
// (corevms.Terminal.EndRow: a program's record ends with a carriage
// return, its line feed owed to the next output, as VMS's driver sends
// it, and the host shell's prompt would be written over the line), waits
// for what the console's terminal still has queued to be sent
// (Terminal.Settle), and then puts the terminal back as govax found it.
// Without the wait, the last lines a one-shot command wrote could still
// be in the driver's queue when govax exits, and be lost. An
// interactive session's EXIT has ended its row already (the echo of
// Return): EndRow sends nothing then.
func (d *drivenConsole) close() {
	if c := d.c; c != nil && c.RTL != nil {
		if t := c.RTL.Terminal(); t != nil {
			t.EndRow()
			t.Settle()
		}
	}

	d.restore()
}

// forceExit is govax's end at once: a second Ctrl/Y while the first
// waits to be taken (govax stuck in its own code), or a second shutdown
// signal. The terminal is put back first.
func (d *drivenConsole) forceExit() {
	d.restore()
	os.Exit(1)
}

// terminate is SIGTERM or SIGHUP (catchShutdownSignals): govax is to end
// as EXIT ends it, without asking. The program running, if any, is
// stopped as by a Ctrl/Y (SET NOCONTROL=Y doesn't stop this one), and the
// terminal's input ends, which ends the reading loop; the batch jobs are
// then ended as when there is no terminal to ask at. It only asks: it
// runs on the signal's goroutine.
func (d *drivenConsole) terminate(c *console.Console) {
	d.terminating.Store(true)

	if e := c.Engine; e != nil {
		e.AttentionKey(cpu.AttentionCtrlY)
	}

	d.line.end()
}

// confirmEnd is RunDriven's question at govax's end with batch jobs
// executing (main.go's confirmEnd), asked at the driven terminal, unless
// a signal is ending govax.
func (d *drivenConsole) confirmEnd(c *console.Console, out io.Writer) bool {
	if d.terminating.Load() {
		return true
	}

	return confirmEnd(c, c.AskDriven, out)
}
