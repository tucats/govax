// Package multitest runs a govax system with several users logged in at
// once, each at a terminal of their own, for tests
// (docs/planning/PHASE-144 - interactive processes.md, Decision 15).
//
// A System is a console booted as cmd/govax boots one, with the
// scheduler on and process 1 on the console terminal OPA0, so that the
// terminal units TTA0 and up are free for logins. Login gives a user a
// Line: a virtual terminal line (corevms.DrivenVirtualLine) on the
// lowest free unit, with govax's terminal driver, and a process logged
// in on it
// (corevms.System.StartInteractive), whose DCL reads what the Line types.
//
// A test gives each Line a script, the lines its user types, and calls
// Run, which runs the machine until every script is done and every
// process waits. Run types a Line's next line only when the terminal has
// a read waiting for it (corevms.Terminal.ReadArmed) and no process
// wants the CPU, so a script runs the same way every time, however the
// host schedules the test: a command's output is written before the next
// command is typed, as when a user waits for the prompt. Each Line keeps
// what its terminal wrote, its Transcript, for the test to compare.
//
// Tests that use a System change settings the whole process shares (the
// scheduler's), so they isolate themselves (testproc.Isolate).
package multitest

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmserrors"
)

// ConsoleDevice is the console terminal's device, process 1's.
const ConsoleDevice = "OPA0"

// SystemModeVariable, set in the environment, makes every System use the
// system loop (Options.System): the package's tests are run once more
// that way (TestSystemMode), so that each holds in both modes.
const SystemModeVariable = "GOVAX_MULTITEST_SYSTEM"

// Options are a System's own settings.
type Options struct {
	// WebUnits is the number of a browser's terminal units, TTW0 and on
	// (corevms.System.SetWebUnits), for logins LoginWeb makes; 0 for
	// none.
	WebUnits int

	// Limit is the number of terminal units
	// (corevms.System.SetTerminalUnits), as vax.multiuser.maxusers is,
	// the interactive limit one more; 0 for 8.
	Limit int

	// Accounts are added to the authorization file, after SYSTEM's.
	Accounts []corevms.UserAccount

	// Homes, when set, mounts a scratch volume on DUA1 (label MULTI) and
	// gives each of Accounts a home there, DUA1:[name], owned by the
	// account; SYSTEM's stays as it is.
	Homes bool

	// Local makes the logins local ones, as at a terminal of the
	// machine's own; by default they are remote, as an SSH login's.
	Local bool

	// Settings are configuration keys and their values, set for the
	// test (and restored after it) before the console boots.
	Settings map[string]string

	// ConsoleLogout lets the console session's LOGOUT shut a System down
	// (vax.console.logout.shutdown true, dclshell.LogoutShutdownSetting),
	// for the tests of that LOGOUT; without it, LOGOUT at the console is
	// refused, as by default in a multiuser govax.
	ConsoleLogout bool

	// ConsoleReturns makes the console a terminal like the others
	// (corevms.System.ConsoleReturns; docs/planning/PHASE-185 - console
	// logins.md): the console session's LOGOUT logs it out, and its line
	// is given back (corevms.DrivenVirtualLine.Release), to be logged in
	// at again (Line.LoginAgain). For a System in system mode.
	ConsoleReturns bool

	// ConsoleDialog makes the console as a multiuser govax's with the
	// key absent (docs/planning/PHASE-185 - console logins.md): no one
	// logged in at the start, a terminal like the others
	// (ConsoleReturns), and VMS's login dialog on its line between
	// sessions (internal/consoledialog), checked by the System's Checker
	// under the console's rules. System.Console types at it and runs
	// scripts there. For a System in system mode.
	ConsoleDialog bool

	// Budget is the most host time Run takes, for a script that never
	// ends; 0 for a minute.
	Budget time.Duration

	// Vault is the vault's configuration (docs/planning/PHASE-204 - tape
	// vault.md), as cmd/govax makes it from --vault and vax.vault.*: the
	// zero value is no vault.
	Vault corevms.VaultConfig

	// System boots as a multiuser govax does: process 1 becomes the
	// job controller, JOB_CONTROL, with no terminal
	// (console.BecomeJobController), and Run steps the machine with the
	// system loop (dclshell's RunSystem), process 1 parked, instead of
	// process 1 lending the CPU between its lines.
	System bool

	// DrivenConsole gives the console (process 1, in single-user's way)
	// a driven virtual line, as cmd/govax gives it the host terminal
	// (docs/planning/PHASE-152 - one footing.md): its reads and output go
	// through the terminal driver, and RunConsole reads its lines there.
	// What it writes goes to the line, not Out, once process 1 has its
	// terminal.
	DrivenConsole bool

	// SystemVolume boots from a system volume of its own, as
	// consoletest.NewSystem does: the volume made on DUA0, in a
	// temporary directory, and its STARTUP.COM run (with its
	// SYSTARTUP_VMS.COM), so that SYS$SYSTEM, SYS$EXAMPLES, SYS$SYLOGIN,
	// and the rest are there, and each login runs SYLOGIN.COM.
	SystemVolume bool

	// SystemVolumeFile, with SystemVolume, is the host file the system
	// volume is in, made if it isn't there; "" for one in a temporary
	// directory of the test's. Two Systems given one file, the first
	// shut down (its volume dismounted) before the second is made, are a
	// system booted twice, for what a system keeps across a boot.
	SystemVolumeFile string

	// BootFiles, with SystemVolume, are text files written on the
	// system volume before STARTUP.COM runs, one record a line, each
	// keyed by its directory and name on DUA0 (sysvol.SysMgr +
	// "SYSTARTUP_VMS.COM"). A SYSTARTUP_VMS.COM given here takes the
	// place of the one govax seeds: the site's own startup commands,
	// run last at boot as SYSTEM.
	BootFiles map[string][]string
}

