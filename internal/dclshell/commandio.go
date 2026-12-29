package dclshell

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
)

// The terminal I/O of a command DCL does in Go where VMS runs an image that
// talks with its user: EDIT/EDT (docs/planning/PHASE-166 - EDT plan and
// core.md, subtask 2; dclcmd.CommandIO).
//
// Such a command reads lines of SYS$INPUT after a prompt, as the image
// would with RMS's $GET and a prompt: at the terminal the prompt is
// written and a line typed; in a command procedure the line is the next
// data line, and no prompt is written. While it waits for a line typed,
// the other processes run, as they do while an image waits.
//
// Its keys are an image's. A Ctrl/C, while the command takes it (as EDT
// does with a Ctrl/C AST), is echoed Cancel by the driver and ends the
// read (corevms's Terminal.SetCommandCtrlC). A Ctrl/Y interrupts the
// command as it would interrupt the image, by the rules a long command's
// wait follows (dclwait.go's commandInterrupted): DCL reads its Ctrl/Y
// level at once, the command paused in its read; CONTINUE lets it go on,
// the read ended with no line, and any other way out (EXIT, STOP, a
// command that runs an image) ends it.

// commandRead is how one try at a CommandIO read ended.
type commandRead int

const (
	commandReadText      commandRead = iota // a line
	commandReadEnd                          // the input's end
	commandReadCancelled                    // a Ctrl/C the command takes
	commandReadHungUp                       // the terminal hung up
	commandReadInterrupt                    // a Ctrl/Y (or a Ctrl/C it doesn't take)
)

// CommandIO returns the terminal I/O for a command DCL does in Go that
// talks with its user (dclcmd.Context.CommandIO): for a session's or a
// subprocess's DCL, and process 1's at a driven console. Nil otherwise
// (process 1 with the host's terminal, as in a test's console), when the
// command reads its input as other commands do.
func (c *Interpreter) CommandIO() *dclcmd.CommandIO {
	env := c.currentEnvironment()
	if env == nil || c.subCLI == nil && !c.consoleDriven() {
		return nil
	}

	// out keeps the command's writes' line ends as the terminal driver
	// makes them, across writes.
	out := &lineEnds{}

	return &dclcmd.CommandIO{
		ReadLine: func(prompt string, maxLen int) (string, dclcmd.LineRead) {
			out.afterCR = false

			return c.readCommandIO(prompt, maxLen)
		},
		ReadKey: func() (string, dclcmd.LineRead) {
			out.afterCR = false

			return c.readCommandKey()
		},
		KeyReads:         env.KeyReads,
		InputIsTerminal:  env.InputIsTerminal,
		OutputIsTerminal: env.OutputIsTerminal,
		TakeCtrlC: func(on bool) {
			if t := env.Terminal(); t != nil {
				t.SetCommandCtrlC(on)
			}
		},
		Cancelled: func() bool {
			t := env.Terminal()

			return t != nil && t.TakeCancel()
		},
		WriteTerminal: func(text string) {
			// What DCL has queued goes first.
			if cli := c.subCLI; cli != nil {
				_ = cli.flush()
			}

			env.WriteOutput(out.crlf(text))
			c.awaitCommandOutput(env)
		},
		WriteTerminalRaw: func(text string) {
			if cli := c.subCLI; cli != nil {
				_ = cli.flush()
			}

			env.WriteOutputRaw(strings.ReplaceAll(text, "\n", "\r\n"))
			c.awaitCommandOutput(env)
		},
	}
}

// lineEnds makes a command's "\n" a CR LF as VMS's terminal driver makes
// a line feed one: a CR goes before an LF unless a CR is the byte before
// it, in the same write or at the end of the last (EDT's CR after a read,
// then an empty line, is CR LF, not CR CR LF; testdata/edt171's C12 and
// every capture of VMS's EDT, none of which has a CR alone before a
// line's end). A read starts it afresh.
type lineEnds struct {
	afterCR bool
}

