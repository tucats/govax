// Command govax is the interactive entry point for the VAX emulator. Its
// job is to mount the system volume, load the DCL grammar, allocate a
// minimal machine, run STARTUP.COM as the real startup script, then prompt
// for console input.
//
// The system volume (docs/planning/PHASE-87 - system volume.md) holds STARTUP.COM,
// the grammars and help files, the kernel's sources, and the libraries.
// Without one, the files are found as docs/planning/PHASE-15 - host system
// ux.md describes: the name exactly as given, then the directories of the
// repeatable --path flag, in order; an embedded copy of the required startup
// files (internal/bootdata) is always the last, implicit search location, so
// "govax" still boots correctly with no testdata/ checkout nearby.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/app"
	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/gopackages/i18n"
	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/hostpath"
	"github.com/tucats/govax/internal/hostprint"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
	"golang.org/x/term"
)

// minimumVAXMemory is the minimal machine allocated before STARTUP.COM
// runs and does the real INIT/VMINIT.
const minimumVAXMemory = 2048 * 512

// Version string. This is injected by the build tool by default, but defaults
// to t this string if built with "go build" rather than the build tool.
var BuildVersion = "0.0-0"

// Build timestamp, injected by build tool else empty string.
var BuildTime string

// Wall-clock time when we started up. Not the same as actual instruction
// execution time if the user uses the console, etc.
var startTime time.Time = time.Now()

func main() {
	// This process is govax, and exits when its command has run: the
	// signals that ask it to end stay caught until then
	// (shutdownsignals.go).
	signalsKeptToExit = true

	// Register the application specific localizations.
	i18n.Register(nil)

	// Store the version string where it can be accessed by the $GETSYI service.
	if BuildVersion != "0.0-0" {
		corevms.VersionString = "V" + BuildVersion
	}

	if BuildTime != "" {
		corevms.BuildTime = BuildTime
	}

	// Disable subcommands and options we don't use. (gopackages' logon
	// command and --insecure option are gone since its v0.1.6.)
	app.MakePrivate("format")
	app.MakePrivate("quiet")

	// --log and --log-file still work, for govax's developers ("--log
	// host", hostreport.go), but "govax -h" and the manuals leave them out.
	app.MakePrivate("log")
	app.MakePrivate("log-file")

	defineHostLogger()

	// The vax. keys "govax config set" may set, and their values.
	reserveConfigKeys()

	govaxApp := app.New("govax: VAX/VMS emulator")
	govaxApp.SetVersion(parseVersion(BuildVersion))
	govaxApp.SetCopyright("(C) Copyright Tom Cole 2026")
	govaxApp.SetProfileDirectory(".govax")

	// "govax config remove NAME" deletes the profile's root with it, if
	// the root is in its default place (rootdelete.go).
	govaxApp.OnDeleteProfile(deleteProfileRoot(os.Stdout))

	// "govax config copy NAME" leaves out what would make two profiles
	// share a system (rootcopy.go).
	govaxApp.OnCopyProfile(copyProfileSettings(os.Stdout))

	govaxApp.Action = consoleCmd

	// An option used as it was before Phase 187 is refused with what
	// replaced it (retired.go), before the options library reads it as
	// something else.
	if err := retiredOptionError(os.Args[1:]); err != nil {
		os.Exit(reportFailure(os.Stderr, err))
	}

	// A "~" path on the command line is a home directory however it is
	// given: a shell on macOS or Linux expands one that starts an
	// argument, but not one after an option's "=", and Windows' shells
	// expand neither (internal/hostpath).
	err := govaxApp.Run(grammar, hostpath.ExpandArgs(os.Args))

	// A --cpu-profile is complete only once the profiler stops.
	stopCPUProfile()

	if err != nil {
		os.Exit(reportFailure(os.Stderr, err))
	}

	auditConfig(os.Stdout)
}

