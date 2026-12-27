package console

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// CommandLineString is any "left over" text from govax's own command line,
// put here by cmd/govax when it parses its options: the one-shot command,
// which RunCommandLine runs once STARTUP.COM is done. Empty, there is none.
var CommandLineString string

// RunCommandLine is the text after the image's file name in govax's own
// "run" command line (cmd/govax): the one-shot command's RUN gives it to
// the image as its command text (RunOptions.CommandLine), as a foreign
// command's parameters are given. The host's shell has already parsed it,
// so it's passed as it is, without DCL's uppercasing.
var RunCommandLine string

// CommandLineErr returns the failure of the one-shot command given on
// govax's command line, or nil.
func (c *Console) CommandLineErr() error { return c.commandLineErr }

// Time runs one command (via dispatch) and prints how long it took.
func (c *Console) Time(cmd string, dispatch func(string) error) error {
	if err := c.RequireInit(); err != nil {
		return err
	}

	if strings.TrimSpace(cmd) == "" {
		c.Printf("Time is %s\n", time.Now().Format(time.RFC1123))

		return nil
	}

	// The engine's count only grows, so the difference is the command's.
	// A command that makes a new engine (INITIALIZE/MEMORY) is counted
	// from the new engine's start.
	engine := c.Engine
	startCount := engine.InstructionCount()
	start := time.Now()
	err := dispatch(cmd)
	elapsed := time.Since(start)

	executed := c.Engine.InstructionCount()
	if c.Engine == engine {
		executed -= startCount
	}

	// Only a command that ran VAX instructions has a count and a rate.
	if executed > 0 && elapsed > 0 {
		rate := float64(executed) / elapsed.Seconds()

		c.Printf("Elapsed time: %f seconds, %s instructions, %s instructions/second\n",
			elapsed.Seconds(), scaleCount(float64(executed)), scaleCount(rate))
	} else {
		c.Printf("Elapsed time: %f seconds\n", elapsed.Seconds())
	}

	return err
}

// scaleCount formats a count with a k, m, or b suffix, such as 2.3m.
func scaleCount(n float64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fb", n/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1fm", n/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.1fk", n/1e3)
	}

	return fmt.Sprintf("%.0f", n)
}

// RunCommandLine runs the one-shot command: the text left on govax's own
// command line once its options are parsed (CommandLineString). cmd/govax
// calls it once STARTUP.COM has run, as a login command procedure runs before
// the command interpreter reads its input (docs/planning/PHASE-50 - DCL command
// procedures.md): the command is level 0's input, in place of the
// terminal, and the session ends when it's done. It reports whether there
// was a command to run; its failure is CommandLineErr's.
func (c *Console) RunCommandLine(dispatch func(string) error) bool {
	if CommandLineString == "" {
		return false
	}

	text := CommandLineString
	CommandLineString = ""
	c.runCommandLine, RunCommandLine = RunCommandLine, ""

	// The command is the user's program, not boot: hold it to the
	// --instruction-limit and --time-limit options.
	c.ApplyRunLimits()

	// The command ends the session either way: a failed one-shot command
	// shouldn't leave the user at a prompt. run (cmd/govax) reports its
	// failure and exits nonzero.
	_ = c.TakeLimitStop()

	defer c.Finish()

	status := dispatch(text)
	limit := c.TakeLimitStop()

	if status != nil {
		c.commandLineErr = status
	} else if limit != nil {
		// The program was stopped by --instruction-limit or --time-limit.
		// ReportStop has shown the message and let the command finish
		// normally, as it should at the prompt; but a one-shot command
		// that didn't run to its end has failed. The message is marked as
		// shown already, so govax doesn't print it a second time.
		c.commandLineErr = vmserrors.InhibitMessage(limit)
	}

	return true
}

// Printf writes to the output of the DCL running now.
func (c *Console) Printf(format string, args ...any) {
	c.Interpreter.Printf(format, args...)
}

// HelpCommand implements DCL's HELP (dclcmd.Context.Help, docs/planning/PHASE-90 -
// VMS help.md, subtask 6): its qualifiers, read from r, and its responses
// read from SYS$INPUT. When there's no /LIBRARY and SYS$HELP:HELPLIB.HLB
// can't be opened, it reads govax's own HELPLIB.HLB.
func (c *Console) HelpCommand(r *dcl.Result) error {
	// given: typed on the command line, not a /DEFAULT the grammar filled in.
	given := func(q string) bool { return r.Present(q) && !r.Defaulted(q) && !r.Negated(q) }

	topic := r.String("TOPIC")
	opts := dclcmd.HelpOptions{
		Words:         help.Split(topic),
		Prompt:        !r.Negated("PROMPT"),
		Instructions:  !r.Negated("INSTRUCTIONS"),
		LibList:       !r.Negated("LIBLIST"),
		NoLibrary:     r.Negated("LIBRARY"),
		NoUserLibrary: r.Negated("USERLIBRARY"),
		OutputGiven:   given("OUTPUT"),
		NoOutput:      r.Negated("OUTPUT"),
		Paged:         given("PAGE"),
		NoPage:        r.Negated("PAGE"),
	}

	if !opts.NoLibrary {
		opts.Library = r.String("LIBRARY")
	}

	if opts.OutputGiven {
		opts.Output = r.String("OUTPUT")
	}

	if given("USERLIBRARY") {
		opts.UserLibraries = append([]string{}, r.List("USERLIBRARY")...)
	}

	if opts.Paged {
		opts.Page = r.List("PAGE")
	}

	for _, q := range []string{"SEARCH", "EXACT", "HIGHLIGHT", "WRAP", "MESSAGE"} {
		if given(q) {
			opts.Unimplemented = "/" + q

			break
		}
	}

	defer c.EndHelpInput()

	return c.cmd().Help(opts, c.ReadHelpResponse, c.OutputToFile())
}