// crlf is text with its line ends made CR LF.
func (l *lineEnds) crlf(text string) string {
	if text == "" {
		return text
	}

	var b strings.Builder

	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '\n' && !l.afterCR {
			b.WriteByte('\r')
		}

		b.WriteByte(c)
		l.afterCR = c == '\r'
	}

	return b.String()
}

// awaitCommandOutput holds a command's terminal output back as the driver
// holds an image's: while the terminal's output queue is above its
// high-water mark, or Ctrl/S stops it, the command waits, the other
// processes running, until the line has taken it (outq.go's water
// marks). Without the wait a command that writes much (EDT's TYPE WHOLE)
// would queue it all at once, and a Ctrl/C typed as it scrolls would come
// after the command was done. The wait ends early for a Ctrl/C the
// command takes (CommandIO.Cancelled sees it), a Ctrl/Y, or a hang-up.
func (c *Interpreter) awaitCommandOutput(env *corevms.Environment) {
	t := env.Terminal()
	if t == nil {
		return
	}

	free := func() bool { return !t.OutputHeld() || t.CancelPending() }

	if cli := c.subCLI; cli != nil {
		over := func() bool { return free() || cli.interrupted || cli.hungUp() }
		for !over() {
			cli.handBack(cliYield{kind: yieldTimer, over: over})
		}

		return
	}

	// Process 1 at a driven console: the System looks at its terminals
	// (a Ctrl/C is offered, the queue's drain wakes it), and the CPU is
	// lent to the other processes meanwhile, as awaitDriven does.
	sys := env.System

	for {
		sys.PollEvents()

		if free() || c.attentionPending() || !c.Running() {
			return
		}

		if c.canLend() {
			ran, stopped := c.lendCPU(func() bool { return free() || c.attentionPending() }, 0)
			if ran && !stopped {
				continue
			}
		}

		if e := c.machine.Engine; e != nil {
			c.RTL.HostIdle(e, sys.IdleWait)
		} else {
			sys.IdleWait()
		}
	}
}

// readCommandIO is CommandIO's ReadLine: a line of SYS$INPUT, at most
// maxLen bytes, at the terminal after prompt.
func (c *Interpreter) readCommandIO(prompt string, maxLen int) (string, dclcmd.LineRead) {
	var (
		line string
		how  commandRead
	)

	if cli := c.subCLI; cli != nil {
		line, how = c.readSessionCommandIO(cli, func() (string, bool, error) {
			return cli.env.ReadInputLine(prompt, maxLen)
		})
	} else {
		line, how = c.readConsoleCommandIO(prompt, maxLen)
	}

	return c.commandReadResult(line, how)
}

// readCommandKey is CommandIO's ReadKey: one key at the terminal
// (corevms's ReadTerminalKey), read as readCommandIO reads a line, the
// other processes running while it waits, until the key, a Ctrl/C the
// command takes, a Ctrl/Y, or a hang-up. A terminal that reads no keys
// gives the input's end.
func (c *Interpreter) readCommandKey() (string, dclcmd.LineRead) {
	env := c.currentEnvironment()
	if env == nil || !env.KeyReads() {
		return "", dclcmd.LineReadEnd
	}

	var (
		key string
		how commandRead
	)

	if cli := c.subCLI; cli != nil {
		key, how = c.readSessionCommandIO(cli, cli.env.ReadTerminalKey)
	} else {
		key, how = c.readConsoleCommandKey()
	}

	return c.commandReadResult(key, how)
}

// commandReadResult is how a CommandIO read ended as dclcmd has it: text,
// the input's end, a Ctrl/C, a hang-up, or a Ctrl/Y, which DCL acts on
// now, the command paused in its read.
func (c *Interpreter) commandReadResult(line string, how commandRead) (string, dclcmd.LineRead) {
	switch how {
	case commandReadText:
		return line, dclcmd.LineReadText
	case commandReadEnd:
		return "", dclcmd.LineReadEnd
	case commandReadCancelled:
		return "", dclcmd.LineReadCancelled
	case commandReadHungUp:
		return "", dclcmd.LineReadStopped
	}

	// A Ctrl/Y: DCL acts on it now, the command paused in its read.
	if c.commandInterrupted() {
		return "", dclcmd.LineReadResumed
	}

	return "", dclcmd.LineReadStopped
}

