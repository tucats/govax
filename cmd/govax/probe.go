package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// The probe subcommand (docs/planning/PHASE-178 - running probes.md,
// Decisions 1, 5, and 9): `govax probe DIR` runs a probe, a directory
// holding a NAME.probe file, the scripts it names, and the files it sends
// to VMS, through the run's connection (connection.go: --connection,
// vax.script.connection, or the built-in "manual").
//
// `govax probe --check DIR` loads the probe file with its scripts and the
// connection, as a run would, and runs nothing: an error in the probe
// file is PROBESYNTAX, one in a script SCRIPTSYNTAX, and the status is 1.
// Otherwise each script's warnings are shown as SCRIPTWARN, then
// PROBECHECKED, and the status is 0. --expand shows every statement the
// run can type, the connection's CONNECT first and its DISCONNECT last,
// each script's labelled with its file's name.
//
// Several probes may be named; each is loaded before any runs, so that a
// mistake in the last stops the run before the first starts. The run
// itself is proberun.go's.

// probeOptions are the probe subcommand's options.
var probeOptions struct {
	connection    string
	check, expand bool

	// keep is --keep-connected: every probe in one session, sharing one
	// exchange; cases and from are --case and --from, a run of one
	// probe's choice of its cases.
	keep        bool
	cases, from string

	// output is --output: the capture of a run of one probe, in place of
	// its CAPTURE's, so that a run keeps an earlier run's capture.
	output string
}

// probeGrammar is the probe subcommand's own options.
var probeGrammar = []cli.Option{
	{
		LongName:             "connection",
		Description:          "The connection to reach VMS by: a name, looked for in the root's connections directory and govax's library, or a file",
		ParameterDescription: "name",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			probeOptions.connection, _ = c.String("connection")

			return nil
		},
	},
	{
		LongName:    "keep-connected",
		Description: "Run every probe in one session, connecting once, their files in one exchange",
		OptionType:  cli.BooleanType,
		Action: func(*cli.Context) error {
			probeOptions.keep = true

			return nil
		},
	},
	{
		LongName:             "case",
		Description:          "Run only these cases of the probe's scripts: ids and ranges, such as R01,R07,P01-P03",
		ParameterDescription: "cases",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			probeOptions.cases, _ = c.String("case")

			return nil
		},
	},
	{
		LongName:             "from",
		Description:          "Run the probe's cases from this one on",
		ParameterDescription: "case",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			probeOptions.from, _ = c.String("from")

			return nil
		},
	},
	{
		LongName:             "output",
		Description:          "The capture, in place of the probe's CAPTURE (vax/NAME.capture), for a run of one probe",
		ParameterDescription: "file",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			probeOptions.output, _ = c.String("output")

			return nil
		},
	},
	{
		LongName:    "check",
		Description: "Check each probe without running it: its file, its scripts, and the connection",
		OptionType:  cli.BooleanType,
		Action: func(*cli.Context) error {
			probeOptions.check = true

			return nil
		},
	},
	{
		LongName:    "expand",
		Description: "With --check, show every statement each probe's run can type",
		OptionType:  cli.BooleanType,
		Action: func(*cli.Context) error {
			probeOptions.expand = true

			return nil
		},
	},
}

// probeCmd is the probe subcommand's action.
func probeCmd(c *cli.Context) error {
	nameHostProcess("probe")

	return runProbes(c.FindGlobal().Parameters, os.Stdout)
}

// runProbes runs (or, with --check, checks) the probes named in params,
// reporting to hostOut. It returns nil when nothing failed, and an error
// whose message has been shown, for exit status 1.
func runProbes(params []string, hostOut io.Writer) error {
	switch {
	case len(params) == 0:
		return errors.New("probe: expected a probe's directory or file")
	case probeOptions.expand && !probeOptions.check:
		return errors.New("probe: --expand is for --check")
	case (probeOptions.cases != "" || probeOptions.from != "") && len(params) > 1:
		return errors.New("probe: --case and --from choose one probe's cases: name one probe")
	case probeOptions.output != "" && len(params) > 1:
		return errors.New("probe: --output names one probe's capture: name one probe")
	case probeOptions.output != "" && probeOptions.check:
		return errors.New("probe: --output is for a run, not --check")
	}

	cf, conn, err := loadConnection(connectionName(probeOptions.connection))
	if err != nil {
		return err
	}

	if conn.Transport == termscript.TransportBrowser && !probeOptions.check {
		return errBrowserTransport("probe", conn)
	}

	probes := make([]*termscript.LoadedProbe, 0, len(params))

	for _, param := range params {
		lp, err := loadProbe(param, cf, conn)
		if err != nil {
			return err
		}

		// Two probes of one name would share a directory on VMS and an
		// exchange volume.
		for _, other := range probes {
			if strings.EqualFold(other.Probe.Name, lp.Probe.Name) {
				return scriptFailure(fmt.Errorf("the probe %s is named twice in the run", strings.ToUpper(lp.Probe.Name)))
			}
		}

		probes = append(probes, lp)
	}

	if !probeOptions.check {
		return runLoadedProbes(probes, conn, hostOut)
	}

	for _, lp := range probes {
		checkProbe(lp, hostOut)
	}

	return nil
}