// DebuggerHelp is the debugger's help library: DBG$HELP's file, or
// SYS$HELP:DBG$HELP.HLB, or govax's own copy when that can't be opened
// (debugger.Console).
func (c *Console) DebuggerHelp() (help.Library, error) {
	return c.cmd().DebuggerHelpLibrary(bootdata.DebugHelpLibrary)
}

// ReadDebuggerReply reads a response to the debugger's HELP as DCL's HELP
// reads one: from SYS$INPUT, a procedure's data lines when the debugger
// runs in one, else the terminal after the prompt. In a multiuser
// system's SYSDEBUG it is read as the session's DBG> lines are, at the
// operator's terminal with the machine frozen (runSystemDebugger).
func (c *Console) ReadDebuggerReply(prompt string) (string, bool) {
	if op := c.sysDebugTerminal; op != nil {
		return op.ReadLineFrozen(prompt, maxSysDebugLine, c.sysDebugRecall)
	}

	return c.ReadHelpResponse(prompt)
}

// ExecutingJobs is how many batch jobs this session runs now, which
// ending it would end (docs/planning/PHASE-98 - batch queues.md,
// Decision 11): cmd/govax asks before it does.
func (c *Console) ExecutingJobs() int {
	if c.RTL == nil {
		return 0
	}

	return c.RTL.System.ExecutingJobs()
}

// DetachedProcesses is how many detached processes a program or RUN
// (Process) made are running (corevms's DetachedProcesses): a
// single-user govax's end says it stops them (docs/planning/PHASE-174 -
// RUN process.md, Decision 15).
func (c *Console) DetachedProcesses() int {
	if c.RTL == nil {
		return 0
	}

	return c.RTL.System.DetachedProcesses("")
}

// EndBatchJobs ends the batch jobs this session runs as a system's stop
// ends them (corevms's EndSessionJobs): requeued as restarts if /RESTART,
// else ended with JBC$_QUERESET. It returns how many of each.
func (c *Console) EndBatchJobs() (requeued, ended int, err error) {
	if c.RTL == nil {
		return 0, 0, nil
	}

	return c.RTL.System.EndSessionJobs()
}

// ResumeQueueManager starts the queue manager in this session when the
// queue database says it was running (Decision 11), as govax starts after
// STARTUP.COM; a failure is shown, and the session goes on.
func (c *Console) ResumeQueueManager() {
	if c.RTL == nil {
		return
	}

	if err := c.RTL.ResumeQueueManager(); err != nil {
		fmt.Fprintf(c.Out, "%%GOVAX-W-QUEUES, queue manager not started\n%s\n", rms.CauseLines(err, false))
	}
}

// showHostReports shows the reports of the host's locks not yet shown
// (corevms's hostreport.go).
func (c *Console) showHostReports() {
	if c.RTL != nil {
		c.RTL.System.ShowHostReports()
	}
}

// EndSession ends the console's use of the machine as govax exits: a
// LOGOUT command's report is written (WriteLogoutReport), the
// batch jobs it runs are ended or requeued (EndBatchJobs), an image of
// process 1's that never exited is run down, the other processes are
// deleted (their files closed), SPAWN/HOST/NOWAIT programs are ended, and
// every file process 1 and DCL's OPEN have open is closed, so that what
// they wrote reaches the volumes before they're dismounted; so are the
// operator log, if one was begun (corevms.CloseOperatorLog), and the
// page file. The queue manager's lock is let go.
func (c *Console) EndSession() {
	c.WriteLogoutReport()

	if _, _, err := c.EndBatchJobs(); err != nil {
		fmt.Fprintf(c.Out, "%%GOVAX-W-QUEUES, batch jobs not ended\n%s\n", rms.CauseLines(err, true))
	}

	c.showHostReports()
	c.EndHostJobs()
	c.RunDownAbandonedImage()
	c.EndOtherProcesses()
	c.CloseDCLFiles()

	if c.RTL != nil {
		c.RTL.System.CloseOperatorLog()
		c.RTL.CloseFiles()

		if err := c.RTL.ClosePageFile(); err != nil {
			fmt.Fprintf(c.Out, "%%GOVAX-W-PAGEFILE, page file not closed\n%s\n", rms.CauseLines(err, true))
		}

		// The manager's lock last, so that its record goes with it
		// (hostlock's holders.go).
		c.RTL.System.QueueManager().Close()
	}
}