// System is a booted console and its Lines.
type System struct {
	t testing.TB

	// C is the console, and D its dispatcher: the console's own commands
	// go through Dispatch.
	C *console.Console
	D *console.Dispatcher

	// Out is what the console terminal has been written.
	Out *bytes.Buffer

	lines  []*Line
	budget time.Duration
	system bool

	// consoleLine is the console's driven virtual line
	// (Options.DrivenConsole), nil for none.
	consoleLine *corevms.DrivenVirtualLine

	// console is the console with its login dialog (Options.ConsoleDialog),
	// nil for none; checker is the System's break-in Checker (Checker),
	// made when first asked for.
	console *Console
	checker *breakin.Checker

	// class is the logins' class: remote, as a virtual line's is, unless
	// Options.Local.
	class corevms.JobClass

	// FetchesMayBeMissing lets RunProbe's fetches miss a file the run
	// didn't make (exchange.ErrNotOnVolume), logged rather than an error
	// of the test: for an oracle whose probe makes a file with what govax
	// doesn't do yet.
	FetchesMayBeMissing bool
}

// New boots a System: settings applied, the console on OPA0 with the
// scheduler on, STARTUP.COM run, and opts' accounts added.
func New(t testing.TB, opts Options) *System {
	t.Helper()

	values := map[string]string{
		"vax.process.scheduler": "true",
		"vax.process.quantum":   "100000",
	}

	if opts.ConsoleLogout {
		values[dclshell.LogoutShutdownSetting] = "true"
	}

	for k, v := range opts.Settings {
		values[k] = v
	}

	for key, v := range values {
		old, had := settings.Get(key), settings.Exists(key)

		t.Cleanup(func() {
			if had {
				settings.Set(key, old)
			} else {
				_ = settings.Delete(key)
			}
		})

		settings.Set(key, v)
	}

	var out bytes.Buffer

	var (
		c        *console.Console
		termOut  *console.TerminalOutput
		consLine *corevms.DrivenVirtualLine
	)

	if opts.DrivenConsole {
		termOut = console.NewTerminalOutput(&out)
		consLine = corevms.NewDrivenVirtualLine("vt100", 80, 24)
		c = console.New(termOut)
		c.HostLine = consLine
		termOut.Bind(c)
	} else {
		c = console.New(&out)
	}

	c.Paths = respath.New(nil, bootdata.FS)
	c.Vault = opts.Vault

	if err := c.SetConsoleDevice(ConsoleDevice); err != nil {
		t.Fatal(err)
	}

	if opts.SystemVolume {
		t.Cleanup(func() { _ = c.Mounts.DismountAll() })

		file := opts.SystemVolumeFile
		if file == "" {
			file = filepath.Join(t.TempDir(), "govax-system.dsk")
		}

		r := c.Commands().MountSystemVolume(dclcmd.SystemVolume{
			File: file,
			Type: consoletest.SystemType,
		})
		if !r.Mounted {
			t.Fatalf("system volume not mounted: %+v\n%s", r, out.String())
		}

		// Each file is a new version, so the highest, the one a
		// procedure opens, is the test's.
		for _, spec := range slices.Sorted(maps.Keys(opts.BootFiles)) {
			text := sysvol.Canonical([]byte(strings.Join(opts.BootFiles[spec], "\n")+"\n"), sysvol.Text)
			loc := rms.FileLocation{Name: "DUA0:" + spec}

			if _, err := c.ContainerSession.CreateRecordFile(loc, rms.TextRecords, sysvol.Records(text, sysvol.Text)); err != nil {
				t.Fatalf("%s: %v", spec, err)
			}
		}
	}

	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
	consoletest.InstallDebugger(t, c, d)

	// RunStartup runs the system volume's STARTUP.COM when there is one,
	// and govax's own otherwise.
	if err := c.RunStartup(d.Dispatch); err != nil {
		t.Fatalf("STARTUP.COM: %v\n%s", err, out.String())
	}

	if !c.RTL.ProcessSettings.Scheduler {
		t.Fatal("the scheduler isn't on")
	}

	for _, u := range opts.Accounts {
		if st := c.RTL.System.AddUser(u); st&1 == 0 {
			t.Fatalf("AddUser %s: %s", u.Name, c.RTL.StatusText(st))
		}
	}

	sys := &System{t: t, C: c, D: d, Out: &out, class: corevms.JobRemote, consoleLine: consLine}
	if opts.Local {
		sys.class = corevms.JobLocal
	}

	if opts.Homes {
		sys.makeHomes(opts.Accounts)
	}

	limit := opts.Limit
	if limit == 0 {
		limit = 8
	}

	c.RTL.System.SetTerminalUnits(limit)
	c.RTL.System.SetWebUnits(opts.WebUnits)
	c.RTL.System.ConsoleReturns = opts.ConsoleReturns || opts.ConsoleDialog

	budget := opts.Budget
	if budget == 0 {
		budget = time.Minute
	}

	sys.budget = budget
	// A driven console is single-user govax's: process 1 reads it, so
	// the system mode's run of every test leaves it as it is.
	sys.system = opts.System || os.Getenv(SystemModeVariable) != "" && !opts.DrivenConsole

	// A multiuser system's process 1 is its job controller, with no
	// terminal (BecomeJobController).
	if sys.system {
		if err := c.BecomeJobController(); err != nil {
			t.Fatal(err)
		}
	}

	if opts.ConsoleDialog {
		if !sys.system {
			t.Fatal("multitest: Options.ConsoleDialog is a system mode's (Options.System)")
		}

		sys.startConsoleDialog()
	}

	return sys
}

