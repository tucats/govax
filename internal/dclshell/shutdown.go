package dclshell

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// A multiuser system's shutdown (docs/planning/PHASE-145 - the system
// loop.md, Decision 7; corevms's shutdown.go has the whole of it).
//
// The operator asks for it with SYSMAN's SHUTDOWN NODE (nodeshutdown.go)
// or, when the configuration allows it (LogoutShutdownSetting), with
// LOGOUT at the console. The console
// session's DCL asks first, at its terminal, as INQUIRE reads:
//
//	This will shut down the system and log out 3 users. Shut down? (Y or N) [N]:
//
// counting every interactive job, the operator's own included. With batch
// jobs executing, a Yes is followed by the question single-user govax
// asks before it ends them. A No to either, or anything but a Y, goes
// back to the prompt with nothing changed. A Yes to both sets the
// System's shutdown request, and the console session's DCL waits, with
// no prompt, for the shutdown to delete its process (holdForShutdown).
//
// LOGOUT/SHUTDOWN, govax's own, is the operator saying Yes before being
// asked: neither question is asked, and the console says instead
//
//	Shutting down VMS and logging out 3 users.
//	Shutting down VMS, logging out 3 users, and ending 2 batch jobs.
//
// the second with batch jobs executing, which are ended as after a Yes
// (the shutdown reports them too, GOVAX-I-JOBSENDED).
//
// The system loop sees the request and returns (RunSystem's stop), and
// the main goroutine calls ShutDown, which notifies the other sessions,
// deletes them, ends the batch jobs, and deletes the console session
// last, stepping the machine (RunSystem again) while each group goes.

// LogoutShutdownSetting is the configuration key that lets the console
// session's LOGOUT shut the system down (docs/planning/PHASE-184 - web
// terminal milestone.md, subtask 12). A LOGOUT that shuts down ends
// every session at once, its users told only that the system is shutting
// down; SYSMAN's SHUTDOWN NODE gives them warnings first, minutes apart.
// So the LOGOUT is off unless the key is present and true, as for a
// system being tested or debugged, and otherwise the console's LOGOUT
// and LOGOUT/SHUTDOWN are refused (GOVAX-E-USESYSMAN), the session
// staying logged in.
const LogoutShutdownSetting = "vax.console.logout.shutdown"

// LogoutShutsDown reports whether the console session's LOGOUT may shut
// the system down: LogoutShutdownSetting is present and true.
func LogoutShutsDown() bool {
	return settings.GetBool(LogoutShutdownSetting)
}

// shutdownGrace is how long, in the host's time, the shutdown waits for
// a group of processes to be deleted before it deletes what is left at
// once: a process whose deletion never runs mustn't keep govax from
// ending.
const shutdownGrace = 10 * time.Second

// consoleLogout is LOGOUT in a multiuser system's console session, when
// it shuts down (Phase 184's console; not one whose console is a
// terminal like the others, corevms.System.ConsoleReturns, where it logs
// the session out): the questions (see above), and on Yes the shutdown
// request; with /SHUTDOWN (now), the request at once, after the line
// that says so.
func (c *Interpreter) consoleLogout(cli *subprocessCLI, now bool) {
	sys := cli.env.System

	users := "1 user"
	if n := sys.InteractiveJobs(); n != 1 {
		users = fmt.Sprintf("%d users", n)
	}

	if now {
		c.Printf("%s.\n", shutdownNotice(users, sys.ExecutingJobs()))
		sys.RequestShutdown()
		cli.holdForShutdown()
	}

	if !c.consoleAgrees(cli, "This will shut down the system and log out "+users+". Shut down? (Y or N) [N]: ") {
		return
	}

	if n := sys.ExecutingJobs(); n > 0 {
		what, them := "1 batch job", "it"
		if n > 1 {
			what, them = fmt.Sprintf("%d batch jobs", n), "them"
		}

		c.Printf("%%%s\n", vmserrors.New(vmserrors.GOVAX_JOBSEXECUTING, what, them).Error())

		if !c.consoleAgrees(cli, "End "+them+" and exit? (Y or N) [N]: ") {
			return
		}
	}

	sys.RequestShutdown()
	cli.holdForShutdown()
}

// shutdownNotice is LOGOUT/SHUTDOWN's line, without its period: the
// users it logs out ("3 users"), and the batch jobs executing, which it
// ends, when there are any.
func shutdownNotice(users string, jobs int) string {
	switch jobs {
	case 0:
		return "Shutting down VMS and logging out " + users
	case 1:
		return "Shutting down VMS, logging out " + users + ", and ending 1 batch job"
	}

	return fmt.Sprintf("Shutting down VMS, logging out %s, and ending %d batch jobs", users, jobs)
}

// consoleAgrees asks the operator prompt, and reports whether the answer
// starts with a Y. A Ctrl/Z is No. The line hanging up instead is the end
// of the console's input, a shutdown without questions: the CLI holds
// there.
func (c *Interpreter) consoleAgrees(cli *subprocessCLI, prompt string) bool {
	reply, ok := c.readTerminal(prompt)

	if !ok && cli.env.SessionHungUp() {
		cli.holdForShutdown()
	}

	return ok && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(reply)), "Y")
}