// reportFailure shows govax's failure err on w, unless its message has
// been shown already, and returns the exit status for it.
func reportFailure(w io.Writer, err error) int {
	// A run stopped by --instruction-limit or --time-limit has shown its
	// own message already; it only needs its exit status.
	if isLimitStop(err) {
		return limitExitStatus
	}

	// So has a failure the console marked as shown (an image's exit
	// status, a command that reports as it goes), as at the prompt.
	if !vmserrors.MessageInhibited(err) {
		fmt.Fprintln(w, "govax:", err)
	}

	return 1
}

// limitExitStatus is govax's exit status when --instruction-limit or
// --time-limit stops the program a one-shot command runs. It is the status
// the Unix timeout(1) command uses for a command it had to stop, so a
// script can tell "ran out of budget" from an ordinary failure (status 1).
const limitExitStatus = 124

// isLimitStop reports whether err is a run stopped by --instruction-limit
// or --time-limit (the console's RunCommandLine returns one, wrapped).
func isLimitStop(err error) bool {
	return errors.Is(err, cpu.ErrInstructionLimitExceeded) || errors.Is(err, cpu.ErrTimeLimitExceeded)
}

// run drives startup and the command loop. in, when non-nil, is read
// in place of the real os.Stdin, as a pipe is — tests pass a
// controlled reader so startup can be exercised deterministically without
// depending on the test process's own stdin. instructionLimit/timeLimit are
// -instruction-limit/-time-limit (docs/planning/PHASE-15 - host system ux.md's
// sub-phase 2), applied only once STARTUP.COM's own startup script has finished
// running — a limit meant to catch a runaway *user* program shouldn't also cut
// short the emulator's own boot sequence.
func run(paths []string, instructionLimit int, timeLimit time.Duration, out io.Writer, in io.ReadCloser, args []string) error {
	// Squirrel away the command line arguments.
	argText := strings.Builder{}

	for _, arg := range args {
		if strings.TrimSpace(arg) != "" {
			if argText.Len() > 0 {
				argText.WriteRune(' ')
			}

			argText.WriteString(arg)
		}
	}

	console.CommandLineString = argText.String()
	dclcmd.BuildVersion = BuildVersion

	// Set up the fall-back path resolver for including files that might need to be found in the
	// default bootdata embedded file system.
	resolver := respath.New(paths, bootdata.FS)

	consoleOut := out

	// An option whose value was refused (optionError), and --multiuser
	// with what it can't be used with, stop govax before anything is
	// asked or made (multiuser.go).
	if optionError != nil {
		return optionError
	}

	// --script (script.go): the script is read and checked before
	// anything boots, and the console's line becomes a virtual VT100.
	script, err := prepareScript(args, out)
	if err != nil {
		return err
	}

	// A multiuser system whose console has no terminal (govax started
	// with nohup, by a service manager, or in the background) runs as
	// --headless runs it (consoleplan.go).
	if multiuser.set && !multiuser.headless &&
		!consoleHasTerminal(in != nil, int(os.Stdin.Fd()), int(os.Stdout.Fd()), term.IsTerminal) {
		multiuser.headless, multiuser.headlessInferred = true, true
	}

	if err := checkMultiuser(multiuser, instructionLimit, timeLimit, args); err != nil {
		// A system that the profile made a multiuser one names the key,
		// since the command line had no --multiuser.
		if multiuser.fromConfig {
			return fmt.Errorf("%s is true: %w", defaultKey, err)
		}

		return err
	}

	// A multiuser system as root is refused (asroot.go).
	if err := checkRunAsRoot(multiuser.set, runsAsRoot(), allowRoot); err != nil {
		return err
	}

	// The web listener's address, a port of its own, and its certificate's
	// keys given in a pair (weblistener.go, webtls.go).
	if multiuser.set && multiuser.webPort != 0 {
		if err := checkWebAddress(multiuser); err != nil {
			return err
		}
	}

	// A console at a terminal is a driven line (drivenconsole.go): the
	// console's output, and govax's own, goes through the driver, each
	// line ended as a raw terminal needs.
	var driven *drivenConsole

	if script == nil && drivenTerminal(in, args, int(os.Stdin.Fd()), int(os.Stdout.Fd())) {
		var ok bool
		if driven, ok = startDrivenConsole(int(os.Stdin.Fd()), out); !ok {
			return errors.New("the terminal can't be set up for the console")
		}

		defer driven.close()

		out = driven.out
		consoleOut = out
	}

	// A script's console writes to its virtual line, from the first
	// byte, as a driven terminal's console writes to the terminal.
	if script != nil {
		out = script.out
		consoleOut = out
	}

	// The profile's root (root.go), which holds the files below unless
	// the configuration names others, made the first time.
	nameHostProcess(sessionCommand())

	if err := ensureRoot(out); err != nil {
		return err
	}

	startHostReports(hostRoot, console.CommandLineString != "", os.Stderr)

	// The authorization file, made the first time with the SYSTEM and
	// DEFAULT accounts (docs/planning/PHASE-95 - authentication.md). One
	// govax can't read stops it here, rather than starting as SYSTEM with
	// the file's accounts silently lost.
	uafPath, err := ensureAuthorizationFile()
	if err != nil {
		return err
	}

	// The account logged in at boot must be one that may log in: --user's
	// (or the default's) in single-user govax; in a multiuser system, the
	// console's, if it logs anyone in at boot (consoleplan.go), and in
	// Phase 184's console one that can shut the system down. A headless
	// system has no one logging in at the console (headless.go).
	var plan consolePlan

	if multiuser.set {
		if plan, err = planConsole(loginUser, os.Getenv("GOVAX_DEFAULT_USER"), dclshell.LogoutShutsDown(), !multiuser.headless); err != nil {
			return err
		}

		if account := plan.account; account != "" {
			r, err := checkLogin(uafPath, account, out)
			if err != nil {
				return err
			}

			if plan.classic {
				if err := checkConsoleAccount(r); err != nil {
					return err
				}
			}
		}
	} else {
		r, err := checkLogin(uafPath, loginAccount(), out)
		if err != nil {
			return err
		}

		// A disabled SYSTEM, which only the console lets in, is told so
		// (a multiuser session is told at its login, as DCL starts).
		if r.Flags&uaf.FlagDISUSER != 0 {
			fmt.Fprintln(out, corevms.DisuserWarning())
		}
	}

	// The queue database (docs/planning/PHASE-98 - batch queues.md,
	// Decision 3): checked here for the same reason.
	queuePath, err := ensureQueueFile()
	if err != nil {
		return err
	}

	c := console.New(consoleOut)
	c.AuthorizationFile = uafPath
	c.QueueFile = queuePath
	// The profile's root, from which the commands take a relative path a
	// key gives, and its name, which the printers' queue directories
	// carry (docs/planning/PHASE-173 - profile roots.md, Decisions 7
	// and 8).
	c.HostRoot = hostRoot
	c.Profile = profileFileName(settings.ProfileName)
	// The vault (docs/planning/PHASE-204 - tape vault.md, Decision 1):
	// --vault's directory, else vax.vault.path's, each from the root.
	vault, err := dclcmd.ReadVaultConfig(vaultPath, vaultGiven, hostRoot)
	if err != nil {
		return err
	}

	c.Vault = vault
	// The node's name when vax.node.name gives none: the host's short
	// name (docs/planning/PHASE-188 - node name.md).
	c.NodeName = corevms.HostNodeName()
	c.BuildVersion = BuildVersion
	// The printers' commands run through the host's shell: govax's own
	// choice to make, so that a console a test makes prints nothing.
	c.PrintRunner = hostprint.ShellRunner{}

	c.Paths = resolver
	c.Verbose = (console.CommandLineString == "")

	// A multiuser system's console is OPA0:, and its clock is always the
	// host's, whatever the configuration says (for this run only).
	if multiuser.set {
		if err := c.SetConsoleDevice(multiuserConsoleDevice); err != nil {
			return err
		}

		settings.SetDefault(hardwareClockKey, "true")
	}

	// The console's input, when it isn't a driven terminal, is c.In:
	// read a line at a time, without editing or echo (console.RunLines),
	// and by DCL's and the programs' reads. A test's in is used as it is;
	// otherwise an attentionStdin over the real os.Stdin, which gives the
	// control keys VMS's meanings (attention.go).
	var attn *attentionStdin

	if multiuser.set {
		// Nothing is read at process 1's terminal: the host terminal is
		// the operator's session's once the system is up (runMultiuser).
		c.In = strings.NewReader("")
	} else if script != nil {
		// A script: its keys come to the driver from the virtual line,
		// as an interactive console's from the terminal, with the host's
		// clock by default. The script starts now, so its capture holds
		// the boot. A shutdown signal hangs the line up, which ends the
		// session as LOGOUT would.
		defaultHardwareClock(true)
		script.bind(c)
		script.start()

		// An early return (a failure to boot) still ends the script and
		// writes its capture.
		defer func() { _ = script.finish() }()

		stopShutdownSignals := catchShutdownSignals(script.term.HangUp, func() { os.Exit(1) })
		defer stopShutdownSignals()
	} else if driven != nil {
		// Someone at a terminal: its keys come to the driver, and c.In is
		// left nil. With no command given, an interactive console, whose
		// clock is the host's by default (clockdefault.go).
		defaultHardwareClock(len(args) == 0)
		driven.bind(c)

		stopShutdownSignals := catchShutdownSignals(func() { driven.terminate(c) }, driven.forceExit)
		defer stopShutdownSignals()
	} else if in != nil {
		// A byte at a time, as a pipe is read below, so that a test's
		// script reads as a pipe does.
		c.In = &byteReader{r: in}
	} else {
		// A pipe or a file, or a one-shot command at a terminal whose
		// output goes elsewhere (drivenTerminal): the host's terminal
		// driver edits and echoes a program's line, with VMS's control
		// keys where the host has them (cookedVMSMode).
		restoreTerminal, hostMode, vmsMode := cookedVMSMode(int(os.Stdin.Fd()))
		defer restoreTerminal()

		// A second CTRL/Y while govax is still ending after the first
		// (a command that doesn't finish) exits at once.
		forceExit := func() {
			restoreTerminal()
			os.Exit(1)
		}

		// At a terminal the pump reads through terminalInput, which can stop
		// so that a host program started by a command gets the keys.
		var (
			input io.Reader = os.Stdin
			keys  *terminalInput
		)

		if vmsMode {
			keys = newTerminalInput(int(os.Stdin.Fd()))
			input = keys
			c.TerminalEcho = terminalEcho(int(os.Stdin.Fd()))
		}

		attn = newAttentionStdin(input, out, vmsMode, func() *cpu.Engine { return c.Engine }, forceExit)
		attn.controlY = c.ControlYEnabled

		c.LendTerminal = lendTerminal(attn, keys, hostMode)
		c.In = attn
		c.HostLine = newHostLine(attn, out, int(os.Stdout.Fd()))

		// The reads end as govax does.
		defer attn.Close()

		stopSignals := installKeySignals(attn)
		defer stopSignals()

		stopShutdownSignals := catchShutdownSignals(attn.terminate, forceExit)
		defer stopShutdownSignals()
	}

	c.HostReports = hostReports

	if err := c.Init(minimumVAXMemory); err != nil {
		return vmserrors.Wrap(vmserrors.GOVAX_ALLOCVAX, err)
	}

	// Volumes still mounted when the session ends are dismounted, so
	// their pending writes reach their containers, after the files
	// process 1 left open are closed. Then the RAM disks' memory is let
	// go (docs/planning/PHASE-96 - RAM disk.md): the process's end would
	// free it anyway, but tests that start many sessions shouldn't hold it.
	//
	// Then the system volume's refresh stamp is made, if nothing wrote
	// to the volume since its refresh, so the next start can skip the
	// refresh (dclcmd's sysstamp.go). A dismount that failed may have
	// left writes behind, and makes none.
	var systemStamp *dclcmd.SystemStamp

	defer func() {
		c.EndSession()

		if err := c.Mounts.DismountAll(); err != nil {
			fmt.Fprintln(out, "%"+err.Error())
		} else {
			systemStamp.Finish(c.Mounts)
		}

		if err := c.Mounts.ReleaseMemory(); err != nil {
			fmt.Fprintln(out, "%"+err.Error())
		}
	}()

	if len(args) == 0 {
		fmt.Fprintf(out, "govax %s\n", BuildVersion)
	}

	// The system volume first (docs/planning/PHASE-87 - system volume.md), so that
	// it gets its device, then the --mount options, whose devices may be a
	// controller alone ("DUA") for its next free unit. Mounting it needs
	// no grammar: it is RMS's and ods2's work, in Go.
	system := c.Commands().MountSystemVolume(systemVolume())
	systemStamp = system.Stamp

	// The grammars and help files, the system volume's copies before
	// govax's own (grammarfiles.go).
	files := grammarFiles{resolver: resolver, out: out}

	if system.Mounted {
		resolver.Volume = c.Commands().SystemFS()
		files.device = system.Device
	}

	d, err := installConsoleGrammar(c, files)
	if err != nil {
		return err
	}

	// The debugger works on this console's machine. It is idle until the
	// DEBUG command (or GO, CALL, or RUN of a debug image) starts a
	// session.
	if err := installDebuggerGrammar(c, files); err != nil {
		return err
	}

	// --attach and --mount put their containers in the drives, in the
	// order given, as standing attachments; --mount mounts its volume,
	// as a system volume with no label checked (docs/planning/PHASE-191 -
	// containers and devices.md, Decision 9). A reel for a tape drive
	// waits for STARTUP.COM, which defines the tape drives
	// (docs/planning/PHASE-197 - tapes plan and containers.md, Decision
	// 4): tapeRequests, attached after it.
	var tapeRequests []mountRequest

	for _, m := range mountRequests {
		device := c.Commands().ResolveUnit(m.device)

		if m.attachOnly && dclcmd.TapeDriveName(strings.TrimSuffix(strings.TrimPrefix(device, "_"), ":")) {
			tapeRequests = append(tapeRequests, m)

			continue
		}

		if m.attachOnly {
			if err := c.Commands().AttachStandingWith(device, m.path, dclcmd.StandingAttach{
				Write: m.write, Create: m.create, Step: m.step}); err != nil {
				return err
			}

			continue
		}

		if _, err := c.Commands().MountStanding(device, m.path, m.write); err != nil {
			return err
		}
	}

	// The configured default volume, if any, is mounted and made the
	// default device and directory (internal/dclcmd/defvolume.go).
	defaultVolume := strings.TrimSpace(settings.Get("vax.default.volume.file"))
	if path, err := fromRoot(defaultVolume); err == nil {
		defaultVolume = path
	}

	c.Commands().MountDefaultVolume(dclcmd.DefaultVolume{
		File:      defaultVolume,
		Label:     settings.Get("vax.default.volume.label"),
		Device:    settings.Get("vax.default.volume.device"),
		Type:      settings.Get("vax.default.volume.type"),
		Directory: settings.Get("vax.default.volume.directory"),
	})

	// A directory the configuration names for the default volume is
	// SYSTEM's home (docs/planning/PHASE-95 - authentication.md, Decision
	// 3): where SET DEFAULT has just put the console.
	systemHome := ""
	if strings.TrimSpace(settings.Get("vax.default.volume.directory")) != "" {
		if device, directory, ok := c.VolumeDefault(); ok {
			systemHome = device + directory
		}
	}

	// The limits are recorded now but applied only to the user's commands:
	// the one-shot command and the interactive prompt below. See this
	// function's doc comment.
	c.SetRunLimits(instructionLimit, timeLimit)

	// We've done all the setup we can before tracking actual user run time.
	// Track the initialization time, and reset the clock for emulation time.
	c.InitTime = time.Since(startTime)
	startTime = time.Now()

	// STARTUP.COM is govax's login command procedure, run at command level
	// 1 (docs/planning/PHASE-50 - DCL command procedures.md): the system volume's,
	// or govax's own without one (docs/planning/PHASE-87 - system volume.md). A
	// command in it that fails has shown its message, which ends it.
	if err := c.RunStartup(d.Dispatch); err != nil && !vmserrors.MessageInhibited(err) {
		fmt.Fprint(out, c.FailureText(err))
	}

	// The command line's reels go in the tape drives STARTUP.COM has
	// defined; a drive it didn't define is NOSUCHDEV, which ends govax
	// as any other --attach's failure does.
	for _, m := range tapeRequests {
		if err := c.Commands().AttachStandingWith(c.Commands().ResolveUnit(m.device), m.path, dclcmd.StandingAttach{
			Write: m.write, Create: m.create, Step: m.step}); err != nil {
			return err
		}
	}

	// With paging on, the page file is installed now, after STARTUP.COM and
	// before any of the user's commands, as VMS installs its page file at
	// boot: created, or made its configured size, so its space is the
	// system's from the start (unless vax.sysgen.paging.defer leaves it
	// for the pager's first need).
	c.StartPageFile()

	// If a startup procedure of the user's own is configured, run it: a
	// volume file or a host file, by the form of its name. It is part of
	// the system's startup, as STARTUP.COM is, so it runs as SYSTEM,
	// before process 1 logs in as --user's account: a MOUNT or another
	// privileged command in it works whoever logs in. One that isn't
	// there is passed over without a message; one that is runs as a
	// command procedure, and its failure is reported.
	if startup := settings.Get(startupProcedureSetting); startup != "" {
		// The name's form says whether it is a volume file's or a host
		// file's.
		if rms.IsODSFileName(startup) {
			if names, err := c.ContainerSession.Search(startup); len(names) > 0 && err == nil {
				fileName := names[0]
				// It is an ODS file name, so run it as a command procedure.
				if err := c.RunProcedure(fileName, d.Dispatch); err != nil && !vmserrors.MessageInhibited(err) {
					fmt.Fprint(out, c.FailureText(err))
				}
			}
		} else {
			// See if the host file exists. If it does not, there is no error.
			// But if it does, run it as a host command procedure. A
			// relative name is from the profile's root.
			if path, err := fromRoot(startup); err == nil {
				startup = path
			}

			if _, err := os.Stat(startup); err == nil {
				if err := c.RunHostProcedure(startup, d.Dispatch); err != nil && !vmserrors.MessageInhibited(err) {
					fmt.Fprint(out, c.FailureText(err))
				}
			}
		}
	}

	// The queue manager starts here if the queue database says it was
	// running, as VMS starts it at boot (docs/planning/PHASE-98 - batch
	// queues.md, Decision 11): queues come back stopped, and a job the
	// last session left executing is requeued (/RESTART) or ended. A
	// one-shot command doesn't start it.
	if console.CommandLineString == "" {
		c.ResumeQueueManager()
	}

	// A multiuser system runs from here as a system, not a console
	// (multiuser.go), until the operator's session ends.
	if multiuser.set {
		err := runMultiuser(c, plan, systemHome)

		printStats(c, out, stats)

		return err
	}

	// Then process 1 logs in as its account, SYSTEM unless --user names
	// another (docs/planning/PHASE-95 - authentication.md, Decision 7). At
	// a terminal the banner says when the account last logged in.
	login, err := c.LogIn(loginAccount(), systemHome)
	if err != nil {
		return err
	}

	if c.Verbose {
		fmt.Fprint(out, login.Previous().LastLoginText())
	}

	// In a session, DCL runs the login procedures, SYS$SYLOGIN and then the
	// account's LGICMD or SYS$LOGIN:LOGIN.COM (docs/planning/PHASE-95 -
	// authentication.md, Decision 8). A one-shot command runs without them,
	// so its output stays predictable.
	if console.CommandLineString == "" && c.Running() {
		// First the password's warnings, or the change of an expired one
		// (docs/planning/PHASE-153 - password expiration.md, Decision 3),
		// which a one-shot command skips as it skips the procedures. A
		// login abandoned there ends govax with status 1.
		if err := c.ConsoleLoginPassword(); err != nil {
			if vmserrors.MessageInhibited(err) {
				return err
			}

			fmt.Fprint(out, c.FailureText(err))
		}

		if err := c.RunLoginProcedures(login.Record.LGICMD, d.Dispatch); err != nil {
			fmt.Fprint(out, c.FailureText(err))
		}
	}

	// Then the command interpreter reads level 0's input: the one-shot
	// command left on govax's command line, if there is one, after which
	// the session ends, or else the terminal.
	if c.Running() {
		c.RunCommandLine(d.Dispatch)
	}

	// At an interactive console, the reading loop is the driven
	// terminal's (drivenconsole.go).
	if c.Running() && driven != nil {
		c.ApplyRunLimits()

		c.Verbose = true

		// The histories, read from their files and added to as lines are
		// read: DCL's recall buffer, and DBG>'s and ASM>'s
		// (docs/planning/PHASE-152 - one footing.md, D.3).
		histories := newModeHistories(consoleHistoryStore(c, login.Record.Username, in))
		c.SetCommandRecall(historyRecall{histories})

		c.RunDriven(d, promptHistories{histories}, func() bool { return driven.confirmEnd(c, out) })
	}

	// A script's session is the driven loop's too, on the virtual line;
	// the script's end hangs the line up, which ends the loop, and the
	// loop's end (LOGOUT) ends the session for the script. With batch
	// jobs executing there is no one to ask: they are ended.
	if script != nil {
		if c.Running() {
			c.ApplyRunLimits()

			c.Verbose = true

			script.attach(c)
			c.RunDriven(d, nil, func() bool { return confirmEnd(c, nil, out) })
		}

		scriptErr := script.finish()

		printStats(c, out, stats)

		if err := c.CommandLineErr(); err != nil {
			return err
		}

		return scriptErr
	}

	// Otherwise the input is read a line at a time (console.RunLines),
	// as it stands.
	if c.Running() && driven == nil {
		// Applied only from here on, not during STARTUP.COM's own boot sequence
		// above -- see this function's own doc comment.
		c.ApplyRunLimits()

		c.Verbose = true

		histories := newModeHistories(consoleHistoryStore(c, login.Record.Username, in))
		c.SetCommandRecall(historyRecall{histories})

		var hooks console.LineHooks
		if attn != nil {
			hooks.Stop = attn.abortRequested
			hooks.BeforeCommand = attn.forgetKeys
		}

		c.RunLines(d, c.In, promptHistories{histories}, hooks)
	}

	// Ending with batch jobs still executing, and no terminal to ask at
	// (a one-shot command, input from a pipe), says so and ends them;
	// detached processes still there are named as stopping too. The
	// driven terminal's loop has said so already, as it ended.
	if driven == nil || c.ExecutingJobs() > 0 {
		confirmEnd(c, nil, out)
	}

	// See if we have trailing stats to print out here.
	printStats(c, out, stats)

	return c.CommandLineErr()
}