// makeHomes mounts the scratch volume and makes accounts' homes on it
// (Options.Homes).
func (s *System) makeHomes(accounts []corevms.UserAccount) {
	s.t.Helper()

	dsk := filepath.Join(s.t.TempDir(), "multi.dsk")

	for _, cmd := range []string{
		`INITIALIZE/CONTAINER "` + dsk + `" /DEVICE=RD53 MULTI`,
		`MOUNT/WRITE DUA1 /CONTAINER="` + dsk + `"`,
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			s.t.Fatalf("%s: %s", cmd, out)
		}
	}

	for _, u := range accounts {
		s.Dispatch("CREATE/DIRECTORY DUA1:[" + u.Name + "]")
		s.Dispatch(fmt.Sprintf("SET SECURITY/OWNER=[%o,%o]/PROTECTION=(S:RWE,O:RWE,G:RE,W:RE) DUA1:[000000]%s.DIR",
			u.UIC>>16, u.UIC&0xFFFF, u.Name))
	}

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		for _, u := range accounts {
			if r, ok := f.Find(u.Name); ok {
				r.Device, r.Directory = "DUA1:", "["+u.Name+"]"
			}
		}

		return nil
	}); err != nil {
		s.t.Fatal(err)
	}
}

// WriteFile writes lines as the file spec on a mounted volume
// ("DUA1:[ALICE]LOGIN.COM"), readable by all (W:RE).
func (s *System) WriteFile(spec string, lines ...string) {
	s.t.Helper()

	host := filepath.Join(s.t.TempDir(), "file.txt")
	if err := os.WriteFile(host, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		s.t.Fatal(err)
	}

	if out := s.Dispatch(`COPY "` + host + `"/HOST ` + spec + "/QUIET"); out != "" {
		s.t.Fatalf("COPY %s: %s", spec, out)
	}

	s.Dispatch("SET SECURITY/PROTECTION=(W:RE) " + spec)
}

