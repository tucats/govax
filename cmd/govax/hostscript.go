package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/govax/internal/termscript"
)

// The script subcommand (docs/planning/PHASE-165 - terminal scripts.md,
// Decision 12): `govax script --command "vax vax.ini" FILE` runs a
// terminal script against a host program on a pseudo-terminal of the
// host's, not against govax, with the same notation, capture, and screen
// as --script. It is how a script runs against simh's VAX, so one script
// can be compared on VMS and on govax. govax itself doesn't boot.
//
// The program is run by the host's shell (/bin/sh -c), so the command can
// have arguments and quotes. WAIT INPUT can't be known on a
// pseudo-terminal: a script waits for text, for the screen, or for quiet.
// INTERACT lets the operator type at the program (to boot simh and log
// in, say) until Ctrl/\.
//
// Since Phase 177 a run reaches VMS by a connection (connection.go):
// --connection NAME, vax.script.connection, or the built-in "manual".
// One by TRANSPORT COMMAND runs its command on the pseudo-terminal, its
// CONNECT before the script and its DISCONNECT after; one by TRANSPORT
// GOVAX boots govax in this process, as --script does. --command is the
// ad-hoc connection it always was.

// hostScriptOptions are the script subcommand's options.
var hostScriptOptions struct {
	command, output, connection string
	choice                      caseChoice

	// --check and what it shows (scriptcheck.go), and --target, what IF
	// TARGET tests there.
	check, expand, procedures, library bool
	target                             string
}

// hostScriptGrammar is the script subcommand's own options.
var hostScriptGrammar = []cli.Option{
	{
		LongName:             "command",
		Description:          "The host command to run on a pseudo-terminal, by /bin/sh, for the script to type at",
		ParameterDescription: "command",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			hostScriptOptions.command, _ = c.String("command")

			return nil
		},
	},
	{
		LongName:             "connection",
		Description:          "The connection to reach VMS by: a name, looked for in the root's connections directory and govax's library, or a file",
		ParameterDescription: "name",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			hostScriptOptions.connection, _ = c.String("connection")

			return nil
		},
	},
	{
		LongName:             "output",
		Description:          "The capture (default the script's name with the type .out)",
		ParameterDescription: "file",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			hostScriptOptions.output, _ = c.String("output")

			return nil
		},
	},
	{
		LongName:             "case",
		Description:          "Run only these cases: ids and ranges, such as R01,R07,P01-P03",
		ParameterDescription: "cases",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			hostScriptOptions.choice.cases, _ = c.String("case")

			return nil
		},
	},
	{
		LongName:             "from",
		Description:          "Run the script's cases from this one on",
		ParameterDescription: "case",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			hostScriptOptions.choice.from, _ = c.String("from")

			return nil
		},
	},
	{
		LongName:             "rerun",
		Description:          "Run the cases this earlier capture doesn't record as passed",
		ParameterDescription: "capture",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			hostScriptOptions.choice.rerun, _ = c.String("rerun")

			return nil
		},
	},
	{
		LongName:    "check",
		Description: "Check the script without running it: its syntax, and what may go wrong",
		OptionType:  cli.BooleanType,
		Action: func(*cli.Context) error {
			hostScriptOptions.check = true

			return nil
		},
	},
	{
		LongName:    "expand",
		Description: "With --check, show every statement the script can run, procedures and loops expanded",
		OptionType:  cli.BooleanType,
		Action: func(*cli.Context) error {
			hostScriptOptions.expand = true

			return nil
		},
	},
	{
		LongName:    "procedures",
		Description: "With --check, list the procedures the script can call",
		OptionType:  cli.BooleanType,
		Action: func(*cli.Context) error {
			hostScriptOptions.procedures = true

			return nil
		},
	},
	{
		LongName:    "library",
		Description: "With --check, list govax's built-in script library, or show one of its files",
		OptionType:  cli.BooleanType,
		Action: func(*cli.Context) error {
			hostScriptOptions.library = true

			return nil
		},
	},
	{
		LongName:             "target",
		Description:          "With --check, what IF TARGET tests: GOVAX or VMS (the default)",
		ParameterDescription: "target",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			hostScriptOptions.target, _ = c.String("target")

			return nil
		},
	},
}

