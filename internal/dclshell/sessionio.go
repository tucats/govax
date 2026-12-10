package dclshell

import (
	"os/exec"

	"github.com/tucats/govax/internal/corevms"
)

// A command's terminal I/O in a session (docs/planning/PHASE-146 -
// commands in Go.md, Decision 5). Process 1's DCL reads the host's input
// and asks the host's terminal its size, as it always has. A session's DCL,
// or a subprocess's, has a terminal of its own, and a command it runs reads
// that terminal and pages by that terminal's size: each of these returns
// nil for process 1, leaving the command its usual way.

// ReplyPrompter returns what writes a prompt and reads the reply a command
// waits for at the terminal (TYPE/PAGE's "Press RETURN to continue";
// dclcmd.Context.AskReply): for a session's DCL, its terminal, Ctrl/Z its
// end of file, as INQUIRE reads it. A process that isn't interactive (a
// batch job) reads the end of file at once, so a paged display ends after
// its first screen. Nil for process 1's DCL, but at a driven console,
// where it reads as a session's does.
func (c *Interpreter) ReplyPrompter() func(prompt string) (string, bool) {
	cli := c.subCLI
	if cli == nil {
		// Process 1 at a driven console reads its terminal as a session
		// does (drivenread.go).
		if c.consoleDriven() {
			return func(prompt string) (string, bool) {
				line, ok, _ := c.readDriven(prompt, corevms.TerminalReadOptions{}, false)

				return line, ok
			}
		}

		return nil
	}

	if c.RTL != nil && c.RTL.JobModeName() != "INTERACTIVE" {
		return func(string) (string, bool) { return "", false }
	}

	return cli.readTerminal
}

// InputReader returns what reads a line of SYS$INPUT for a command DCL
// does in Go (dclcmd.Context.ReadInput): a session's, or a subprocess's,
// reads through its CLI, which hands the CPU back while it waits for a
// line typed (subprocessCLI.readInput). Process 1's at a driven console
// reads a SYS$INPUT that isn't the terminal (a procedure's data lines) as
// any process does, and the terminal through the driver, as its prompts
// read it (drivenread.go): Ctrl/Z, Ctrl/C, or Ctrl/Y ends the input. Nil
// for process 1's DCL otherwise, its command reading the process's input
// itself (corevms.Environment.ReadLine).
func (c *Interpreter) InputReader() func(maxLen int) (string, bool) {
	if c.subCLI != nil {
		return c.subCLI.readInput
	}

	if c.consoleDriven() {
		return c.readDrivenInput
	}

	return nil
}

// readDrivenInput reads a line of process 1's SYS$INPUT, at most maxLen
// bytes, at a driven console (InputReader). The terminal's read has no
// prompt, as a command's read of SYS$INPUT at VMS's terminal has none.
func (c *Interpreter) readDrivenInput(maxLen int) (string, bool) {
	if line, ok, handled := c.RTL.ReadInputRecord(maxLen); handled {
		return line, ok
	}

	line, ok, interrupted := c.readDriven("", corevms.TerminalReadOptions{}, false)
	if !ok || interrupted {
		return "", false
	}

	if len(line) > maxLen {
		line = line[:maxLen]
	}

	return line, true
}

// readInputLine reads a line of SYS$INPUT for a command DCL does in Go,
// as InputReader's reader does.
func (c *Interpreter) readInputLine(maxLen int) (string, bool) {
	if read := c.InputReader(); read != nil {
		return read(maxLen)
	}

	return c.RTL.ReadLine(maxLen)
}

// SessionScreen returns what gives the height and width of the screen a
// session's DCL writes to (dclcmd.Context.ScreenSize): its terminal's page
// length and width, as SET TERMINAL leaves them: process 1's too at a
// driven console. Nil for process 1's DCL otherwise, and for a process
// with no terminal.
func (c *Interpreter) SessionScreen() func() (height, width int) {
	cli := c.subCLI
	if cli == nil && !c.consoleDriven() {
		return nil
	}

	env := c.RTL
	if cli != nil {
		env = cli.env
	}

	t := env.Terminal()
	if t == nil {
		return nil
	}

	return func() (height, width int) {
		width, height = t.ScreenSize()

		return height, width
	}
}

// atConsole reports whether the DCL running now is at the console's line:
// process 1's, or a process's whose terminal is the console (the
// operator's session, or a subprocess in single-user govax), or one with
// no terminal of its own.
func (c *Interpreter) atConsole() bool {
	cli := c.subCLI
	if cli == nil || c.RTL == nil {
		return true
	}

	t := cli.env.Terminal()

	return t == nil || t.IsConsole(c.RTL.System)
}

// Remote reports whether the DCL running now is at a terminal that isn't
// the console's line (dclcmd.Context.Remote): one where a host program
// can't run.
func (c *Interpreter) Remote() bool { return !c.atConsole() }

// TerminalLender returns how a command runs a host program at the
// terminal (dclcmd.Context.LendTerminal): the Interpreter's LendTerminal
// at the console's line; at another terminal, its line's, if the line can
// run one (an SSH session with a pty: docs/planning/PHASE-147 - SSH.md,
// Decision 10); and otherwise nil. A DCL with no terminal (a batch job's)
// is lent none on a multiuser system, where the console's terminal is the
// operator's (the phase's security review); in single-user govax it is
// the console's, the one user's.
func (c *Interpreter) TerminalLender() func(cmd *exec.Cmd) error {
	cli := c.subCLI
	if cli == nil || c.RTL == nil {
		return c.LendTerminal
	}

	t := cli.env.Terminal()

	switch {
	case t == nil && c.Multiuser():
		return nil
	case t == nil || t.IsConsole(c.RTL.System):
		return c.LendTerminal
	}

	return t.HostProgramRunner()
}
