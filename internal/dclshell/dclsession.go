package dclshell

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/uaf"
)

// DCL at an interactive login (docs/planning/PHASE-144 - interactive
// processes.md, Decisions 3 and 4). The job controller (corevms's
// interactive.go) creates the session's process on its terminal, logged
// in, and starts its CLI with corevms.CLIStartup's Interactive set; the
// CLI then does what VMS 7.1's did at the probe's console
// (testdata/usr144/vax/terminal.log, testdata/uaf95/vax/terminal.log):
//
//   - it writes the welcome: SYS$WELCOME's text if the name is defined
//     (a value beginning with @ names a file whose lines are written,
//     unconfirmed), else a tab and govax's own line, "Welcome to GOVAX
//     1.1-1340 Emulating OpenVMS 7.1", which names govax's version
//     and no trademark (the author's choice);
//   - then the last logins' lines ("    Last interactive login on
//     Saturday,  5-DEC-2026 22:02"), none at a first login;
//   - it sets the home, SYS$LOGIN and its kin and the default directory,
//     leaves Ctrl/Y on and Ctrl/T off, and runs the login procedures,
//     as a batch job's DCL does (startSession, which the two share);
//   - and then reads commands from the terminal, through its driver's
//     line editor, with the session's recall buffer (subcli.go).

// welcomeName is the logical name whose value is the welcome text.
const welcomeName = "SYS$WELCOME"

// emulatedVersion is the VMS version govax emulates, as the welcome
// names it.
const emulatedVersion = "OpenVMS 7.1"

// startInteractive is an interactive login's CLI's start (see above), on
// the interpreter's goroutine, with the process's Shell current. Between
// the last logins' lines and the login procedures come the password's
// warnings, or the change of an expired one (loginpassword.go). It
// reports false when the login ended there: the process goes, with no
// logout report.
func (cli *subprocessCLI) startInteractive() bool {
	c := cli.c
	in := cli.interactive

	for _, line := range cli.welcome() {
		c.Printf("%s\n", line)
	}

	c.Printf("%s", cli.env.Process.LastLogin.LastLoginText())

	// Only the console lets an account with DISUSER log in, and only
	// SYSTEM (corevms's ConsoleLoginRecord): it is told so, so that the
	// system manager knows to clear the flag.
	if uaf.Flags(cli.env.Process.LastLogin.UAFFlags)&uaf.FlagDISUSER != 0 {
		c.Printf("%s\n", corevms.DisuserWarning())
	}

	if err := c.loginPassword(cli.env, cli.readLoginSecret); err != nil {
		if errors.Is(err, errLoginAbandoned) {
			cli.drain()

			return false
		}

		c.Printf("%s", c.FailureText(err))
	}

	cli.startSession(in.Device, in.Directory, in.LGICMD, controlKeys{}, false)

	return true
}

// readLoginSecret reads a password at the session's terminal for the
// login (loginpassword.go): unechoed, recalling nothing, its row ended.
// Unlike DCL's other reads, a Ctrl/Y ends it (secretInterrupted): DCL
// takes the key (sessionAttention), the read is dropped, the driver ends
// the row, and the login writes VMS's "*INTERRUPT*" itself.
func (cli *subprocessCLI) readLoginSecret(prompt string) (string, secretRead) {
	cli.drain()

	cli.interrupted, cli.loginRead = false, true
	defer func() { cli.loginRead = false }()

	env := cli.env
	opts := corevms.TerminalReadOptions{NoEcho: true, PlainPrompt: true}

	for {
		line, ok, err := env.ReadCommandLineWith(prompt, maxTerminalLine, opts)

		switch {
		case err == nil && ok:
			cli.c.Printf("\n")

			return line, secretLine
		case err == nil && cli.hungUp():
			return "", secretGone
		case err == nil:
			cli.c.Printf("\n")

			return "", secretEnd
		case !errors.Is(err, corevms.ErrWait):
			return "", secretGone
		}

		// The read waits for its line, or for a Ctrl/Y, which leaves the
		// read where it is: it is dropped.
		env.ClearPendingWait()

		over := func() bool { return env.TerminalReadReady() || cli.interrupted || cli.hungUp() }
		for !over() {
			cli.handBack(cliYield{kind: yieldTimer, over: over})
		}

		if cli.interrupted {
			cli.interrupted = false

			return "", secretInterrupted
		}
	}
}

// drain sends what the CLI has written to its terminal, the process
// waiting while the terminal can't take it yet.
func (cli *subprocessCLI) drain() {
	for {
		err := cli.flush()
		if err == nil {
			return
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}
}

// welcome is the welcome's lines (see above).
func (cli *subprocessCLI) welcome() []string {
	sh := cli.shell

	if e, err := sh.Logicals.Translate(lnm.FileDevName, welcomeName, lnm.User, 0); err == nil && len(e.Equivalences) > 0 {
		text := e.Equivalences[0].Value

		if len(text) > 1 && text[0] == '@' {
			if lines, ok := cli.textFile(text[1:]); ok {
				return lines
			}
		}

		return []string{text}
	}

	version := "GOVAX"
	if dclcmd.BuildVersion != "" {
		version += " " + dclcmd.BuildVersion
	}

	return []string{fmt.Sprintf("\tWelcome to %s Emulating %s", version, emulatedVersion)}
}

// startSession is a login's DCL's first steps, a batch job's and an
// interactive session's: the account's home (device and directory) made
// SYS$LOGIN and the default directory, the interrupt keys as control
// says, and the login procedures, SYLOGIN and then lgicmd or LOGIN.COM,
// run with verification on if verify says so (a batch job's) and off
// otherwise. Their failures are written, and the session goes on.
func (cli *subprocessCLI) startSession(device, directory, lgicmd string, control controlKeys, verify bool) {
	c := cli.c
	sh := cli.shell

	if device != "" || directory != "" {
		if err := sh.setLoginDirectory(device, directory); err != nil {
			c.Printf("%s", c.FailureText(err))
		}
	}

	sh.control = control
	cli.c.noteSessionControlT()

	c.Verify, c.verifyImage = verify, verify

	if err := c.RunLoginProcedures(lgicmd, cli.dispatchGuarded); err != nil {
		c.Printf("%s", c.FailureText(err))
	}
}

// textFile is the lines of the text file name, read as the session's
// process, and whether it could be read.
func (cli *subprocessCLI) textFile(name string) ([]string, bool) {
	session := cli.env.Session
	if session == nil {
		return nil, false
	}

	loc, err := session.Locate(name, false)
	if err != nil {
		return nil, false
	}

	records, _, err := session.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		return nil, false
	}

	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = string(r)
	}

	return lines, true
}
