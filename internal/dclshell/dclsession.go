package dclshell

import (
	"fmt"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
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
// the interpreter's goroutine, with the process's Shell current.
func (cli *subprocessCLI) startInteractive() {
	c := cli.c
	in := cli.interactive

	for _, line := range cli.welcome() {
		c.Printf("%s\n", line)
	}

	c.Printf("%s", cli.env.Process.LastLogin.LastLoginText())

	cli.startSession(in.Device, in.Directory, in.LGICMD, controlKeys{})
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
// says, and the login procedures, SYLOGIN and then lgicmd or LOGIN.COM.
// Their failures are written, and the session goes on.
func (cli *subprocessCLI) startSession(device, directory, lgicmd string, control controlKeys) {
	c := cli.c
	sh := cli.shell

	if device != "" || directory != "" {
		if err := sh.setLoginDirectory(device, directory); err != nil {
			c.Printf("%%%s\n", err.Error())
		}
	}

	sh.control = control
	cli.c.noteSessionControlT()

	if err := c.RunLoginProcedures(lgicmd, c.DispatchConsole); err != nil {
		c.Printf("%%%s\n", err.Error())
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
