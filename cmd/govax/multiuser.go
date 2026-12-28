package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/consoledialog"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmserrors"
)

// A multiuser system (docs/planning/PHASE-145 - the system loop.md).
//
// govax --multiuser boots as govax always does, then runs as a system
// rather than a console: process 1 becomes the job controller,
// JOB_CONTROL; the operator's session is an interactive process on
// OPA0:, the host terminal (consoleplan.go says who is logged in there
// at boot); and the main goroutine runs the system loop (RunSystem),
// which steps the machine while any process is computable and otherwise
// waits. Users log in where --ssh and --web say (listener.go,
// weblistener.go), or the profile's vax.multiuser.ssh and
// vax.multiuser.web; with neither, the system has the console alone
// (docs/planning/PHASE-187 - starting a multiuser system.md).

// The configuration keys of a multiuser system (Decision 5). The host
// key is the SSH listener's (listener.go).
const (
	maxUsersKey = "vax.multiuser.maxusers"
	hostKeyKey  = "vax.multiuser.hostkey"
	idleKey     = "vax.multiuser.idle"

	// The limits on logins not yet made, both listeners', and the
	// break-in limit of an account from every address (loginlimits.go;
	// docs/SECURITY.md, findings S1-8 and S1-9).
	pendingKey         = "vax.multiuser.pending"
	pendingAddressKey  = "vax.multiuser.pending.address"
	graceKey           = "vax.multiuser.grace"
	accountFailuresKey = "vax.multiuser.account.failures"

	// The keys that start a multiuser system and say where its users log
	// in (Phase 187): vax.multiuser.default true makes the profile's
	// system a multiuser one with no --multiuser, vax.multiuser.ssh and
	// vax.multiuser.web are the listeners' [address:]port when --ssh and
	// --web don't give one, and vax.multiuser.headless gives the console
	// no session. With all four, "govax --profile server" is a headless
	// server with no options. multiuserFromConfig reads them.
	defaultKey  = "vax.multiuser.default"
	sshKey      = "vax.multiuser.ssh"
	webKey      = "vax.multiuser.web"
	headlessKey = "vax.multiuser.headless"
)

// defaultMaxUsers is vax.multiuser.maxusers's default: the users besides
// the console.
const defaultMaxUsers = 8

// maxMaxUsers is the most users vax.multiuser.maxusers allows: 22
// terminal controllers of eight units, TTA to TTV, so that each unit's
// controller letter is a letter and TTW stays the browsers'
// (docs/planning/PHASE-179 - web terminal plan and server.md, Decision
// 6). It was 254, whose units past 208 had letters beyond Z.
const maxMaxUsers = 176

// multiuserConsoleDevice is a multiuser system's console terminal.
const multiuserConsoleDevice = "OPA0"

// multiuserOptions is what the command line and the profile's keys say of
// a multiuser system: whether govax is one, where its users log in, and
// whether its console has a session.
type multiuserOptions struct {
	set   bool // a multiuser system
	given bool // --multiuser was on the command line, true or false

	// fromConfig is true when vax.multiuser.default, not --multiuser,
	// made the system a multiuser one, so that a refusal can name the
	// key.
	fromConfig bool

	// The SSH listener (listener.go): --ssh's address and port, or
	// vax.multiuser.ssh's. port is 0 for none, host "" for the
	// loopback. sshGiven is true when --ssh was on the command line,
	// 0 included, which the key then doesn't replace.
	sshGiven bool
	host     string
	port     int

	// The web listener (weblistener.go), as the SSH listener's are.
	webGiven bool
	webHost  string
	webPort  int

	headless      bool // no console session (headless.go)
	headlessGiven bool // --headless was on the command line, true or false

	// headlessInferred is true when the console has no terminal, which
	// makes the system a headless one with no --headless
	// (consoleplan.go).
	headlessInferred bool

	// verbose is --verbose: the web listener's refusals and events told
	// to the operator (webreport.go).
	verbose bool
}

// listening reports whether m's system has a listener, SSH's or the
// web's: users other than the console's can log in.
func (m multiuserOptions) listening() bool {
	return m.port != 0 || m.webPort != 0
}

// multiuser is the run's multiuserOptions.
var multiuser multiuserOptions

