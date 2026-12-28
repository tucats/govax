package debugger

import (
	"errors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/registers"
)

// processTarget is a process debugger's target (target.go): one process
// with a command interpreter, debugging the image its RUN started. The
// session runs on the interpreter's goroutine, and drives the image as a
// coroutine of the process (machine's processdebug.go): each instruction
// is handed to the engine, which runs it when the scheduler gives the
// process the CPU, the other processes running meanwhile. So the
// machine's run control (a switch, freezing the others, taking the CPU)
// is nothing here: whenever the session runs, the CPU holds its process.
type processTarget struct {
	m    *machine.Machine
	host machine.ProcessDebugHost

	// calls are the registers each CALL at DBG> found, innermost last:
	// the routine's return puts them back (but R0 and R1, its value), so
	// the image goes on from where it stopped.
	calls []savedRegisters
}

// savedRegisters are the general registers and the PSL.
type savedRegisters struct {
	gpr [16]uint32
	psl registers.PSL
}

// ProcessTarget is the target of host's process's debugger, on m.
func ProcessTarget(m *machine.Machine, host machine.ProcessDebugHost) Target {
	return &processTarget{m: m, host: host}
}

func (t *processTarget) Process() *corevms.Environment { return t.host.Process() }

func (t *processTarget) System() bool { return false }

func (t *processTarget) TakeCPU() error { return nil }

func (t *processTarget) BeginRun() func() { return func() {} }

func (t *processTarget) FreezeForStep() func() { return func() {} }

func (t *processTarget) BeginStep() error { return nil }

// StepMachine runs the image's next instruction (and the inner modes'
// after it: a system service is one step, Decision 4).
func (t *processTarget) StepMachine() error { return t.host.Step() }

func (t *processTarget) Mine() bool { return true }

// CallEntry starts the image, the first time: its driver is called as
// the image's outermost call, as RUN calls it. Afterwards it is CALL (or
// EXIT's call of SYS$EXIT) at DBG>, with the image stopped at an
// instruction boundary: the routine is called on the image's stack, its
// registers saved for its return (ReportStop).
func (t *processTarget) CallEntry(addr uint32, args ...uint32) error {
	if !t.host.ImageActive() {
		return t.host.StartImage(addr)
	}

	var saved savedRegisters

	for i := range saved.gpr {
		saved.gpr[i] = t.m.CPU.GPR(registers.Reg(i))
	}

	saved.psl = t.m.CPU.PSL()

	if err := t.m.Engine.CallEntry(addr, args...); err != nil {
		return err
	}

	t.calls = append(t.calls, saved)

	return nil
}

// ReportStop: a call's return is a CALL's, which puts the image's
// registers back, or else the image's own end, which the host records;
// an interrupt key (Ctrl/C, Ctrl/Y) says nothing, the prompt coming back
// alone, as VMS V7.1's debugger did for Ctrl/C during GO (testdata/mu151,
// case D02; Ctrl/Y's unconfirmed); anything else is reported as the
// machine reports it.
func (t *processTarget) ReportStop(err error) error {
	if errors.Is(err, cpu.ErrAttention) {
		return nil
	}

	if !errors.Is(err, cpu.ErrConsoleCallReturned) {
		return t.m.ReportStop(err)
	}

	if n := len(t.calls); n > 0 {
		saved := t.calls[n-1]
		t.calls = t.calls[:n-1]

		for i := registers.R2; i <= registers.PC; i++ {
			t.m.CPU.SetGPR(i, saved.gpr[i])
		}

		// The routine may have ended in another mode ($EXIT's search
		// inward stops in the command interpreter's): the image's PSL
		// comes back, and with it the mode memory's checks are made for.
		t.m.CPU.SetPSL(saved.psl)
		t.m.Mem.InvalidateProtection()

		return nil
	}

	t.host.ImageEnded(t.m.CPU.GPR(registers.R0))

	return nil
}

// InCall: a routine's return is a CALL's while one is open.
func (t *processTarget) InCall() bool { return len(t.calls) > 0 }

// ImageActive is false while a CALL runs: its return isn't the image's.
func (t *processTarget) ImageActive() bool { return t.host.ImageActive() && len(t.calls) == 0 }

func (t *processTarget) ImageStatus() (uint32, bool) { return t.host.ImageStatus() }

func (t *processTarget) EndImage(running bool) error {
	t.calls = nil

	return t.host.EndImage(running)
}

func (t *processTarget) CommandStatus(status uint32) error { return t.host.CommandStatus(status) }

func (t *processTarget) ExitRoutine() (uint32, error) {
	if addr, ok := t.m.P1Stub(t.host.Process(), "SYS$EXIT"); ok {
		return addr, nil
	}

	return 0, errors.New("debugger: the process has no SYS$EXIT")
}