// Dispatch runs line as a command at the console, process 1's DCL, and
// returns what it wrote, a failure's message included.
func (s *System) Dispatch(line string) string {
	s.t.Helper()
	s.Out.Reset()

	if err := s.D.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
		s.Out.WriteString("%" + err.Error() + "\n")
	}

	return strings.ReplaceAll(s.Out.String(), "\r", "")
}

// Line is a user's terminal: its line, the Terminal on it, the process
// logged in there, and the script still to type.
type Line struct {
	sys  *System
	line *corevms.DrivenVirtualLine
	term *corevms.Terminal

	// Env is the process logged in on the line.
	Env *corevms.Environment

	script []step

	// since is the engine's instruction count when the script's first
	// step became the next one (a press waits for pressAfter more).
	since int
}

// step is one step of a Line's script: keys typed when the terminal
// reads a line, or, for a press, keys typed while the session is busy.
type step struct {
	keys  string
	press bool

	// hangUp, with press, drops the line instead of typing.
	hangUp bool

	// when, with press, is the step's condition: it is typed, the session
	// busy or not, once when reports true (TypeWhen).
	when func() bool

	// keysOf, when set, gives the keys as they are typed (KeysWhen).
	keysOf func() string
}

// pressAfter is how many instructions the machine runs, after a press
// becomes its line's next step, before the press is typed, unless every
// process waits first: long enough for a command typed just before it to
// be well under way.
const pressAfter = 200_000

// Login logs username in at a new line, an 80 by 24 VT100: the
// account's login is checked and noted (BeginLogin), and its process
// started on the System's lowest free terminal unit (StartInteractive).
// Nothing runs until Run.
func (s *System) Login(username string) (*Line, error) {
	sys := s.C.RTL.System

	login, err := sys.BeginLogin(username, true)
	if err != nil {
		return nil, err
	}

	vl := corevms.NewDrivenVirtualLine("VT100", 80, 24)

	env, err := sys.StartInteractive(vl, login, s.class)
	if err != nil {
		return nil, err
	}

	l := &Line{sys: s, line: vl, term: env.Terminal(), Env: env, since: s.C.Engine.InstructionCount()}
	s.lines = append(s.lines, l)

	return l, nil
}

// webVirtualLine is a driven virtual line that asks for a browser's
// unit, as internal/webline's Line does (its Controller method).
type webVirtualLine struct {
	*corevms.DrivenVirtualLine
}

// Controller names the browsers' terminal controller.
func (webVirtualLine) Controller() string { return corevms.WebController }

// LoginWeb is Login on a line that asks for a browser's unit (TTW0 and
// on; Options.WebUnits), as a web listener's login does: an 80 by 24
// VT100 at the far end, as Login's.
func (s *System) LoginWeb(username string) (*Line, error) {
	sys := s.C.RTL.System

	login, err := sys.BeginLogin(username, true)
	if err != nil {
		return nil, err
	}

	vl := corevms.NewDrivenVirtualLine("VT100", 80, 24)

	env, err := sys.StartInteractive(webVirtualLine{vl}, login, s.class)
	if err != nil {
		return nil, err
	}

	l := &Line{sys: s, line: vl, term: env.Terminal(), Env: env, since: s.C.Engine.InstructionCount()}
	s.lines = append(s.lines, l)

	return l, nil
}

// LoginConsole logs username in at the console, OPA0, as a multiuser
// govax logs its operator in (console.StartConsoleSession), on a driven
// virtual line standing in for the host terminal: an 80 by 24 VT100. The
// System must be in system mode, process 1 having given the console up.
// Nothing runs until Run.
func (s *System) LoginConsole(username string) (*Line, error) {
	if !s.system {
		return nil, fmt.Errorf("multitest: the console session is a system mode's (Options.System)")
	}

	vl := corevms.NewDrivenVirtualLine("VT100", 80, 24)

	env, err := s.C.StartConsoleSession(vl, username, "")
	if err != nil {
		return nil, err
	}

	l := &Line{sys: s, line: vl, term: env.Terminal(), Env: env, since: s.C.Engine.InstructionCount()}
	s.lines = append(s.lines, l)

	return l, nil
}