// consoleHistoryStore is where process 1's prompt histories are kept for
// username (history.go): the host's files, or, with vax.console.history
// true, the account's volume if its login directory is on one
// (historyvol.go). The host's files are the profile's root's in real use (in nil),
// a test's own (historyHostFile) when it asks; a test's script otherwise
// keeps none, so that its files never change a test's volume.
func consoleHistoryStore(c *console.Console, username string, in io.Reader) historyStore {
	historyFile := historyHostFile
	if in == nil {
		historyFile = historyFilePath()
	}

	if in != nil && historyHostFile == "" {
		return nil
	}

	return historyStoreFor(c.ContainerSession, username, historyFile, settings.GetBool("vax.console.history"))
}

// confirmEnd is govax's end with batch jobs executing (docs/planning/
// PHASE-98 - batch queues.md, Decision 11): it says how many, and, with
// ask (a terminal's question), asks whether to end them; on No it returns
// false, and govax goes on. Otherwise the jobs are ended as a VMS system's stop ends
// them (requeued to restart if /RESTART, else ended with JBC$_QUERESET),
// it says so, and it returns true. With none executing it returns true.
func confirmEnd(c *console.Console, ask func(question string) (string, bool), out io.Writer) bool {
	n := c.ExecutingJobs()
	if n == 0 {
		detachedNotice(c, out)

		return true
	}

	what, them := "1 batch job", "it"
	if n > 1 {
		what, them = fmt.Sprintf("%d batch jobs", n), "them"
	}

	fmt.Fprintln(out, "%"+vmserrors.New(vmserrors.GOVAX_JOBSEXECUTING, what, them).Error())

	if ask != nil {
		answer, ok := ask("End " + them + " and exit? (Y or N) [N]: ")
		if ok && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(answer)), "Y") {
			return false
		}
	}

	requeued, ended, err := c.EndBatchJobs()
	if err != nil {
		fmt.Fprintln(out, "%"+err.Error())

		return true
	}

	fmt.Fprintln(out, "%"+vmserrors.New(vmserrors.GOVAX_JOBSENDED, requeued, ended).Error())
	detachedNotice(c, out)

	return true
}

