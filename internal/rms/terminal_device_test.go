package rms

import (
	"testing"

	"github.com/tucats/ods2/filespec"
)

// opa0Devices is a DeviceOpener for a process whose terminal is OPA0, on
// a system that also has a terminal TTA0: a TerminalFinder, and no
// record devices.
type opa0Devices struct{}

func (opa0Devices) OpenRecordDevice(string, byte) (RecordDevice, bool, uint32) {
	return nil, false, 0
}

func (opa0Devices) TerminalDevice(device string) (terminal, own bool) {
	switch device {
	case "OPA0":
		return true, true
	case "TTA0":
		return true, false
	}

	return false, false
}

// TestTerminalDevice_fromTheSystem: which device is the process's
// terminal is the system's to say (PHASE-141, subtask 5). With OPA0 the
// process's terminal, SYS$OPEN of OPA0: binds the console and SYS$OPEN
// of TTA0:, another terminal, doesn't; $RENAME refuses either name, as it
// refuses any terminal: no file to find as the old name (RMS$_FNF, as on
// VMS, PHASE-151's probe), RMS$_IOP as the new one. With nothing to ask,
// the terminal is TTA0.
func TestTerminalDevice_fromTheSystem(t *testing.T) {
	open := func(name string) (uint32, bool) {
		t.Helper()

		ctx := newCreateFixture(t, true).ctx
		ctx.Devices = opa0Devices{}

		newFAB(t, ctx, name)
		putByte(t, ctx, testFabAddr+fabFAC, facGet)

		r0, err := SysOpen(ctx, []uint32{testFabAddr})
		if err != nil {
			t.Fatalf("SysOpen(%s): %v", name, err)
		}

		h, ok := ctx.Files.Lookup(readWord(t, ctx, testFabAddr+fabIFI))

		return r0, ok && h.IsConsole()
	}

	if r0, console := open("_OPA0:"); r0 != rmsNormal || !console {
		t.Errorf("OPA0: r0 %#x, console %v; want RMS$_NORMAL, the console", r0, console)
	}

	if r0, console := open("TTA0:"); r0 == rmsNormal || console {
		t.Errorf("TTA0: r0 %#x, console %v; want a failure, no console", r0, console)
	}

	f := newCreateFixture(t, true)
	f.ctx.Devices = opa0Devices{}

	for _, device := range []string{"OPA0", "TTA0"} {
		if st := checkRenameSpec(f.ctx, filespec.Spec{Device: device, Name: "X"}, rmsFileNotFound); st != rmsFileNotFound {
			t.Errorf("$RENAME from %s: %#x; want RMS$_FNF", device, st)
		}

		if st := checkRenameSpec(f.ctx, filespec.Spec{Device: device, Name: "X"}, rmsInvalidOperation); st != rmsInvalidOperation {
			t.Errorf("$RENAME to %s: %#x; want RMS$_IOP", device, st)
		}
	}

	if st := checkRenameSpec(f.ctx, filespec.Spec{Device: "DUA0", Name: "X"}, rmsFileNotFound); st != 0 {
		t.Errorf("$RENAME on DUA0: %#x; want 0", st)
	}

	plain := newCreateFixture(t, true)

	if terminal, own := plain.ctx.terminalDevice("_TTA0:"); !terminal || !own {
		t.Errorf("no TerminalFinder: TTA0 terminal %v, own %v; want both", terminal, own)
	}

	if terminal, own := plain.ctx.terminalDevice("OPA0"); terminal || own {
		t.Errorf("no TerminalFinder: OPA0 terminal %v, own %v; want neither", terminal, own)
	}
}