// headlessOption is --headless's entry in the grammar.
var headlessOption = cli.Option{
	LongName:    "headless",
	Description: "With --multiuser, give the console no terminal even when govax is started at one (a system started with nohup has none anyway)",
	OptionType:  cli.BooleanType,
	Action: func(c *cli.Context) error {
		multiuser.headless = c.Boolean("headless")
		multiuser.headlessGiven = true

		return nil
	},
}

// verboseOption is --verbose's entry in the grammar: a command-line
// option alone, with no configuration key, so that it is never left on
// by accident (docs/planning/PHASE-185 - console logins.md, D.16). It
// has no short form: -v is the options library's --version.
var verboseOption = cli.Option{
	LongName:    "verbose",
	Description: "With --web, tell the operator of every request the web listener refuses and of its connections, logins, and their ends",
	OptionType:  cli.BooleanType,
	Action: func(c *cli.Context) error {
		multiuser.verbose = c.Boolean("verbose")

		return nil
	},
}

// multiuserOption is --multiuser's entry in the grammar: a switch, with
// no value (Phase 187). --multiuser=false runs single-user govax in a
// profile whose vax.multiuser.default is true.
var multiuserOption = cli.Option{
	LongName:    "multiuser",
	Description: "Run a multiuser system, the console the operator's session; --ssh and --web say where users log in",
	OptionType:  cli.BooleanType,
	Action: func(c *cli.Context) error {
		multiuser.set = c.Boolean("multiuser")
		multiuser.given = true

		return nil
	},
}

// sshOption is --ssh's entry in the grammar: where a multiuser system's
// users log in by SSH. Port 0 is no SSH listener, whatever
// vax.multiuser.ssh says.
var sshOption = cli.Option{
	LongName:             "ssh",
	Description:          "With --multiuser, let users log in by SSH at [address:]port (0 for none)",
	ParameterDescription: "[address:]port",
	OptionType:           cli.StringType,
	Action: func(c *cli.Context) error {
		text, _ := c.String("ssh")

		host, port, err := parseListenAddress(text)
		if err != nil {
			return noteOptionError(fmt.Errorf("--ssh %s: %w", text, err))
		}

		multiuser.sshGiven, multiuser.host, multiuser.port = true, host, port

		return nil
	},
}

// parseListenAddress parses a listener's [address:]port, --ssh's and
// --web's and their keys': a port, from 0 to 65535, alone or after an
// address and a colon ("127.0.0.1:2222", "[::1]:2222",
// "vax.local:2222"). The address is "" when only a port is given.
func parseListenAddress(text string) (host string, port int, err error) {
	text = strings.TrimSpace(text)
	portText := text

	if strings.Contains(text, ":") {
		if host, portText, err = net.SplitHostPort(text); err != nil {
			return "", 0, errors.New("not [address:]port")
		}

		if err := checkHost(host); err != nil {
			return "", 0, err
		}
	}

	port, err = strconv.Atoi(portText)
	if err != nil || port < 0 || port > 65535 {
		return "", 0, errors.New("the port must be a number from 0 to 65535")
	}

	return host, port, nil
}

// checkHost reports whether host is an address to listen on: an IP
// address, or a host name (letters, digits, hyphens, and dots, each part
// 1 to 63 characters).
func checkHost(host string) error {
	if net.ParseIP(host) != nil {
		return nil
	}

	bad := errors.New("the address must be an IP address or a host name")

	if host == "" || len(host) > 253 {
		return bad
	}

	for part := range strings.SplitSeq(host, ".") {
		if part == "" || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return bad
		}

		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return bad
			}
		}
	}

	return nil
}

// multiuserConfig is what the profile says of a multiuser system: the
// values of vax.multiuser.default, vax.multiuser.ssh and
// vax.multiuser.web ("" when not set), and vax.multiuser.headless.
type multiuserConfig struct {
	multiuser bool
	ssh, web  string
	headless  bool
}

// profileMultiuserConfig reads the profile's multiuserConfig.
func profileMultiuserConfig() multiuserConfig {
	return multiuserConfig{
		multiuser: settings.GetBool(defaultKey),
		ssh:       settings.Get(sshKey),
		web:       settings.Get(webKey),
		headless:  settings.GetBool(headlessKey),
	}
}

