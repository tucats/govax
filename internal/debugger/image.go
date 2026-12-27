package debugger

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the debugger's side of RUN (docs/planning/PHASE-42 - debugger
// package.md, subtask 5): starting an image under the debugger, and what the
// debugger does when that image ends or fails.
//
// A little VMS background for readers new to it. RUN loads an *image* (an
// executable file, .EXE) into memory and starts it. If the image was linked
// with /DEBUG, or the user typed RUN/DEBUG, VMS starts the *debugger*
// first, and the debugger stops the program at its first instruction so
// the user can set breakpoints before any of it runs. govax's RUN builds
// a small driver routine that calls the image's main routine (see
// console/run.go), so "starting the image" here means running that driver
// until the program reaches the main routine's first instruction.
//
// Two events end an image's life, and the debugger watches for both:
//
//   - The image *exits*, which on VMS is the $EXIT system service, called
//     by the program or, when its main routine returns, by the driver.
//     The debugger reports the exit status and stays open, so the user can
//     still examine the program's data; GO and STEP then have nothing to
//     run.
//   - A *condition* (VMS's word for an error or exception, such as an
//     access violation) isn't handled by any of the program's condition
//     handlers. VMS's catch-all handler would print the condition's
//     message and end the image. The debugger breaks first, so the user
//     can see where it happened.

// startImage runs an image the console has loaded, under the debugger: it
// shows the debugger's start-up messages, runs the driver (and with it any
// shareable image's initialization routines) until the program is about to
// execute its main routine's first instruction, and stops there.
func (d *Debugger) startImage(a machine.Activation) (runOutcome, error) {
	d.openImage(a.Language, a.Module)

	// The program stops at its first instruction without a message: this
	// breakpoint is the debugger's own, not one the user set.
	start := &Breakpoint{Kind: BreakAddress, Addr: *a.StopAt, Temporary: true, Quiet: true}
	d.Breakpoints = append(d.Breakpoints, start)

	defer d.removeBreakpointPtr(start)

	outcome, err := d.callRun(*a.Addr, false, nil, false)
	if outcome == runEnded {
		// The image ended before it reached its main routine (or stopped
		// being a program the debugger can follow): nothing to debug.
		d.imageDebug = false
	} else {
		// Stopped at the main routine: its module is the one whose
		// symbols the debugger starts with.
		d.seedModules()
	}

	return outcome, err
}

// openImage begins a session on an image: the banner, the language and
// module it starts in, and the session's image state.
func (d *Debugger) openImage(language, module string) {
	d.Machine.ForgetSources()
	d.fortranTables = nil
	d.pliTables = nil

	c := d.Machine

	// VMS shows its version banner, a blank line, and then the language
	// and module of the main routine. govax shows its own banner, since
	// the debugger isn't VMS's.
	c.Printf("\n         GOVAX DEBUG\n\n")
	c.Printf("%%%s\n", vmserrors.New(vmserrors.DBG_INITIAL, language, module))

	// The language sets the radix numbers are typed and shown in, and how
	// a name with a period reads.
	// It is the session's language from then on, wherever the PC goes,
	// until SET LANGUAGE (VMS 7.1's SHOW LANGUAGE at an exception break,
	// testdata/dbg113's DBG113X).
	d.language = strings.ToUpper(language)
	d.useLanguage(language)

	d.imageDebug = true
	d.imageExited = false
	d.pendingReturns = nil
	d.symbolsSet = nil

	// A new session starts with the main image's symbols set, as each
	// RUN of VMS's debugger does: an earlier session's SET IMAGE is gone
	// (testdata/rtl175's D03 follows D02's SET IMAGE MTHRTL).
	d.imageName = ""
}

// resumeImage opens the session on an image already running, stopped
// where a Ctrl/Y interrupted it (ActivateResume, DEBUG after Ctrl/Y):
// nothing runs, and the language and module are those of the module the
// PC is in, if the image has debug symbols for it, else MACRO and no
// module (unconfirmed: what VMS's debugger shows when it is brought in
// this way). The session's symbols are that module's.
func (d *Debugger) resumeImage() {
	pc := d.Machine.CPU.GPR(registers.PC)
	language, module := "MACRO", ""

	if p := d.Machine.DebugProgramAt(pc); p != nil {
		if m, ok := p.ModuleAt(pc); ok {
			language, module = machine.LanguageName(m.Language), m.Name
		}
	}

	d.openImage(language, module)
	d.seedModules()
	d.active = true
}

// languageRadixOf is the radix the debugger starts in for a program in
// language: decimal for FORTRAN (dun72.dlg: "input radix : decimal"),
// hexadecimal for MACRO and the rest (unconfirmed for languages govax has
// no images of).
func languageRadixOf(language string) int {
	if language == "FORTRAN" || language == "PLI" {
		return 10 // PL/I's "decimal (the default)", the Debugger Manual's E.10
	}

	return 16
}