// detachedNotice says, as govax ends, how many detached processes end
// with it, if any (docs/planning/PHASE-174 - RUN process.md, Decision
// 15): on VMS they would outlive the logout, so the user is told, but
// not asked, so that a script or --script run isn't held up.
func detachedNotice(c *console.Console, out io.Writer) {
	if n := c.DetachedProcesses(); n > 0 {
		fmt.Fprintln(out, "%"+vmsdef.FormatMessage(vmsdef.GovaxDetached, n))
	}
}

// modeHistory is the history file of a prompt's mode, beside console,
// the console's: "debug_history.txt" for the debugger's DBG>, and
// "asm_history.txt" for the assembler's ASM>; console itself for the
// console's mode (""). With no console history file (a test, or no home
// directory), there is none.
func modeHistory(console, mode string) string {
	if console == "" || mode == "" {
		return console
	}

	return filepath.Join(filepath.Dir(console), mode+"_history.txt")
}

// parseVersion is a helper function that parses a version string into its major, minor, and build components.
// The version string is expected to be in the format "major.minor-build". If the version string does not match
// this format, an error message is printed to the console, and the program exits with a status code of 1.
//
// Parameters:
//
//	version (string): The version string to be parsed.
//
// Returns:
//
//	major (int): The major component of the version.
//	minor (int): The minor component of the version.
//	build (int): The build component of the version.
func parseVersion(version string) (major int, minor int, build int) {
	count, err := fmt.Sscanf(version, "%d.%d-%d", &major, &minor, &build)
	if count != 3 || err != nil {
		fmt.Printf("Invalid version string: %s\n", version)
		os.Exit(1)
	}

	return
}