// readSessionCommandIO is readCommandIO and readCommandKey for a
// session's or a subprocess's DCL: its process reads (read, a line read
// or a key read, which returns corevms.ErrWait while it must wait),
// handing the CPU back while nothing has come, as readInput does, until
// the line or key, a Ctrl/C the command takes, a Ctrl/Y, or a hang-up.
func (c *Interpreter) readSessionCommandIO(cli *subprocessCLI, read func() (string, bool, error)) (string, commandRead) {
	cli.drain()

	env := cli.env
	t := env.Terminal()
	cancelled := func() bool { return t != nil && t.CancelPending() }

	for {
		line, ok, err := read()

		switch {
		case err == nil && ok:
			return line, commandReadText
		case err == nil && cli.hungUp():
			return "", commandReadHungUp
		case err == nil:
			return "", commandReadEnd
		case !errors.Is(err, corevms.ErrWait):
			cli.handBack(cliYield{kind: yieldWait, err: err})

			continue
		}

		env.ClearPendingWait()

		over := func() bool { return env.TerminalReadReady() || cli.interrupted || cli.hungUp() || cancelled() }
		for !over() {
			cli.handBack(cliYield{kind: yieldTimer, over: over})
		}

		switch {
		case cancelled():
			env.TerminalDone()
			t.TakeCancel()

			return "", commandReadCancelled
		case cli.hungUp():
			env.TerminalDone()

			return "", commandReadHungUp
		case cli.interrupted:
			env.TerminalDone()

			return "", commandReadInterrupt
		}
	}
}

// readConsoleCommandIO is readCommandIO for process 1's DCL at a driven
// console: a procedure's data line as readDrivenInput reads one, or the
// terminal's line through the driver (drivenread.go), the other processes
// running meanwhile, until a line, a Ctrl/C the command takes, an
// interrupt key for the machine, or a hang-up.
func (c *Interpreter) readConsoleCommandIO(prompt string, maxLen int) (string, commandRead) {
	env := c.RTL

	if line, ok, handled := env.ReadInputRecord(maxLen); handled {
		if !ok {
			return "", commandReadEnd
		}

		return line, commandReadText
	}

	t := env.Terminal()
	cancelled := func() bool { return t != nil && t.CancelPending() }

	line, ok, interrupted := c.readDrivenUntil(prompt, corevms.TerminalReadOptions{}, false, cancelled)
	how := c.consoleCommandRead(ok, interrupted)

	if how == commandReadText && len(line) > maxLen {
		line = line[:maxLen]
	}

	return line, how
}

// readConsoleCommandKey is readCommandKey for process 1's DCL at a driven
// console: the key read through the driver, waited for as
// readConsoleCommandIO waits for a line.
func (c *Interpreter) readConsoleCommandKey() (string, commandRead) {
	env := c.RTL
	t := env.Terminal()
	cancelled := func() bool { return t != nil && t.CancelPending() }

	key, ok, interrupted := c.readDrivenWith(env.ReadTerminalKey, false, cancelled)

	return key, c.consoleCommandRead(ok, interrupted)
}

// consoleCommandRead is how process 1's read of its driven console for a
// command ended, from readDrivenUntil's ok and interrupted.
func (c *Interpreter) consoleCommandRead(ok, interrupted bool) commandRead {
	t := c.RTL.Terminal()

	switch {
	case interrupted && t != nil && t.TakeCancel():
		return commandReadCancelled
	case interrupted && c.attentionPending():
		return commandReadInterrupt
	case interrupted, !ok && c.TerminalHungUp():
		return commandReadHungUp
	case !ok:
		return commandReadEnd
	}

	return commandReadText
}
