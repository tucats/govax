package dclshell

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// DCL in a batch job (docs/planning/PHASE-98 - batch queues.md, subtask 8;
// Decision 6). The job controller (corevms's batch.go) creates the job's
// process logged in to the job's user, its SYS$OUTPUT the log file, and
// starts its CLI with corevms.CLIStartup's Batch set; the CLI then does
// what VMS 7.1's did in the probe's runs (testdata/bat98/vax, the job
// logs and THE JOB'S VIEW):
//
//   - SYS$LOGIN, SYS$LOGIN_DEVICE, and SYS$SCRATCH are the account's home
//     in the job table and SYS$DISK in the process table, executive mode,
//     and the default directory is there, as at an interactive login
//     (dcllogin.go);
//   - the global symbol $RESTART is "FALSE", or "TRUE" in a restarted run,
//     when BATCH$RESTART is the job's last SET RESTART_VALUE; Ctrl/T and
//     Ctrl/Y are disabled, and the prompt is "$ ";
//   - the login procedures run, SYLOGIN and the account's (LOGIN.COM at
//     depth 1), with verification on, a batch job's default (the DCL
//     Dictionary's SET VERIFY), so that they show in the log unless they
//     turn it off, as VMS's SYLOGIN.COM and govax's do (dclloginproc.go);
//   - each of the job's files runs as the job's own command stream at
//     command level 0 (F$ENVIRONMENT("DEPTH") 0 in it, 1 in a procedure
//     it calls), with the job's parameters as P1 to P8. govax runs each at
//     a command level of its own, so that its labels, GOTO, and DCL's error
//     handling are a procedure's, and counts that level as level 0
//     (Shell.batchBase);
//   - the first file is verified as the login procedures leave verification
//     (VMS 7.1's showed F$VERIFY() 0 in it, testdata/bat98's job logs: that
//     VAX's login procedures left it off), and each later one starts
//     verified; a restart begins with the file its last run stopped in
//     (BatchJob.First);
//   - a file that ends with an error or a severe error ends the job (its
//     EXIT's status, or a command's that DCL's ON action ended it on, with
//     no message for it in the log); one ending with a warning goes on to
//     the next; the job's status is its last file's;
//   - at the end, LOGOUT's report ends the log (subcli.go's cliCommand).

// runBatch is a batch job's CLI: its whole run, on the interpreter's
// goroutine, with the process's Shell current (see above).
func (cli *subprocessCLI) runBatch() {
	c := cli.c
	b := cli.batch
	sh := cli.shell

	globals := sh.dclSymbols.globals()

	restart := "FALSE"
	if b.Restarted {
		restart = "TRUE"
		globals["BATCH$RESTART"] = dclSymbol{name: "BATCH$RESTART", minLength: len("BATCH$RESTART"), value: b.RestartValue, global: true}
	}

	globals["$RESTART"] = dclSymbol{name: "$RESTART", minLength: len("$RESTART"), value: restart, global: true}

	// No key reaches a batch job: Ctrl/T and Ctrl/Y are both disabled
	// (F$ENVIRONMENT's CONTROL "" and NOCONTROL "T,Y", as VMS 7.1's
	// job showed).
	cli.startSession(b.Device, b.Directory, b.LGICMD, controlKeys{noY: true}, true)

	dispatch := cli.dispatchGuarded

	status := uint32(ssNormal)

	for i, file := range b.Files {
		// A restart goes on from the file its last run stopped in.
		if i < b.First {
			continue
		}

		if !c.Running() || c.stopping {
			break
		}

		if i > b.First {
			c.Verify = true
		}

		c.RTL.SetBatchFile(i)

		sh.batchBase = 1
		exit, err := c.runProcedure(procedureCommand{file: batchFileName(file), params: b.Parameters}, dispatch)
		sh.batchBase = 0

		if err != nil {
			if !vmserrors.MessageInhibited(err) {
				c.Printf("%s", c.FailureText(err))
			}

			status = errorStatus(err)

			break
		}

		status = exit.status

		if severity := status & 7; severity == 2 || severity == 4 {
			break
		}
	}

	c.setStatus(status, nil)
	cli.status = status
}

// runLoginFile is the start of a LOGINOUT process's DCL that is neither
// a batch job's nor an interactive login's (a $CREPRC or RUN of
// LOGINOUT): $RESTART defined "FALSE"; for RUN/AUTHORIZE, the account's
// home and login procedures, as a batch job's; then, when SYS$INPUT is a
// file (corevms's LoginCommandFile), the file run as a command procedure
// at level 0, as VMS 7.1's DCL ran it (docs/planning/PHASE-174 - RUN
// process.md, A.7, 6): labels, GOTO, and continued lines work, and
// F$ENVIRONMENT("DEPTH") is 0. Verify is on in a subprocess and off in a
// detached process, as the probe's L05 and L01 showed. Its end is the
// CLI's logout. Any other input is read a line at a time, as before.
func (cli *subprocessCLI) runLoginFile() {
	c := cli.c
	sh := cli.shell

	sh.dclSymbols.globals()["$RESTART"] = dclSymbol{name: "$RESTART", minLength: len("$RESTART"), value: "FALSE", global: true}

	if a := cli.authorized; a != nil {
		cli.startSession(a.Device, a.Directory, a.LGICMD, controlKeys{noY: true}, false)
	}

	file, ok := cli.env.LoginCommandFile()
	if !ok || !c.Running() || c.stopping {
		return
	}

	cli.loginFile = true
	c.Verify = cli.env.Process.Owner != 0

	sh.batchBase = 1
	exit, err := c.runProcedure(procedureCommand{file: file}, cli.dispatchGuarded)
	sh.batchBase = 0

	status := exit.status

	if err != nil {
		if !vmserrors.MessageInhibited(err) {
			c.Printf("%s", c.FailureText(err))
		}

		status = errorStatus(err)
	}

	c.setStatus(status, nil)
	cli.status = status
}

// batchFileName is a job's file as DCL opens it: its name without the
// node a job's file is named with ("_GOVAX$DUA1:[000000]BAT98OK.COM;1"
// is "DUA1:[000000]BAT98OK.COM;1").
func batchFileName(spec string) string {
	if i := strings.Index(spec, "$"); i > 0 && strings.HasPrefix(spec, "_") && !strings.ContainsAny(spec[:i], ":[<") {
		return spec[i+1:]
	}

	return spec
}

// errorStatus is the condition value an error stands for, SS$_ABORT for
// one that has none.
func errorStatus(err error) uint32 {
	if st := corevms.StartupStatus(err); st != 0 {
		return st
	}

	return ssAbort
}

// setRestartValue is SET RESTART_VALUE=value: in a batch job, the value
// its restart finds in BATCH$RESTART, kept by the queue manager
// (corevms's SetRestartValue); the run's own symbols are left as they are,
// as VMS 7.1 left them (BAT98X1's log: BATCH$RESTART still undefined).
// Elsewhere it does nothing. A value longer than 255 characters is DCL's
// TKNOVF, the DCL Dictionary's limit.
func (c *Interpreter) setRestartValue(value string) error {
	if len(value) > maxWriteItem {
		return vmserrors.NewSegment(vmserrors.CLI_TKNOVF, value[:maxWriteItem])
	}

	if c.RTL == nil {
		return nil
	}

	return c.RTL.SetRestartValue(value)
}