// holdForShutdown is the console session's DCL once the system is to shut
// down: what it wrote goes out, and it hands the CPU back for good, its
// process waiting until the shutdown deletes it, which unwinds the
// interpreter (handBack's errCLIAborted). It never returns.
func (cli *subprocessCLI) holdForShutdown() {
	_ = cli.flush()

	for {
		cli.handBack(cliYield{kind: yieldHold})
	}
}

// ShutDown is a multiuser system's shutdown, from process 1's DCL once
// RunSystem has returned (see above); operator is the console session,
// nil or deleted if it has gone, or, in a system whose console is a
// terminal like the others (corevms.System.ConsoleReturns), whoever is
// logged in there now (corevms.System.ConsoleSession), possibly no one. In order: every other session is told
// (corevms.ShutdownNotice) and deleted; the batch jobs are ended, as
// single-user govax ends them, the console told how; every other process
// is deleted; process 1, which is SYSTEM, runs SYS$MANAGER:SYSHUTDWN.COM
// (runSiteShutdown); OPCOM says the system is shutting down and closes
// the operator log (corevms.OperatorShutdown); and the console session
// is deleted last, with no
// LOGOUT report. Each group is deleted while the system loop steps the machine,
// so that each session's line hangs up after its output has gone out. An
// error is the loop's, a system failure.
func (c *Interpreter) ShutDown(operator *corevms.Environment) error {
	sys := c.RTL.System
	sys.RequestShutdown()

	if operator != nil && operator.Deleted {
		operator = nil
	}

	// A SHUTDOWN NODE's users have had its warnings, the last at 0
	// minutes, so they are told nothing more (nodeshutdown.go).
	node, invokeSite := sys.NodeShutdown()
	if !node {
		sys.NotifySessions(corevms.ShutdownNotice, operator)
	}

	sys.EndSessions(operator)

	if err := c.runUntil(func() bool { return sys.SessionsLeft(operator) == 0 }); err != nil {
		return err
	}

	if requeued, ended, err := sys.EndSessionJobs(); err != nil {
		c.reportShutdown(operator, "%GOVAX-W-QUEUES, batch jobs not ended\n"+rms.CauseLines(err, true))
	} else if requeued+ended > 0 {
		c.reportShutdown(operator, "%"+vmserrors.New(vmserrors.GOVAX_JOBSENDED, requeued, ended).Error())
	}

	sys.EndOtherProcesses(operator)

	if err := c.runUntil(func() bool { return sys.ProcessesLeft(operator) == 0 }); err != nil {
		return err
	}

	sys.DeleteOthersNow(operator)

	// /NOINVOKE_SYSHUTDOWN leaves the site's procedure out.
	if invokeSite {
		c.runSiteShutdown(operator)
	}

	// OPCOM's last messages, which close the operator log.
	sys.OperatorShutdown()

	// SHUTDOWN NODE's last line, at the console, as VMS's.
	if node {
		c.reportShutdown(operator, corevms.ShutdownComplete)
	}

	if operator == nil {
		return nil
	}

	sys.EndSession(operator)

	if err := c.runUntil(func() bool { return operator.Deleted }); err != nil {
		return err
	}

	sys.DeleteNow(operator)

	return nil
}

// siteShutdown is the command that runs the site's shutdown procedure,
// if the system volume has one (VMS's SYS$MANAGER:SYSHUTDWN.COM, which
// its SHUTDOWN.COM runs at the same point; govax seeds a file holding
// only comments).
const siteShutdown = `if f$search("SYS$MANAGER:SYSHUTDWN.COM") .nes. "" then @sys$manager:syshutdwn`

// runSiteShutdown runs SYSHUTDWN.COM in process 1, which is SYSTEM, with
// what it displays going to the console session's terminal (or, with
// none, process 1's output). A failure is reported, and the shutdown
// goes on. Process 1 has the CPU back here: the system loop has
// returned.
func (c *Interpreter) runSiteShutdown(operator *corevms.Environment) {
	out := c.RTL.System.IdleConsoleWriter()
	if operator != nil {
		out = operator.SessionOutput()
	}

	if out != nil {
		saved := c.Out
		c.Out = out

		defer func() { c.Out = saved }()
	}

	if err := c.DispatchConsole(siteShutdown); err != nil && !vmserrors.MessageInhibited(err) {
		c.Printf("%%%s\n", err)
	}
}

// runUntil runs the system loop until done reports true, or for
// shutdownGrace at most.
func (c *Interpreter) runUntil(done func() bool) error {
	if done() {
		return nil
	}

	deadline := time.Now().Add(shutdownGrace)

	return c.RunSystem(func() bool { return done() || time.Now().After(deadline) })
}

// reportShutdown writes text, a line, to the console session's terminal,
// or, with none, to the idle console (corevms's consoleline.go) or else
// process 1's output.
func (c *Interpreter) reportShutdown(operator *corevms.Environment, text string) {
	if operator != nil {
		operator.WriteSession(text)

		return
	}

	if c.RTL.System.WriteIdleConsole(text) {
		return
	}

	c.Printf("%s\n", text)
}