// LoginAgain logs username in at l, a console line whose session has
// ended and given it back (Options.ConsoleReturns), as the console's
// login dialog does: a new session on the same line, which keeps what
// was written to it and gets the keys typed since, held to the limits
// as the dialog's login is (console.LoginAtConsole). Nothing runs until
// Run.
func (l *Line) LoginAgain(username string) error {
	if n, _ := l.line.Released(); n == 0 {
		return fmt.Errorf("multitest: %s hasn't been given back", l.term.Device())
	}

	env, err := l.sys.C.LoginAtConsole(l.line, username, "")
	if err != nil {
		return err
	}

	l.term, l.Env, l.since = env.Terminal(), env, l.sys.C.Engine.InstructionCount()

	return nil
}

// Released is how many times l's line has been given back at its
// session's end (Options.ConsoleReturns), and the column where the last
// left the cursor.
func (l *Line) Released() (count, column int) { return l.line.Released() }

// Line is l's driven virtual line.
func (l *Line) Line() *corevms.DrivenVirtualLine { return l.line }

// Type adds lines to l's script: each is typed, then Return, when the
// terminal reads a line. A line may hold control characters ("\x1a" is
// Ctrl/Z), which are typed as they are, with no Return after a line that
// ends in one.
func (l *Line) Type(lines ...string) {
	for _, line := range lines {
		l.script = append(l.script, step{keys: line})
	}
}

// Press adds keys to l's script that are typed while the session is
// busy, not at a prompt: once every process waits (a WAIT), or once the
// machine has run a while (an image that loops). Ctrl/Y ("\x19") during
// a command is a press.
func (l *Line) Press(keys string) { l.script = append(l.script, step{keys: keys, press: true}) }

// TypeWhen adds keys to l's script that are typed once when reports true,
// whether the session is busy or not, then Return, as Type types a line. A
// test types in the middle of a long DCL command this way. when is asked
// whenever Run looks at the scripts: without the system loop, each time the
// scheduler tests process 1's lending, which is at each yield point of a
// command that gives the CPU up; with it, only between bursts of
// instructions. when may not run DCL commands: it is asked from inside the
// scheduler.
func (l *Line) TypeWhen(when func() bool, keys string) {
	if n := len(keys); n == 0 || keys[n-1] >= ' ' {
		keys += "\r"
	}

	l.script = append(l.script, step{keys: keys, press: true, when: when})
}

// KeysWhen is TypeWhen for keys typed as they are, with no Return after
// them: part of a line, or a control key. keys is asked for them once when
// has reported true, so that they may depend on what the session has
// written (a request's number, say). A replay of a probe's script types
// each of its SENDs this way.
func (l *Line) KeysWhen(when func() bool, keys func() string) {
	l.script = append(l.script, step{press: true, when: when, keysOf: keys})
}

// HangUpWhen adds a hang-up of l's line to its script, made once when
// reports true, as TypeWhen types: in the middle of a long command.
func (l *Line) HangUpWhen(when func() bool) {
	l.script = append(l.script, step{press: true, hangUp: true, when: when})
}

// PressHangUp adds a hang-up of l's line to its script, made as a press
// is typed: while the session is busy.
func (l *Line) PressHangUp() { l.script = append(l.script, step{press: true, hangUp: true}) }

// Transcript is everything l's terminal has written so far, with its
// carriage returns and NULs taken out: a NUL is fill, which a terminal
// shows as nothing (DCL's prompt has one, as VMS's DCL writes it).
func (l *Line) Transcript() string {
	return strings.NewReplacer("\r", "", "\x00", "").Replace(l.line.Output())
}

// RawOutput is everything l's terminal has written so far, as it was
// written, carriage returns and all.
func (l *Line) RawOutput() string { return l.line.Output() }

// Feed types keys at l at once, whatever its terminal is doing.
func (l *Line) Feed(keys string) { l.line.Feed(keys) }