// findProbeFile is the probe file a parameter names: the file itself, if
// it is one, or the one *.probe file in a directory.
func findProbeFile(param string) (string, error) {
	info, err := os.Stat(param)
	if err != nil {
		return "", fmt.Errorf("the probe %s isn't there", rms.QuoteHost(param))
	}

	if !info.IsDir() {
		return param, nil
	}

	found, _ := filepath.Glob(filepath.Join(param, "*"+termscript.ProbeSuffix))

	switch len(found) {
	case 0:
		return "", fmt.Errorf("the directory %s has no probe file, NAME%s", rms.QuoteHost(param), termscript.ProbeSuffix)
	case 1:
		return found[0], nil
	}

	names := make([]string, len(found))
	for i, f := range found {
		names[i] = filepath.Base(f)
	}

	return "", fmt.Errorf("the directory %s has more than one probe file (%s); name the one to run",
		rms.QuoteHost(param), strings.Join(names, ", "))
}

// loadProbe finds and loads one probe with the run's connection, conn
// being it loaded alone, its paths from the probe file's directory, its
// <$EXCHANGE> the exchange volume a run would build when the connection's
// exchange is a container (the probe's own, or with --keep-connected the
// run's). An error is shown, as PROBESYNTAX for one in
// the probe file, SCRIPTSYNTAX or SCRIPTREQ for one in a script or the
// connection.
func loadProbe(param string, cf *termscript.ConnectionFile, conn *termscript.Connection) (*termscript.LoadedProbe, error) {
	name, err := findProbeFile(param)
	if err != nil {
		return nil, scriptFailure(err)
	}

	volume := ""
	if conn.Exchange == termscript.ExchangeContainer {
		volume = probeVolume(probeBase(name), sharedExchangeRun(conn))
	}

	src, err := os.ReadFile(name)
	if err != nil {
		return nil, scriptFailure(fmt.Errorf("the probe file %s can't be read", rms.QuoteHost(name)))
	}

	lp, err := termscript.LoadProbe(termscript.ProbeFile{Name: name, Src: string(src)}, termscript.LoadOptions{
		Columns:    scriptTerminalWidth,
		Connection: cf,
		Console:    loginAccount(),
		Exchange:   volume,
		TapeDir:    filepath.Dir(exchangePath(sharedExchange)),
	})
	if err == nil {
		return lp, nil
	}

	var se *termscript.SyntaxError

	var re *termscript.RequirementError

	switch {
	case errors.As(err, &se) && se.Script == name:
		return nil, scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_PROBESYNTAX, vmserrors.Reason(se.Reason), se.Script, se.Line))
	case errors.As(err, &se):
		return nil, scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_SCRIPTSYNTAX, vmserrors.Reason(se.Reason), se.Script, se.Line))
	case errors.As(err, &re):
		return nil, scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_SCRIPTREQ, vmserrors.Reason(re.Reason), re.Script, re.Line))
	}

	return nil, scriptFailure(err)
}

// probeBase is a probe file's name without its directory or type, which
// names its exchange volume.
func probeBase(file string) string {
	return strings.TrimSuffix(filepath.Base(file), termscript.ProbeSuffix)
}

// checkProbe is --check for one loaded probe: --expand's statements, each
// script's warnings, and PROBECHECKED.
func checkProbe(lp *termscript.LoadedProbe, hostOut io.Writer) {
	name := lp.Probe.File

	if probeOptions.expand {
		writeExpansion(hostOut, probeExpansion(lp))
	}

	statements, warnings := 0, 0

	for _, sc := range lp.Scripts {
		statements += len(sc.Statements)

		for _, w := range sc.Warnings() {
			msg := vmserrors.Wrap(vmserrors.GOVAX_SCRIPTWARN, vmserrors.Reason(w.Reason), sc.Name, w.Label)
			fmt.Fprintln(hostOut, "%"+msg.Error())

			warnings++
		}
	}

	statements += len(lp.Mount) + len(lp.In) + len(lp.Out) + len(lp.Dismount)

	if c := lp.Connection; c != nil {
		statements += len(c.Connect) + len(c.Disconnect) + len(c.Halted)
	}

	fmt.Fprintln(hostOut, "%"+vmserrors.New(vmserrors.GOVAX_PROBECHECKED, name,
		counted(len(lp.Scripts), "script"), counted(statements, "statement"), counted(warnings, "warning")).Error())
}

// probeExpansion is every statement a probe's run can type, in order: the
// connection's CONNECT, the exchange's mount, probe in, each script's
// statements, labelled with its file's name ("exit175.script:12.3"),
// probe out, the exchange's dismount, and the connection's DISCONNECT
// and HALTED.
func probeExpansion(lp *termscript.LoadedProbe) []*termscript.Statement {
	var sts []*termscript.Statement

	if c := lp.Connection; c != nil {
		sts = append(sts, c.Connect...)
	}

	sts = append(sts, lp.Mount...)
	sts = append(sts, lp.In...)

	for _, sc := range lp.Scripts {
		file := filepath.Base(sc.Name)

		for _, st := range sc.Statements {
			shown := *st
			shown.Label = file + ":" + st.Label
			sts = append(sts, &shown)
		}
	}

	sts = append(sts, lp.Out...)
	sts = append(sts, lp.Dismount...)

	if c := lp.Connection; c != nil {
		sts = append(sts, c.Disconnect...)
		sts = append(sts, c.Halted...)
	}

	return sts
}

// exchangeDir is the directory of the root that holds a run's exchange
// volumes.
const exchangeDir = "exchange"

// exchangePath is the host path of the exchange volume a run of the
// probe named builds: NAME.dsk in the root's exchange directory.
func exchangePath(name string) string {
	root := rootOverride

	if root == "" {
		if dir, err := profileDirectory(); err == nil {
			root, _ = rootPath(settings.Get(rootKey), dir, settings.ProfileName)
		}
	}

	return filepath.Join(root, exchangeDir, strings.ToLower(name)+".dsk")
}