// hostScriptCmd is the script subcommand's action.
func hostScriptCmd(c *cli.Context) error {
	return runHostScript(c.FindGlobal().Parameters, os.Stdout)
}

// runHostScript runs the script named in params against
// hostScriptOptions.command, reporting to hostOut (standard output, or a
// test's writer). It returns nil when nothing failed, and an error whose
// message has been shown, for exit status 1.
func runHostScript(params []string, hostOut io.Writer) error {
	switch {
	case hostScriptOptions.library && !hostScriptOptions.check:
		return errors.New("script: --library is for --check")
	case hostScriptOptions.library:
		return checkLibrary(params, hostOut)
	case len(params) != 1:
		return errors.New("script: expected one script file")
	case hostScriptOptions.check:
		return checkScript(params[0], hostOut)
	case hostScriptOptions.expand || hostScriptOptions.procedures || hostScriptOptions.target != "":
		return errors.New("script: --expand, --procedures, and --target are for --check")
	case hostScriptOptions.command != "" && hostScriptOptions.connection != "":
		return errors.New("script: --command is a connection of its own, and can't be given with --connection")
	}

	// --command: a host program, taken to be a real VMS (IF TARGET VMS),
	// with no CONNECT or DISCONNECT.
	command := hostScriptOptions.command
	target := termscript.TargetVMS

	var cf *termscript.ConnectionFile

	if command == "" {
		var (
			conn *termscript.Connection
			err  error
		)

		if cf, conn, err = loadConnection(connectionName(hostScriptOptions.connection)); err != nil {
			return err
		}

		if conn.Transport == termscript.TransportBrowser {
			return errBrowserTransport("script", conn)
		}

		// govax itself: the console boots in this process with the
		// script at its terminal, as --script runs one.
		if conn.Transport == termscript.TransportGovax {
			return runGovaxConnection(params[0], cf, hostOut)
		}

		command, target = conn.Command, "" // the connection's target
	}

	if runtime.GOOS == "windows" {
		return errors.New("script: a host program needs a host with pseudo-terminals (macOS or Linux)")
	}

	r, err := loadScript(params[0], hostScriptOptions.output, target, hostScriptOptions.choice, cf, hostOut)
	if err != nil {
		return err
	}

	host, err := termscript.StartHost(exec.Command("/bin/sh", "-c", command), scriptTerminalWidth, scriptTerminalRows)
	if err != nil {
		_ = r.captureFile.Close()

		return scriptFailure(errors.New("script: the command can't be started: " + err.Error()))
	}

	r.host = host

	defer r.catchStops()()

	r.startWith(host)

	return r.finish()
}

// runGovaxConnection runs the script through a connection by TRANSPORT
// GOVAX: --script's run, the connection loaded with the script, the
// subcommand's capture and cases its, its messages to hostOut.
func runGovaxConnection(name string, cf *termscript.ConnectionFile, hostOut io.Writer) error {
	saved := scriptOptions

	defer func() { scriptOptions = saved }()

	scriptOptions.file, scriptOptions.output = name, hostScriptOptions.output
	scriptOptions.choice, scriptOptions.connection = hostScriptOptions.choice, cf

	return run(loadConfigPaths(paths), instructionLimit, timeLimit, hostOut, nil, nil)
}

// catchStops makes an interrupt, a termination, or a hang-up the
// operator's stop while a host program runs, and returns the function
// that stops catching them. The first ends the script, and its CLEANUP
// and the connection's DISCONNECT run, which leave the program as it
// should be left (a simh VAX shut down, its disks closed); a second
// stops them too and hangs the program up. A second that comes within
// sameSignal of the first is the same one delivered twice, as a wrapper
// that forwards a signal to its process group delivers it.
func (r *scriptRun) catchStops() func() {
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		var first time.Time

		for {
			select {
			case <-signals:
				switch {
				case first.IsZero():
					first = time.Now()

					r.stop()
				case time.Since(first) >= sameSignal:
					r.stop()
				}
			case <-r.abort.Done():
				return
			}
		}
	}()

	return func() { signal.Stop(signals) }
}