// onUnhandled is the console's report that a condition no handler
// continued is about to be given to VMS's catch-all handler (the
// machine.Machine.OnUnhandled hook). While an image runs under the
// debugger, it takes the condition: the run loop sees it pending after
// the instruction that raised it and stops. Outside that (a plain GO of
// kernel code, an image run with /NODEBUG), the catch-all acts as it
// always has.
func (d *Debugger) onUnhandled(u machine.UnhandledException) bool {
	if !d.imageDebug || d.unhandled != nil {
		return false
	}

	d.unhandled = &u

	return true
}

// unhandledBreak reports whether a condition was left unhandled by the
// instruction just executed, and if so says so, as the VMS debugger does:
//
//	break on unhandled exception at SUB\ROUTINE\%LINE 12
//
// "at" names the instruction that raised a hardware exception; "preceding"
// names the instruction after the call that signaled one with LIB$SIGNAL,
// since that is as far as the program had got. The program stays paused
// where it is; GO lets VMS's catch-all handler finish with it.
func (d *Debugger) unhandledBreak() bool {
	u := d.unhandled
	if u == nil {
		return false
	}

	d.unhandled = nil
	d.setException(u)

	// The condition's message, which the catch-all left to the debugger.
	for _, line := range u.Message {
		d.Machine.Printf("%s\n", line)
	}

	// A severe condition (not a LIB$STOP) goes on when the program does,
	// with a warning (confromexc).
	d.severeHeld = u.Condition&7 == 4 && !u.Stop

	where := "at"
	if u.Preceding {
		where = "preceding"
	}

	d.Machine.Printf("break on unhandled exception %s %s\n", where, d.conditionLocation(u))
	d.showSource(u.PC)

	return true
}

// confromexc is the warning GO and STEP give, as VMS 7.1's debugger
// does, when the program goes on from a break on an unhandled severe
// condition, which the catch-all then continues (testdata/trace73's
// TRUNH).
func (d *Debugger) confromexc() {
	if d.severeHeld {
		d.severeHeld = false
		d.Machine.Printf("%%%s\n", vmserrors.New(vmserrors.DBG_CONFROMEXC))
	}
}

// imageExit handles a run that ended because the image exited: it shows
// the exit status (the program's R0 at $EXIT's return, which the driver
// leaves there), and keeps the session open with nothing left to run.
// ok is false when err isn't an image exit (or this run is a condition
// handler's call, nested inside the image's own run, which returns the
// same way but doesn't end the image).
func (d *Debugger) imageExit(err error) (ok bool) {
	c := d.Machine

	if !d.imageDebug || d.running != 1 || !d.target.ImageActive() || !errors.Is(err, cpu.ErrConsoleCallReturned) {
		return false
	}

	status := c.CPU.GPR(registers.R0)

	// The status's own message line keeps its percent sign: VMS shows
	// "is '%SYSTEM-S-NORMAL, normal successful completion'".
	if !d.quietExit {
		c.Printf("%%%s\n", vmserrors.New(vmserrors.DBG_EXITSTATUS, c.StatusText(status)))
	}

	d.imageDebug = false
	d.imageExited = true

	// The program has no program counter left (the VMS debugger's .PC is 0,
	// and EXAMINE/INSTRUCTION .PC is %DEBUG-E-NOACCESSR at address 0).
	c.CPU.SetGPR(registers.PC, 0)

	// A STEP/RETURN waiting for a frame of the image is moot now.
	d.pendingReturns = nil

	return true
}

// requireProgram is the check GO and STEP make before running from the
// current PC: after the image has exited there is no program to run. The
// VMS debugger says so with %DEBUG-E-BADSTARTPC, showing PC 0 as it has
// no program counter left.
func (d *Debugger) requireProgram() error {
	if d.imageExited {
		return vmserrors.New(vmserrors.DBG_BADSTARTPC, uint32(0))
	}

	return nil
}

// conditionLocation is where condition u happened, as an exception break
// words it: an exception at a routine's first instruction, the one after
// its entry mask, is "at routine NAME", as a breakpoint there is
// (testdata/rtl175's D03: "break on exception at routine TB175\FAULT");
// anywhere else, exceptionLocation.
func (d *Debugger) conditionLocation(u *machine.UnhandledException) string {
	if !u.Preceding && u.PC >= 2 && d.Machine.RoutineEntry(u.PC-2) {
		return "routine " + d.locationText(u.PC-2)
	}

	return d.exceptionLocation(u.PC)
}

// exceptionLocation is where a break on an exception happened. While steps
// are by instruction (SET STEP INSTRUCTION) VMS adds the instruction there
// ("... preceding DBGCMD\START\%LINE 48: PUSHAQ   L^00000230"); by line it
// doesn't. The one probe that shows it (step.dlg) was by instruction, and
// no probe of a break at an address was, so the rule is applied to the
// exception breaks alone (unconfirmed for the others).
func (d *Debugger) exceptionLocation(pc uint32) string {
	where := d.locationText(pc)

	if d.stepDefaults.byInstruction {
		where += ": " + d.instructionAt(pc)
	}

	return where
}