// multiuserFromConfig returns m, what the command line gave, with the
// profile's defaults, cfg, applied (Phase 187). What the command line
// gives wins:
//
//   - With no --multiuser, vax.multiuser.default true makes the system a
//     multiuser one; --multiuser=false keeps it single-user govax.
//   - In a multiuser system, with no --ssh, vax.multiuser.ssh gives the
//     SSH listener's [address:]port, and with no --web,
//     vax.multiuser.web the web listener's. --ssh 0 and --web 0 are
//     no listener, whatever the keys say. In single-user govax the keys
//     mean nothing.
//   - With no --headless, vax.multiuser.headless true makes a multiuser
//     system headless, unless it has no listener: a headless system
//     with none would have no users, and "--multiuser --ssh 0 --web 0"
//     is how an operator reaches a server profile's system at its
//     console.
//
// So a profile with vax.multiuser.default, a listener's key, and
// vax.multiuser.headless runs a headless server with no options at all.
//
// The keys are only defaults for govax started as a system: with a
// command or a subcommand, a script, or a run limit (oneShot), the
// command line has asked for a single run, and m is returned unchanged.
func multiuserFromConfig(m multiuserOptions, cfg multiuserConfig, oneShot bool) (multiuserOptions, error) {
	if oneShot {
		return m, nil
	}

	if !m.given && cfg.multiuser {
		m.set, m.fromConfig = true, true
	}

	if !m.set {
		return m, nil
	}

	if value := strings.TrimSpace(cfg.ssh); value != "" && !m.sshGiven {
		host, port, err := parseListenAddress(value)
		if err != nil {
			return m, fmt.Errorf("%s is %q: %w", sshKey, value, err)
		}

		m.host, m.port = host, port
	}

	if value := strings.TrimSpace(cfg.web); value != "" && !m.webGiven {
		host, port, err := parseListenAddress(value)
		if err != nil {
			return m, fmt.Errorf("%s is %q: %w", webKey, value, err)
		}

		m.webHost, m.webPort = host, port
	}

	if cfg.headless && m.listening() && !m.headlessGiven {
		m.headless = true
	}

	return m, nil
}

// listenKey is a validator for vax.multiuser.ssh and vax.multiuser.web:
// [address:]port, as parseListenAddress takes it.
func listenKey(value string) error {
	if _, _, err := parseListenAddress(value); err != nil {
		return errors.New("must be [address:]port, the port from 0 to 65535")
	}

	return nil
}

// multiuserKeys are the multiuser system's configuration keys, for
// configKeys.
func multiuserKeys() []settings.Key {
	return []settings.Key{
		{Name: defaultKey, Kind: settings.Bool},
		{Name: sshKey, Validate: listenKey},
		{Name: webKey, Validate: listenKey},
		{Name: headlessKey, Kind: settings.Bool},
		{Name: maxUsersKey, Kind: settings.Int, Validate: func(value string) error {
			if n, err := strconv.Atoi(strings.TrimSpace(value)); err != nil || n < 1 || n > maxMaxUsers {
				return fmt.Errorf("must be a number from 1 to %d", maxMaxUsers)
			}

			return nil
		}},
		{Name: hostKeyKey},
		// A remote job may use the host (docs/planning/PHASE-186 - host
		// lockdown.md): internal/machine reads it into the System.
		{Name: corevms.MultiuserHostSetting, Kind: settings.Bool},
		// No account that holds a privilege that controls the system
		// logs in remotely (docs/SECURITY.md, S6-2): internal/machine
		// reads it into the System.
		{Name: corevms.MultiuserUnprivilegedSetting, Kind: settings.Bool},
		{Name: idleKey, Kind: settings.Int, Validate: func(value string) error {
			if n, err := strconv.Atoi(strings.TrimSpace(value)); err != nil || n < 0 {
				return errors.New("must be a whole number of minutes, 0 for none")
			}

			return nil
		}},
		{Name: pendingKey, Kind: settings.Int, Validate: rangeValidator(1, maxPending)},
		{Name: pendingAddressKey, Kind: settings.Int, Validate: rangeValidator(1, maxPending)},
		{Name: graceKey, Kind: settings.Int, Validate: rangeValidator(minGrace, maxGrace)},
		{Name: accountFailuresKey, Kind: settings.Int, Validate: rangeValidator(0, maxAccountFailures)},
	}
}