// HangUp drops l's line, as a modem's carrier going.
func (l *Line) HangUp() { l.line.HangUp() }

// Terminal is l's Terminal.
func (l *Line) Terminal() *corevms.Terminal { return l.term }

// ready reports whether l's next step may be typed now: a line when its
// terminal reads one and the machine is idle; a press when the machine is
// idle or has run pressAfter instructions since the press came up.
func (l *Line) ready(idle bool) bool {
	if len(l.script) == 0 {
		return false
	}

	if l.script[0].when != nil {
		return l.script[0].when()
	}

	if l.script[0].press {
		return idle || l.pressDue()
	}

	return idle && l.term.ReadArmed()
}

// pressDue reports whether l's next step is a press whose time has come.
func (l *Line) pressDue() bool {
	if len(l.script) > 0 && l.script[0].when != nil {
		return false
	}

	return len(l.script) > 0 && l.script[0].press && l.sys.C.Engine.InstructionCount()-l.since >= pressAfter
}

// whenDue reports whether l's next step is a TypeWhen step whose condition
// holds.
func (l *Line) whenDue() bool {
	return len(l.script) > 0 && l.script[0].when != nil && l.script[0].when()
}

// typeNext types l's next step.
func (l *Line) typeNext() {
	next := l.script[0]
	l.script = l.script[1:]
	l.since = l.sys.C.Engine.InstructionCount()

	if next.hangUp {
		l.line.HangUp()

		return
	}

	keys := next.keys
	if next.keysOf != nil {
		keys = next.keysOf()
	}

	if n := len(keys); !next.press && (n == 0 || keys[n-1] >= ' ') {
		keys += "\r"
	}

	l.line.Feed(keys)
}

// Run runs the machine until every script has been typed and no process
// wants the CPU: process 1 lends the CPU to the others, and types each
// Line's next step when it may (Line.Type, Line.Press). It returns an
// error if the budget's time passes first, or if a script is left that
// its terminal no longer reads (its process gone, say).
func (s *System) Run() error {
	if s.system {
		return s.runSystem()
	}

	deadline := time.Now().Add(s.budget)
	sched := s.C.RTL.Scheduler()

	// Between lendings process 1 has the CPU back: the others are idle
	// when none of them is computable.
	idle := func() bool { return len(sched.Computable()) == 0 }

	// pressDue is asked by the scheduler while process 1 lends the CPU. A
	// TypeWhen step whose time has come is typed at once, from there, so
	// that it comes in the middle of the command it is meant for: process
	// 1 might have the CPU back only after it (a session boosted by its
	// terminal read runs first). The key is offered at the System's next
	// look.
	pressDue := func() bool {
		for _, l := range s.lines {
			if l.whenDue() {
				l.typeNext()

				continue
			}

			if l.pressDue() {
				return true
			}
		}

		return false
	}

	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("multitest: the budget of %s passed with scripts left: %s", s.budget, s.left())
		}

		s.C.LendUntil(func() bool { return time.Now().After(deadline) || pressDue() })

		// What was typed (an interrupt key, a line finished) is looked at
		// before the machine is taken to be idle.
		s.C.RTL.System.PollEvents()

		now := idle()
		typed := false

		for _, l := range s.lines {
			if l.ready(now) {
				l.typeNext()

				typed = true
			}
		}

		// An interrupt key typed in the middle of a command (TypeWhen) is
		// offered before the command goes on, as a key typed while the
		// machine runs is seen at its next look.
		if typed {
			s.C.RTL.System.PollEvents()
		}

		if typed || !now {
			continue
		}

		left := s.left()

		// A process waiting for the host (a command's offloaded work, or a
		// SPAWN/HOST/NOWAIT program a script waits on) goes on when the
		// host is done: the harness waits a little.
		if left != "" && s.hostBusy() {
			s.C.RTL.HostIdle(s.C.Engine, func() { time.Sleep(time.Millisecond) })

			continue
		}

		if left != "" {
			return fmt.Errorf("multitest: every process waits, with scripts left: %s", left)
		}

		return nil
	}
}

// hostBusy reports whether the host has work that a script may be
// waiting on: a command's offloaded work, or a SPAWN/HOST/NOWAIT program
// still running.
func (s *System) hostBusy() bool {
	return s.C.RTL.System.HostWaitPending() || s.C.HostJobsRunning()
}

