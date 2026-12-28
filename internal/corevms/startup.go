package corevms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Process startup (docs/planning/PHASE-45 - create and delete process.md,
// subtask 5).
//
// $CREPRC only builds a process (creprc.go). The rest of getting its
// image running happens in the new process itself, the first time the
// scheduler gives it the CPU, as on VMS, where a new process begins in a
// kernel-mode routine of its own that sets it up and calls the image
// activator. In govax that routine is Go: switchTo calls startProcess
// once the CPU holds the new process's context (its address space,
// stacks, and registers, from the PCB $CREPRC wrote), instead of running
// the process's first instruction. startProcess
//
//  1. defines SYS$INPUT, SYS$OUTPUT, and SYS$ERROR in the process's own
//     process table, executive mode, from $CREPRC's input, output, and
//     error (each only if given), a terminal opened as a process-permanent
//     file, with SYS$COMMAND (ppfstart.go);
//  2. has the console activate the image in the process's P0 and write
//     its IMAGE$INIT driver (System.ActivateImage); and
//  3. starts the image as VMS starts one (cpu.Engine.StartImage): in
//     user mode on the process's user stack, with a new PSL, the driver
//     called on a frame that ends the chain of frames. The driver calls
//     $EXIT with the image's status. No exit handler is declared in an
//     inner mode, so $EXIT, its search done, ends the process's image,
//     and the process is deleted, as any process but process 1 is
//     (delete.go).
//
// A process that runs a command interpreter starts in the interpreter's
// code, in supervisor mode on the supervisor stack (startInterpreter).
//
// Its default device and directory were its creator's when it was
// created (Environment.inheritDefaults). If any step fails, for instance
// because the image doesn't exist, the process ends with that failure's
// status, as VMS ends a process whose image can't be activated: the
// failure reaches the creator only through the process's termination
// message (subtask 7).

// Statuses a failed startup ends its process with.
var (
	// rmsFNF is RMS$_FNF, "file not found": the image doesn't exist.
	rmsFNF = vmsdef.Symbols["RMS$_FNF"]

	// rmsPRV is RMS$_PRV: a file the process may not use.
	rmsPRV = vmsdef.Symbols["RMS$_PRV"]

	// ssAbort is SS$_ABORT, for any other failure to activate the image
	// that has no VMS status of its own (a govax-only error).
	ssAbort = vmsdef.Symbols["SS$_ABORT"]
)

// startProcess starts env, a process $CREPRC created, the first time
// the scheduler switches to it (see above). A failure deletes the process
// (DeleteProcess) and isn't an error to the engine: the scheduler sees the
// process is gone and chooses another (Schedule). An error is only for
// what leaves the CPU in no state to continue.
func (sys *System) startProcess(e *cpu.Engine, env *Environment) error {
	st := env.Startup
	env.Startup = nil

	if st != nil {
		env.startupInput = st.Input
	}

	driver, err := env.prepareImage(st)
	if err == nil && driver != 0 {
		// The CPU is in the process's context. The image starts in user
		// mode at the user stack's high end, on a frame of its own.
		err = e.StartImage(driver, 0, UserStackTop, driver+ImageDriverReturn)
	}

	if err != nil {
		status := startupStatus(err)

		if sys.cpu.DebugEnabled(registers.DebugProcess) {
			fmt.Fprintf(sys.cpu.DebugWriter(), "DEBUG(PROCESS): %08X can't start %s: %v (status %08X)\n",
				env.Process.PID, st.Image, err, status)
		}

		env.Process.ExitStatus = status
		sys.DeleteProcess(env)

		return nil
	}

	if sys.cpu.DebugEnabled(registers.DebugProcess) {
		fmt.Fprintf(sys.cpu.DebugWriter(), "DEBUG(PROCESS): %08X starts %s at %08X\n",
			env.Process.PID, st.Image, driver)
	}

	return nil
}

// prepareImage is startProcess's first two steps: env's SYS$ names, then
// its image, activated by the console. It returns the address of the
// procedure that runs the image, its IMAGE$INIT driver.
//
// A process LIB$SPAWN created (st.CLI), or one $CREPRC created to run
// SYS$SYSTEM:LOGINOUT.EXE, runs a command interpreter instead
// (System.Interpreter, cliprocess.go), and LOGINOUT's reads its commands
// from SYS$INPUT. The interpreter is started, which leaves the CPU in its
// code, and the address returned is 0: there is no image to start. An
// empty image name is no file at all: RMS$_FNF. (What VMS does with
// $CREPRC's image omitted is unconfirmed.)
func (env *Environment) prepareImage(st *ProcessStartup) (uint32, error) {
	// RUN (Process)'s image gets its SYS$ names as plain logical names
	// (defineStreamNames); a command interpreter, and any process
	// LIB$SPAWN or a program's $CREPRC made, has its values opened as
	// process-permanent files (ppfstart.go).
	if st.LogicalStreams && st.CLI == nil && !isLoginout(st.Image) {
		if err := env.defineStreamNames(st.Input, st.Output, st.Error); err != nil {
			return 0, err
		}

		return env.activateStartupImage(st)
	}

	if err := env.openProcessFiles(st.Input, st.Output, st.Error, lnm.AttrTerminal, env.openStartupEntry); err != nil {
		return 0, err
	}

	if err := env.shareOutput(st.SharedOutput); err != nil {
		return 0, err
	}

	// A batch job's log is made by its process, as its user (batch.go):
	// one it can't make ends the job, as VMS 7.1 retained a job whose log
	// its user couldn't create with RMS$_PRV (the probe's A.4). NL:, a
	// job's /NOLOG_FILE, may be missing from a system without one.
	if env.batch != nil && !strings.EqualFold(st.Output, "NLA0:") {
		if _, ok := env.permanentEntry("SYS$OUTPUT"); !ok {
			return 0, vmserrors.New(rmsPRV)
		}
	}

	// A batch job's TT is NL:, its input being its command file (VMS
	// 7.1's job showed TT "_NLA0:").
	terminal := st.Input
	if env.batch != nil {
		terminal = "NLA0:"
	}

	// RUN (Process)'s LOGINOUT has TT the input's string, as given, and
	// SYS$DISK in executive mode, as VMS 7.1's L01 had them (the phase
	// 174 doc's A.7, 6); any other process's TT is its input's device.
	if st.LogicalStreams && isLoginout(st.Image) {
		if err := env.sysDiskExecutive(); err != nil {
			return 0, err
		}

		if st.Input != "" {
			if _, err := env.Logicals.Define(lnm.ProcessTableName, "TT", lnm.Executive, 0,
				[]lnm.Equivalence{{Value: st.Input}}); err != nil {
				return 0, err
			}
		}
	} else if err := env.defineTerminalName(terminal); err != nil {
		return 0, err
	}

	if st.CLI != nil || isLoginout(st.Image) {
		return 0, env.startInterpreter(st.CLI)
	}

	return env.activateStartupImage(st)
}

// activateStartupImage is prepareImage's last step for an image: the
// console activates it, with a call to $HIBER first for a process made
// to hibernate (PRC$M_HIBER).
func (env *Environment) activateStartupImage(st *ProcessStartup) (uint32, error) {
	switch {
	case st.Image == "":
		return 0, vmserrors.New(rmsFNF)
	case env.ActivateImage == nil:
		return 0, vmserrors.New(ssUnsupported)
	}

	hibernate := env.Process.CreateFlags&prcHIBER != 0

	return env.ActivateImage(env, st.Image, hibernate)
}

// defineStreamNames defines SYS$INPUT, SYS$OUTPUT, and SYS$ERROR in the
// process's own table, executive mode, as the strings input, output, and
// errorOutput, each only if given, and TT as input's string: what VMS
// 7.1's RUN (Process) gave an image (docs/planning/PHASE-174 - RUN
// process.md, A.7, 1: "NL:", "D01.LOG", with no attributes). Nothing is
// opened and SYS$COMMAND isn't defined: a program's first write to
// SYS$OUTPUT opens the name through RMS (outfile.go), so a file appears
// only when something is written to it.
func (env *Environment) defineStreamNames(input, output, errorOutput string) error {
	if err := env.sysDiskExecutive(); err != nil {
		return err
	}

	for _, n := range []struct{ name, value string }{
		{"SYS$INPUT", input}, {"SYS$OUTPUT", output}, {"SYS$ERROR", errorOutput}, {"TT", input},
	} {
		if n.value == "" {
			continue
		}

		if _, err := env.Logicals.Define(lnm.ProcessTableName, n.name, lnm.Executive, 0,
			[]lnm.Equivalence{{Value: n.value}}); err != nil {
			return err
		}
	}

	return nil
}

// sysDiskExecutive moves SYS$DISK, the creator's, to executive mode, as
// VMS 7.1's RUN (Process) processes had it (the phase 174 doc's A.7, 2
// and 6), where a LIB$SPAWN subprocess's is DCL's, in supervisor mode
// (testdata/ppf71).
func (env *Environment) sysDiskExecutive() error {
	e, err := env.Logicals.Translate(lnm.ProcessTableName, sysDiskName, lnm.User, 0)
	if err != nil || e.Mode == lnm.Executive {
		return nil
	}

	_, _ = env.Logicals.DeleteExact(lnm.ProcessTableName, sysDiskName, e.Mode)

	_, err = env.Logicals.Define(lnm.ProcessTableName, sysDiskName, lnm.Executive, 0, e.Equivalences)

	return err
}

// prcHIBER is PRC$M_HIBER: the new process hibernates before its image
// runs, until another process wakes it ($WAKE).
var prcHIBER = vmsdef.Symbols["PRC$M_HIBER"]

// startupStatus is the status a process whose startup failed with err
// ends with: RMS$_FNF for an image that wasn't found; otherwise the
// first VMS status in err's chain from the system (SS$_) or RMS (RMS$_)
// facility; otherwise SS$_ABORT. (The activator's own errors are
// govax's, with no VMS status to give the creator.)
func startupStatus(err error) uint32 {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if ve, ok := e.(vmserrors.VMSError); ok && ve.Status == vmserrors.RMS_IMAGENOTFOUND {
			return rmsFNF
		}
	}

	for e := err; e != nil; e = errors.Unwrap(e) {
		ve, ok := e.(vmserrors.VMSError)
		if !ok {
			continue
		}

		// A VMS status's facility number is in bits 16-27: 0 for the
		// system, 1 for RMS.
		if facility := ve.Status >> 16 & 0xFFF; facility == 0 || facility == 1 {
			return ve.Status
		}
	}

	return ssAbort
}