// idleLimit is vax.multiuser.idle as a duration: 0, the default, for no
// idle timeout.
func idleLimit() time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(settings.Get(idleKey))); err == nil && n > 0 {
		return time.Duration(n) * time.Minute
	}

	return 0
}

// maxUsers is vax.multiuser.maxusers, or its default.
func maxUsers() int {
	if n, err := strconv.Atoi(strings.TrimSpace(settings.Get(maxUsersKey))); err == nil && n >= 1 && n <= maxMaxUsers {
		return n
	}

	return defaultMaxUsers
}

// checkMultiuser checks m, the run's multiuser system once the profile's
// keys are applied, against the rest of the command line (Decision 5;
// Phase 187). --ssh, --web, --headless, and --verbose are for a
// multiuser system. A multiuser system can't have a run limit or a
// one-shot command (a subcommand's included). --headless needs a
// listener, and so does a system whose console has no terminal, which
// runs headless (consoleplan.go). --verbose needs the web listener.
func checkMultiuser(m multiuserOptions, instructionLimit int, timeLimit time.Duration, args []string) error {
	if !m.set {
		for _, option := range []struct {
			name  string
			given bool
		}{{"--ssh", m.sshGiven}, {"--web", m.webGiven}, {"--headless", m.headless}, {"--verbose", m.verbose}} {
			if option.given {
				return fmt.Errorf("%s is for a multiuser system: give --multiuser too", option.name)
			}
		}

		return nil
	}

	switch {
	case instructionLimit != 0:
		return errors.New("--multiuser can't be used with --instruction-limit")
	case timeLimit != 0:
		return errors.New("--multiuser can't be used with --time-limit")
	case len(args) > 0:
		return errors.New("--multiuser can't be used with a command or a subcommand")
	case m.verbose && m.webPort == 0:
		return errors.New("--verbose is for the web listener: give --web a port")
	case m.headlessInferred && !m.listening():
		return errors.New("a multiuser system with no listener would have no users: the console has no terminal " +
			"(govax isn't in the foreground at one) - give --ssh or --web a port")
	case m.headless && !m.listening():
		return errors.New("--headless needs a listener: give --ssh or --web a port")
	}

	return nil
}

// setConsoleRecall gives env, a session at the console logged in to
// account, its recall histories. The operator's commands are kept
// between runs, as single-user's are (docs/planning/PHASE-152 - one
// footing.md, D.3): the same files, chosen at the first prompt, once the
// session's DCL has defined its SYS$LOGIN. Since anyone may log in at
// the console, the profile's host files (the fallback, and SYSTEM's
// seed) serve only SYSTEM and hostAccount, the account govax was started
// for (--user's, or ""): any other account's recall is its own volume
// files with vax.console.history, else kept in memory, as an SSH user's
// is, so that one user's commands are never recalled by the next
// (docs/planning/PHASE-185 - console logins.md, D.13). The machine's.
func setConsoleRecall(c *console.Console, env *corevms.Environment, account, hostAccount string) {
	host := ""
	if hostHistoryFor(account, hostAccount) {
		host = historyFilePath()
	}

	history := &lazyHistory{make: func() historyStore {
		return historyStoreFor(env.Session, account, host, settings.GetBool("vax.console.history"))
	}}
	c.SetSessionRecall(env, historyRecall{newModeHistories(history)})
}

// hostHistoryFor reports whether account, logged in at the console, has
// the profile's host history files (setConsoleRecall): SYSTEM, and the
// account govax was started for.
func hostHistoryFor(account, hostAccount string) bool {
	account = strings.TrimSpace(account)

	return corevms.IsSystemAccount(account) ||
		hostAccount != "" && strings.EqualFold(account, strings.TrimSpace(hostAccount))
}

