package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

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

// hostScriptOptions are the script subcommand's options.
var hostScriptOptions struct {
	command, output string
	choice          caseChoice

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
	case hostScriptOptions.command == "":
		return errors.New("script: --command is required: the host program to run")
	case runtime.GOOS == "windows":
		return errors.New("script: --command needs a host with pseudo-terminals (macOS or Linux)")
	}

	// A host program is taken to be a real VMS (IF TARGET VMS) until
	// Phase 177's connections say how VMS is reached.
	r, err := loadScript(params[0], hostScriptOptions.output, termscript.TargetVMS, hostScriptOptions.choice, hostOut)
	if err != nil {
		return err
	}

	host, err := termscript.StartHost(exec.Command("/bin/sh", "-c", hostScriptOptions.command), scriptTerminalWidth, scriptTerminalRows)
	if err != nil {
		_ = r.captureFile.Close()

		return scriptFailure(errors.New("script: the command can't be started: " + err.Error()))
	}

	r.host = host

	// An interrupt or a termination stops the script, which hangs the
	// program up, rather than leaving it running without its terminal.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)

	defer signal.Stop(signals)

	go func() {
		select {
		case <-signals:
			r.cancel()
		case <-r.ctx.Done():
		}
	}()

	r.startWith(host)

	return r.finish()
}
