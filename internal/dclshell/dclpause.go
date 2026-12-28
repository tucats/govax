package dclshell

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/registers"
)

// LIB$PAUSE (docs/planning/PHASE-57, "PAUSE"; the 5.0 manual's LIB-299): an image
// asks to be paused and to give DCL the terminal, as a Ctrl/Y typed at
// the terminal would. DCL reads the Ctrl/Y level (readControlYLevel)
// wherever the image was run from, command level 0 included, with its
// ordinary prompt:
//
//   - CONTINUE resumes the image: LIB$PAUSE returns SS$_NORMAL.
//   - EXIT and STOP end the image; in a procedure they end every
//     procedure, as at the Ctrl/Y level. STOP calls none of the image's
//     exit handlers. EXIT lets the image exit, its handlers called.
//     $STATUS after either is SS$_NORMAL (VMS V7.1). After CONTINUE at command
//     level 0, the image's own status doesn't become $STATUS (VMS V7.1:
//     pauseContinued).
//   - A command that would run an image, a procedure, or a SPAWN ends
//     the image first, then runs: at level 0 once the command that ran
//     the image is done (as LIB$DO_COMMAND's text runs, dclchain.go), in
//     a procedure at level 0 once every procedure has ended (afterStop).
//     VMS lets SPAWN run with the image paused (the DCL Dictionary's
//     SPAWN example); govax can't while process 1 is inside a shim.
//   - Any other command runs with the image paused, in the context of
//     the level that ran it.
//
// The image isn't run down while DCL reads. In process 1 the shim runs
// on the console's own goroutine, so DCL reads there and then
// (pauseProcessOne). The console is Go and has no stub to enter, so no
// CHMS is made there. For STOP the shim ends the image once DCL has done
// (corevms.ErrExit), and for EXIT it calls $EXIT on the image's stack
// (corevms's ExitRequest). The run that started the image runs it down.
//
// In a session or a subprocess, DCL is supervisor-mode code that runs
// from its stub on the supervisor stack, and LIB$PAUSE, which an image
// calls in user mode, enters it as a callback enters VMS's DCL: by a
// CHMS, the architecture's way from user mode to supervisor mode. The
// routine's XFC ends as a CHMS instruction would (corevms's
// ChangeModeRequest), and the trap goes to the change mode handler that
// the stub declared when it started (subcli.go's chms). The handler's
// shim hands the interpreter the CPU, which reads the level
// (imageInterrupted) with the image stopped beneath the trap's frame on
// the supervisor stack. CONTINUE returns from the handler by REI, and
// LIB$PAUSE's caller goes on with SS$_NORMAL. EXIT makes the REI return
// to the image's exit, its exit handlers called (unconfirmed for a
// pause: the probe's image declared none), and STOP ends the image
// there. $STATUS is SS$_NORMAL after either.
//
// The trap carries nothing that the handler trusts. Any program can
// execute a CHMS, with any code, and VMS's DCL answers one that it has
// no request for with CLI$_INVREQTYP in R0 (testdata/mode210's C1). So
// what makes a trap a pause is a mark that LIB$PAUSE's Go routine sets
// as it asks for the trap (pauseRequested), which no instruction of an
// image's can set.
//
// VMS V7.1 showed nothing before the prompt, read the terminal in a
// procedure too, and paused with SET NOCONTROL=Y in effect
// (testdata/lib57's interactive part). Unconfirmed: a CLI reading its
// commands from a file or mailbox (LOGINOUT's, not interactive) is
// batch, where LIB$PAUSE does nothing (the 5.0 manual). Not reproduced:
// VMS's %DCL-W-COMPLX for a lexical function at a pause in a procedure
// (I5's F$ENVIRONMENT("DEPTH")), which one case can't explain.

// pauseProcessOne is LIB$PAUSE in process 1 (see above). The machine is
// mid-instruction, so the other processes don't run meanwhile
// (consoleCommands, as for XFC$CONSOLE_CMD).
func (c *Interpreter) pauseProcessOne() (uint32, error) {
	c.consoleCommands++
	defer func() { c.consoleCommands-- }()

	level := c.currentLevel()
	prompt := &controlYPrompt{pause: true, depth: len(c.levels)}

	if c.readControlY(prompt, level) {
		// At command level 0 the image's end, once it has gone on,
		// leaves $STATUS as it was (VMS V7.1: testdata/lib57's
		// interactive part, I1).
		c.pauseContinued = level == nil

		return ssNormal, nil
	}

	// EXIT or STOP: $STATUS is SS$_NORMAL (VMS V7.1, I2, I3, I6), even
	// if an earlier pause in the image was continued (unconfirmed: the
	// probe's images pause once).
	c.pauseContinued = false
	c.RTL.Process.ExitStatus = ssNormal

	// STOP ends the image here, with none of its exit handlers called.
	// So does EXIT while a debugger's session holds the image, which
	// reports the end.
	if prompt.stop || c.machine.InDebugger() {
		return ssControlY, corevms.ErrExit
	}

	// EXIT: the image exits, its exit handlers called, as $EXIT ends
	// it. The call of $EXIT is made from here, on the image's stack.
	c.home.pauseExited = true

	return 0, c.RTL.ExitRequest(ssCLIForcedExit)
}

// pause is LIB$PAUSE in cli's process (see above): it asks for a CHMS
// trap, which takes the process to the CLI's change mode handler, whose
// shim hands the interpreter the CPU to read the Ctrl/Y level. A CLI
// that isn't interactive does nothing (SS$_NORMAL), and so does a pause
// while a Ctrl/Y's AST is queued, which reads the Ctrl/Y level itself
// once the process takes it.
func (cli *subprocessCLI) pause() (uint32, error) {
	switch {
	case cli.login && cli.input != nil && !cli.input.Interactive():
		return ssNormal, nil
	case !cli.imageActive, cli.controlYAST != astNone:
		return ssNormal, nil
	}

	cli.pauseRequested = true

	return ssNormal, &corevms.ChangeModeRequest{Mode: registers.Supervisor, Code: cliPauseCode}
}
