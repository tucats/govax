package console

import (
	"io"
	"time"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/machine"
)

// Console is the govax interactive monitor's machine-facing state: the
// instantiated CPU/Memory/Engine (nil until an INIT command creates them,
// matching the C source's vax_init flag), the symbol table, the console's
// own radix/deposit-address/verbosity settings, and breakpoints — the Go
// equivalent of vax.console's fields in reference/eVAX/eVAX/Headers/vax.h,
// minus everything owned by a later phase (device state, RTL/microkernel
// validity, the assembler's own settings).
type Console struct {
	// Machine is the emulated system (vaxmachine.go).
	*machine.Machine

	// Interpreter is the DCL (interpreter.go).
	*dclshell.Interpreter

	// Dispatcher backs XFC$CONSOLE_CMD (a running VAX program asking the
	// console to execute a command line on its behalf). Unlike Engine/RTL,
	// this isn't created by Init/Zero — a Dispatcher needs the DCL grammar
	// and help text (main.go's own startup sequence), which Console
	// itself knows nothing about — so it's nil until whoever constructs
	// both (see main.go) assigns it explicitly. XFC$CONSOLE_CMD
	// reports failure if this is still nil.
	Dispatcher *Dispatcher

	// commandLineErr is the failure of the one-shot command given on
	// govax's command line (RunCommandLine), which ends the
	// session; read via CommandLineErr.
	commandLineErr error

	// ScreenSize, when set, gives the screen's height in lines and width
	// in columns (0 if unknown) for paged output (TYPE/PAGE, page.go),
	// instead of asking the terminal. Tests set it; nil asks Out.
	ScreenSize func() (height, width int)

	// HostLibrary is the host directory LINK and MACRO look in for
	// IMAGELIB.OLB, STARLET.OLB, shareable images, and STARLET.MLB when
	// SYS$LIBRARY and SYS$SHARE don't lead to them (internal/console/
	// syslib.go). Empty means the vax.library setting's.
	HostLibrary string

	// runCommandLine is RunCommandLine, taken when govax's one-shot
	// command runs, for that command's RUN to give its image.
	runCommandLine string

	// InitTime is the initialization time for the console.
	InitTime time.Duration

	// sysDebugTerminal is the operator's process while a multiuser
	// system's SYSDEBUG runs (runSystemDebugger): the debugger's terminal
	// reads, HELP's responses among them, are made there, the machine
	// frozen. sysDebugRecall is the session's DBG> lines, which the
	// terminal's recall keys go through.
	sysDebugTerminal *corevms.Environment
	sysDebugRecall   []string
}

// New returns a Console with no machine allocated yet: INIT/VAX
// (machine.Machine.Init) must run before most commands will work.
// cmd/govax makes a small one at once, and STARTUP.COM the real one.
func New(out io.Writer) *Console {
	m := machine.NewMachine(out)
	c := &Console{Machine: m, Interpreter: dclshell.NewInterpreter(m, out)}

	// RUN looks for a shareable image in the host library directory LINK
	// and MACRO use (HostLibrary, or else the settings).
	m.Hooks.LibraryDir = func() string { return c.cmd().HostLibraryDir() }

	// AUTHORIZE's HELP reads SYS$HELP:UAFHELP.HLB, or govax's own copy.
	c.AuthorizeHelp = func() (help.Library, error) { return c.cmd().UAFHelpLibrary(bootdata.UAFHelpLibrary) }

	// SYSMAN's HELP reads SYS$HELP:SYSMANHELP.HLB, or govax's own copy.
	c.SysmanHelp = func() (help.Library, error) {
		return c.cmd().OpenHelpLibrary("SYS$HELP:SYSMANHELP", bootdata.SysmanHelpLibrary)
	}
	c.CommandContext = c.cmd
	c.DiskquotaHelp = func() (help.Library, error) {
		return c.cmd().OpenHelpLibrary("SYS$HELP:DISKQUOTAHELP", bootdata.DiskquotaHelpLibrary)
	}
	c.SystemDebugger = c.runSystemDebugger

	// $MOUNT and $DISMOU run the mount engine on the calling process
	// (docs/planning/PHASE-193 - mount services.md, Decision 2).
	m.Hooks.Volumes = volumeServices{c}

	// A terminal script's ATTACH REEL and DETACH REEL load the tape
	// drives as the host's --attach does (hostReels).
	m.Hooks.Reels = hostReels{c}

	// The vault loads drives through the console's commands, as the
	// host's --attach does (vaultLoader).
	m.Hooks.Vault = vaultLoader{c}

	return c
}