// consoleLoginDialog makes the console's login dialog on line
// (internal/consoledialog): the system's announcement and retry limits,
// each try checked through checker as the console's terminal source, a
// login posted to the machine, which starts the session on OPA0: with
// its recall, and the host terminal's end the system's shutdown.
func consoleLoginDialog(c *console.Console, sys *corevms.System, line *hostKeyLine, checker *breakin.Checker, systemHome, hostAccount string) *consoledialog.Dialog {
	return consoledialog.New(line, consoledialog.Config{
		Announcement: sys.Announcement,
		RetryLimit:   int(sys.Sysgen.LGIRetryLim),
		RetryTimeout: time.Duration(sys.Sysgen.LGIRetryTmo) * time.Second,
		// The console's rules (docs/planning/PHASE-185 - console
		// logins.md, D.6 and D.7): SYSTEM is never refused under evasion
		// and may log in though disabled (the Checker's CheckConsole,
		// newChecker's ConsoleAuthenticate), and an account with no
		// password is asked for none.
		Check: func(username, password string) bool {
			return checker.CheckConsole(username, consoleSource(sys), password)
		},
		NeedsPassword: func(username string) bool {
			path := sys.AuthorizationFile()
			if path == "" {
				return true
			}

			f, err := uaf.Load(path)
			if err != nil {
				return true
			}

			return corevms.ConsoleNeedsPassword(f, username)
		},
		Login: func(username string) error {
			return sys.PostConsoleLogin(func() error {
				env, err := c.LoginAtConsole(line, username, systemHome)
				if err != nil {
					return err
				}

				setConsoleRecall(c, env, username, hostAccount)

				return nil
			})
		},
		ShutDown: sys.RequestShutdown,
	})
}

// consoleSource is the console as a break-in source's terminal, as VMS
// names a terminal source: "_OPA0:".
func consoleSource(sys *corevms.System) string {
	return "_" + sys.ConsoleDevice() + ":"
}

// sessionS0Pages is what each session takes of the S0 pool beyond its
// process's structures: its CLI's page.
const sessionS0Pages = 1

// checkCapacity is the multiuser system's check that its users fit
// (Decision 5): after STARTUP.COM, the S0 pool's free pages must hold a
// session for each of vax.multiuser.maxusers and the console. Each takes
// what a process takes of the pool, as the pool's sizes make it, and its
// CLI's page. Subprocesses aren't counted; they meet NOSLOT as ever.
func checkCapacity(c *console.Console) error {
	if c.RTL == nil || c.RTL.S0Pool() == nil {
		return errors.New("the machine has no S0 pool to make processes from")
	}

	process := c.RTL.ProcessS0Pages()
	if process == 0 {
		return errors.New("the machine has no address space to make processes from")
	}

	return capacityError(c.RTL.S0Pool().FreePages(), process+sessionS0Pages, maxUsers())
}

// capacityError is checkCapacity's rule: free pages hold sessions of per
// pages each, and users and the console must fit; nil if they do.
func capacityError(free, per uint32, users int) error {
	fits := int(free / per)

	if users+1 > fits {
		return fmt.Errorf("%s is %d, but S0 has room for %d sessions of %d pages, the console among them: "+
			"lower it, or make room (USERS-GUIDE.md, \"Making room for users\")", maxUsersKey, users, fits, per)
	}

	return nil
}

