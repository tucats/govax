package corevms

import (
	"bytes"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
)

// TestTerminal_console: the console's Terminal is in the System's table
// as TTA0, found by any spelling of its name; the process made on it
// reads its input and writes its output through it; a subprocess $CREPRC
// makes shares it, and one made with streams of its own has a Terminal in
// no table.
func TestTerminal_console(t *testing.T) {
	base, _ := fixture()
	sys := NewSystem(base.cpu, base.mem, base.Devices, base.Mounts)
	sys.SetSysgen(DefaultSysgen())

	var out bytes.Buffer

	term := sys.NewConsoleTerminal(strings.NewReader("HELLO\r"), &out)
	if term.Device() != "TTA0" {
		t.Fatalf("console's device %q; want TTA0", term.Device())
	}

	for _, name := range []string{"TTA0", "_TTA0:", "tta0:"} {
		if got := sys.Terminal(name); got != term {
			t.Errorf("Terminal(%q) = %p; want the console's, %p", name, got, term)
		}
	}

	if got := sys.Terminal("TTB0"); got != nil {
		t.Errorf("Terminal(TTB0) = %p; want none", got)
	}

	env, err := NewEnvironmentOn(sys, base.Logicals, term)
	if err != nil {
		t.Fatal(err)
	}

	if env.Terminal() != term {
		t.Fatalf("process 1's terminal %p; want the console's, %p", env.Terminal(), term)
	}

	env.writeConsole("$ ")

	if line, ok := readTerminalLine(env, 80); !ok || line != "HELLO" {
		t.Errorf("read %q, %v; want HELLO, true", line, ok)
	}

	if out.String() != "$ " {
		t.Errorf("console output %q; want %q", out.String(), "$ ")
	}

	child, err := newSubprocessOn(env, env.terminal)
	if err != nil {
		t.Fatal(err)
	}

	if child.Terminal() != term {
		t.Errorf("subprocess's terminal %p; want its owner's, %p", child.Terminal(), term)
	}

	own, err := NewSubprocess(env, nil, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}

	if own.Terminal() == nil || own.Terminal() == term || own.Terminal().Device() != "" {
		t.Errorf("subprocess with its own streams: terminal %+v; want one of its own, in no table", own.Terminal())
	}
}

// TestTerminal_none: a process made with no streams has no terminal; its
// writes go nowhere and its reads find the end of the input.
func TestTerminal_none(t *testing.T) {
	base, _ := fixture()

	env, err := NewEnvironment(base.System, base.Logicals, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if env.Terminal() != nil {
		t.Fatalf("terminal %+v; want none", env.Terminal())
	}

	env.writeConsole("lost")

	if line, ok := readTerminalLine(env, 80); ok || line != "" {
		t.Errorf("read %q, %v; want the end of the input", line, ok)
	}

	if env.TerminalBuffer() != nil {
		t.Error("TerminalBuffer of no terminal: want nil")
	}
}

// TestTerminal_channels: a channel reaches its device's Terminal
// (PHASE-141, subtask 4). A write to TTA1 goes to TTA1's output and a
// read takes TTA1's input, not the caller's console's; a pending read of
// TTA1 waits in TTA1's queue. A terminal device with no Terminal is
// offline: a read or write is SS$_DEVOFFLINE, while its characteristics
// can still be sensed. The console's device, TTA0, is still the caller's
// own terminal.
func TestTerminal_channels(t *testing.T) {
	env, console, a, ch0 := qioFixture(t, "")
	withScheduler(env)

	keys := &scriptedTerminal{}

	var out1 bytes.Buffer

	tta1 := NewTerminal("TTA1", keys, &out1)
	env.AddTerminal(tta1)
	defineTestDevice(env, "TTA1", iodev.DeviceClassTT)
	defineTestDevice(env, "TTA2", iodev.DeviceClassTT)

	ch1 := assignCall(t, env, a, "TTA1", uint32(registers.User))
	ch2 := assignCall(t, env, a, "TTA2", uint32(registers.User))

	write := func(ch uint32, text string) uint32 {
		return callQIO(t, env, qioArgs{channel: ch, function: fnWriteVBlk, p: [6]uint32{a.str(text), uint32(len(text))}})
	}

	wantR0(t, write(ch1, "one"), ssNormal)
	wantR0(t, write(ch0, "zero"), ssNormal)

	if out1.String() != "one" || console.String() != "zero" {
		t.Errorf("TTA1's output %q, the console's %q; want one, zero", out1.String(), console.String())
	}

	// A read of TTA1 waits in TTA1's queue, and the console's has none.
	iosb, buf := a.alloc(8), a.alloc(20)
	wantR0(t, callQIO(t, env, qioArgs{efn: 4, channel: ch1, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 20}}), ssNormal)

	if len(tta1.queue) != 1 || len(env.terminal.queue) != 0 {
		t.Fatalf("queues: TTA1 %d, console %d; want the read on TTA1's", len(tta1.queue), len(env.terminal.queue))
	}

	keys.typeIn("typed\r")
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != ssNormal || n != 5 || a.readString(buf, 5) != "typed" {
		t.Errorf("TTA1's read: %d, %d, %q; want SS$_NORMAL, 5, typed", st, n, a.readString(buf, 5))
	}

	// TTA2 has no line.
	wantR0(t, write(ch2, "lost"), ssDevOffline)
	wantR0(t, callQIO(t, env, qioArgs{channel: ch2, function: fnReadVBlk, p: [6]uint32{buf, 20}}), ssDevOffline)
	wantR0(t, callQIO(t, env, qioArgs{channel: ch2, function: fnSenseMode, iosb: iosb, p: [6]uint32{buf, 8}}), ssNormal)

	if st, _, _ := readIOSB(a, iosb); st != ssNormal {
		t.Errorf("TTA2's sense mode: IOSB %d, want SS$_NORMAL", st)
	}
}

// TestTerminal_attached: a terminal belongs to the job whose master was
// made on it, and is attached to the process that job's holder names: the
// master, a subprocess a SPAWN gives it to, and nobody once the master
// is gone.
func TestTerminal_attached(t *testing.T) {
	base, _ := fixture()
	sys := NewSystem(base.cpu, base.mem, base.Devices, base.Mounts)
	sys.SetSysgen(DefaultSysgen())

	term := sys.NewConsoleTerminal(nil, &bytes.Buffer{})

	env, err := NewEnvironmentOn(sys, base.Logicals, term)
	if err != nil {
		t.Fatal(err)
	}

	if term.owner != env.Process.Job || term.Attached(sys) != env {
		t.Fatalf("owner %p, attached %p; want process 1's job, process 1", term.owner, term.Attached(sys))
	}

	child, err := newSubprocessOn(env, env.terminal)
	if err != nil {
		t.Fatal(err)
	}

	if term.owner != env.Process.Job {
		t.Error("a subprocess took the terminal's ownership")
	}

	env.giveTerminal(child)

	if term.Attached(sys) != child {
		t.Errorf("attached %p after the SPAWN; want the subprocess, %p", term.Attached(sys), child)
	}

	sys.endJob(env)

	if term.owner != nil || term.Attached(sys) != nil {
		t.Errorf("after the master's end: owner %p, attached %p; want none", term.owner, term.Attached(sys))
	}
}