// runSystem is Run with the system loop (Options.System): RunSystem
// steps the machine, and its stop callback, called between bursts and
// whenever no process is computable, types each Line's next step when it
// may and says when every script is done.
func (s *System) runSystem() error {
	deadline := time.Now().Add(s.budget)
	sched := s.C.RTL.Scheduler()

	var failed error

	stop := func() bool {
		if time.Now().After(deadline) {
			failed = fmt.Errorf("multitest: the budget of %s passed with scripts left: %s", s.budget, s.left())

			return true
		}

		// A shutdown asked for (the console's LOGOUT, a hang-up of its
		// line) ends the run, as it ends a multiuser govax's loop; the
		// test calls ShutDown.
		if s.C.RTL.System.ShutdownRequested() {
			return true
		}

		// Process 1 is parked: the machine is idle when no process is
		// current or computable, or when SYSDEBUG holds it, waiting for
		// a DBG> line.
		_, current := sched.Current()
		idle := !current && len(sched.Computable()) == 0 || s.C.RTL.System.FrozenRead()
		typed := false

		for _, l := range s.lines {
			if l.ready(idle) {
				l.typeNext()

				typed = true
			}
		}

		if typed || !idle {
			return false
		}

		left := s.left()

		// A script waiting behind a timer (a WAIT) goes on when it is
		// due, and one behind the host (hostBusy) when the host is done:
		// the loop waits for it.
		if left != "" && (s.C.RTL.System.TimerPending() || s.hostBusy()) {
			return false
		}

		if left != "" {
			failed = fmt.Errorf("multitest: every process waits, with scripts left: %s", left)
		}

		return true
	}

	if err := s.C.RunSystem(stop); err != nil {
		return err
	}

	return failed
}

// RunUntil runs the system loop until done reports true, or the budget
// passes (an error). It is for tests whose users act from goroutines of
// their own, as an SSH client does, or that wait on the host's time: done
// is asked between bursts and whenever no process is computable, the
// Lines' scripts are typed as Run types them, and the loop waits for the
// System's wake-up meanwhile. The System must
// be in system mode.
func (s *System) RunUntil(done func() bool) error {
	if !s.system {
		return fmt.Errorf("multitest: RunUntil is a system mode's (Options.System)")
	}

	deadline := time.Now().Add(s.budget)
	sched := s.C.RTL.Scheduler()

	var failed error

	stop := func() bool {
		if time.Now().After(deadline) {
			failed = fmt.Errorf("multitest: the budget of %s passed", s.budget)

			return true
		}

		// The Lines' scripts are typed as Run types them.
		_, current := sched.Current()
		idle := !current && len(sched.Computable()) == 0 || s.C.RTL.System.FrozenRead()

		for _, l := range s.lines {
			if l.ready(idle) {
				l.typeNext()
			}
		}

		return done()
	}

	if err := s.C.RunSystem(stop); err != nil {
		return err
	}

	return failed
}

// ShutDown shuts the system down as a multiuser govax does once its loop
// has stopped (dclshell's ShutDown): the other sessions told and
// deleted, the batch jobs ended, every other process deleted, and the
// console session, op's (nil for none), deleted last. The System must be
// in system mode. With the console's dialog (Options.ConsoleDialog), the
// console session is whoever is logged in there now, as cmd/govax takes
// it.
func (s *System) ShutDown(op *Line) error {
	if !s.system {
		return fmt.Errorf("multitest: a shutdown is a system mode's (Options.System)")
	}

	var operator *corevms.Environment
	if op != nil {
		operator = op.Env
	}

	if s.console != nil {
		operator = s.C.RTL.System.ConsoleSession()
	}

	return s.C.ShutDown(operator)
}

// SystemMode reports whether s runs as a multiuser govax does
// (Options.System, or SystemModeVariable): process 1 the job controller,
// the system loop stepping the machine. A test whose expectations
// include process 1 as the console's session says what differs.
func (s *System) SystemMode() bool { return s.system }

// left names the Lines with scripts left, and their next steps.
func (s *System) left() string {
	var parts []string

	for _, l := range s.lines {
		if len(l.script) > 0 {
			parts = append(parts, fmt.Sprintf("%s %q", l.term.Device(), l.script[0].keys))
		}
	}

	return strings.Join(parts, ", ")
}