// runMultiuser is run's part after boot for --multiuser (see this file's
// opening comment): the capacity check, process 1 made the job
// controller, the host terminal raw and given to the operator's session
// on OPA0:, and the system loop, until the system is to shut down (the
// operator's LOGOUT, the end of the console's input, SIGTERM or SIGHUP);
// then the shutdown (dclshell's ShutDown). An error is a system failure,
// govax's exit status 1.
func runMultiuser(c *console.Console, plan consolePlan, systemHome string) error {
	sys := c.RTL.System
	sys.SetTerminalUnits(maxUsers())
	sys.SetIdleLimit(idleLimit())

	if err := checkCapacity(c); err != nil {
		return err
	}

	if err := c.BecomeJobController(); err != nil {
		return err
	}

	// The defaults that an open system should change are told to the
	// operator (warnings.go).
	writeStartWarnings(os.Stdout)

	// The host files' modes, before anyone can log in (hostmodes.go).
	checkHostModes(os.Stdout,
		hostModePlaces(profileDirectoryOrNone(), hostRoot, multiuserHostFiles(c), multiuserHostTrees(c)...),
		repairPermissions)

	if multiuser.headless {
		return runHeadless(c)
	}

	// The listeners start before the terminal goes raw, so that their
	// lines are written as the host terminal writes any.
	// One break-in database for both listeners: a guesser gains nothing
	// by moving from one to the other.
	checker, err := newChecker(sys, nil, true)
	if err != nil {
		return err
	}

	var ls *listener

	if multiuser.port != 0 {
		if ls, err = startListener(sys, listenAddress(multiuser.host, multiuser.port), checker, os.Stdout, nil); err != nil {
			return err
		}
	}

	defer ls.close()

	// With --verbose, the web listener's refusals and events are told
	// to the operator (webreport.go).
	event, problem := webReports(sys, multiuser.verbose, os.Stdout)

	wl, err := startWebIfSet(sys, checker, os.Stdout, event, problem, webCertificateReports(sys, os.Stdout, nil))
	if err != nil {
		return err
	}

	defer wl.close()

	line, lend, restore, ok := hostKeyTerminal(int(os.Stdin.Fd()))
	if !ok {
		return errors.New("--multiuser needs a terminal: standard input isn't one")
	}

	defer restore()

	stopSignals := catchShutdownSignals(sys.RequestShutdown, func() {
		restore()
		os.Exit(1)
	})
	defer stopSignals()

	c.LendTerminal = lend

	// A console that is a terminal like the others (the key absent or
	// false; consoleplan.go) has VMS's login dialog between its sessions
	// (internal/consoledialog), which also shows what the console is
	// sent while no one is logged in there.
	var dialog *consoledialog.Dialog

	if !plan.classic {
		sys.ConsoleReturns = true
		dialog = consoleLoginDialog(c, sys, line, checker, systemHome, plan.account)
		sys.SetIdleConsole(dialog)
		line.released = dialog.Released
	}

	var operator *corevms.Environment

	if plan.account != "" {
		if operator, err = c.StartConsoleSession(line, plan.account, systemHome); err != nil {
			return err
		}

		setConsoleRecall(c, operator, plan.account, plan.account)
	}

	if dialog != nil {
		go dialog.Run(operator == nil)
	}

	// In Phase 184's console, the operator's process going some other
	// way (another user's STOP) leaves no one at the console: the system
	// shuts down then too. A console that is a terminal like the others
	// waits for the next login instead (docs/planning/PHASE-185 -
	// console logins.md, D.8).
	stop := func() bool {
		return sys.ShutdownRequested() || !sys.ConsoleReturns && operator != nil && operator.Deleted
	}
	if err := c.RunSystem(stop); err != nil {
		return fmt.Errorf("the system has failed: %w", err)
	}

	// No new users: the listener closes, and a login asked for and not
	// yet served is refused.
	ls.close()
	wl.close()
	sys.CloseLogins()

	// The shutdown deletes whoever is at the console last: the session
	// logged in at boot, or in a console that is a terminal like the
	// others, whoever is logged in there now, possibly no one.
	if sys.ConsoleReturns {
		operator = sys.ConsoleSession()
	}

	if err := c.ShutDown(operator); err != nil {
		return fmt.Errorf("the system has failed: %w", err)
	}

	ls.wait(2 * time.Second)
	wl.wait(2 * time.Second)

	// What the console was sent last goes out before the terminal is
	// given back as govax found it: the session's, which the shutdown
	// hung up, or the dialog's, with no one logged in.
	if dialog != nil {
		dialog.Stop()

		if !line.hung.Load() && sys.ConsoleSession() == nil {
			line.HangUp()
		}
	}

	line.awaitHangUp(time.Second)

	// In Phase 184's console, a console login abandoned at the change
	// of an expired password (docs/planning/PHASE-153 - password
	// expiration.md, Decision 3) ends govax with status 1, as a refused
	// login does. A console that is a terminal like the others waits for
	// the next login instead (D.7).
	if !sys.ConsoleReturns && operator != nil && operator.LoginUndone() {
		return vmserrors.InhibitMessage(errors.New("the console's login was abandoned"))
	}

	return nil
}
