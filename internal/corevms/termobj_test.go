package corevms

import (
	"bytes"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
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
// TTA1 waits in TTA1's queue. A terminal device with no Terminal is an
// idle unit, as VMS's was in Phase 151's probe (testdata/mu151, T01): a
// write completes, its bytes going nowhere; a timed read ends with
// SS$_TIMEOUT when its time runs out; an untimed one waits until a
// Terminal is added for the device, when it ends with SS$_ABORT. Its
// characteristics can still be sensed. The console's device, TTA0, is
// still the caller's own terminal.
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

	// TTA2 has no line: the write completes with its count.
	text := "mu151 t01 written to tta1"
	wantR0(t, callQIO(t, env, qioArgs{channel: ch2, function: fnWriteVBlk, iosb: iosb, p: [6]uint32{a.str(text), uint32(len(text))}}), ssNormal)

	if st, n, _ := readIOSB(a, iosb); st != ssNormal || n != 25 {
		t.Errorf("TTA2's write: IOSB %d, %d; want SS$_NORMAL, 25", st, n)
	}

	wantR0(t, callQIO(t, env, qioArgs{channel: ch2, function: fnSenseMode, iosb: iosb, p: [6]uint32{buf, 8}}), ssNormal)

	if st, _, _ := readIOSB(a, iosb); st != ssNormal {
		t.Errorf("TTA2's sense mode: IOSB %d, want SS$_NORMAL", st)
	}

	// A timed read waits its 5 seconds, then times out with nothing.
	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	wantR0(t, callQIO(t, env, qioArgs{efn: 5, channel: ch2, function: fnReadVBlk | modTimed, iosb: iosb, p: [6]uint32{buf, 20, 5}}), ssNormal)

	now += seconds(4)
	env.pollEvents()

	if env.PendingIO() != 1 {
		t.Fatal("TTA2's timed read ended before its time")
	}

	now += seconds(2)
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssTimeout) || n != 0 {
		t.Errorf("TTA2's timed read: IOSB %d, %d; want SS$_TIMEOUT, 0", st, n)
	}

	// An untimed read waits until a line comes to TTA2.
	wantR0(t, callQIO(t, env, qioArgs{efn: 6, channel: ch2, function: fnReadVBlk, iosb: iosb, p: [6]uint32{buf, 20}}), ssNormal)
	env.pollEvents()

	if env.PendingIO() != 1 {
		t.Fatal("TTA2's untimed read ended with nobody at the unit")
	}

	env.AddTerminal(NewTerminal("TTA2", &scriptedTerminal{}, &bytes.Buffer{}))

	if st, _, _ := readIOSB(a, iosb); st != uint16(ssAbort) || env.PendingIO() != 0 {
		t.Errorf("TTA2's read when a line came: IOSB %d, pending %d; want SS$_ABORT, none", st, env.PendingIO())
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

// TestTerminal_consoleName: a process's terminal's name is its
// Terminal's (PHASE-141, subtask 5). With the console's device named
// OPA0, process 1 is made on a Terminal OPA0, and its JPI$_TERMINAL, SHOW
// PROCESS's Terminal:, its process-permanent files (and so $GETDVI of
// SYS$COMMAND), OPCOM's operator terminal, and the terminal RMS opens as
// its console are OPA0. TTA0, defined beside it, is a terminal that
// isn't the process's.
func TestTerminal_consoleName(t *testing.T) {
	base, _ := fixture()
	sys := NewSystem(base.cpu, base.mem, base.Devices, base.Mounts)
	sys.SetSysgen(DefaultSysgen())

	if got := sys.ConsoleDevice(); got != "TTA0" {
		t.Fatalf("default console device %q; want TTA0", got)
	}

	sys.SetConsoleDevice("_opa0:")

	if got := sys.ConsoleDevice(); got != "OPA0" {
		t.Fatalf("console device %q; want OPA0", got)
	}

	logicals := lnm.NewDatabase(NominalUIC)
	if err := logicals.DefineProcessNames("_OPA0:"); err != nil {
		t.Fatal(err)
	}

	term := sys.NewConsoleTerminal(nil, &bytes.Buffer{})
	if term.Device() != "OPA0" || sys.Terminal("_OPA0:") != term || sys.Terminal("TTA0") != nil {
		t.Fatalf("console's Terminal %q; want OPA0, in the table, and no TTA0", term.Device())
	}

	env, err := NewEnvironmentOn(sys, logicals, term)
	if err != nil {
		t.Fatal(err)
	}

	defineTestDevice(env, "OPA0", iodev.DeviceClassTT)
	defineTestDevice(env, "TTA0", iodev.DeviceClassTT)
	defineTestDevice(env, "DUA0", iodev.DeviceClassDisk)

	if err := env.OpenTerminalFiles(); err != nil {
		t.Fatal(err)
	}

	if env.Process.Terminal != "OPA0:" {
		t.Errorf("process's terminal %q; want OPA0:", env.Process.Terminal)
	}

	a := newArena(t, env)

	it := item{code: jpiCode(t, "JPI$_TERMINAL"), buflen: 16, buf: a.alloc(16), ret: a.alloc(2)}
	wantR0(t, getjpi(t, env, 0, 0, 0, a.items(it), 0), ssNormal)

	if n, _ := env.mem.LoadWord(env.cpu, it.ret); a.readString(it.buf, n) != "OPA0:" {
		t.Errorf("JPI$_TERMINAL %q; want OPA0:", a.readString(it.buf, n))
	}

	if report := strings.Join(env.ProcessReport(env, "GOVAX", false), "\n"); !strings.Contains(report, "Terminal:           OPA0:") {
		t.Errorf("SHOW PROCESS has no Terminal: OPA0:\n%s", report)
	}

	for _, name := range []string{"SYS$COMMAND", "SYS$OUTPUT", "TT"} {
		if got := dviValues(t, env, a, 0, a.desc(name), "DVI$_DEVNAM"); got[0] != "_OPA0:" {
			t.Errorf("$GETDVI of %s: DVI$_DEVNAM %q; want _OPA0:", name, got[0])
		}
	}

	if e, err := env.Logicals.Translate(lnm.ProcessTableName, "SYS$OUTPUT", lnm.User, 0); err != nil ||
		!strings.Contains(e.Equivalences[0].Value, "_GOVAX$OPA0:") {
		t.Errorf("SYS$OUTPUT = %+v, %v; want the process-permanent file on _GOVAX$OPA0:", e, err)
	}

	if got := env.operatorName(); got != "_GOVAX$OPA0:" {
		t.Errorf("operator terminal %q; want _GOVAX$OPA0:", got)
	}

	for _, c := range []struct {
		device          string
		terminal, owned bool
	}{
		{"OPA0", true, true},
		{"_OPA0:", true, true},
		{"TTA0", true, false},
		{"DUA0", false, false},
		{"NOSUCH", false, false},
	} {
		if terminal, own := env.rmsContext().Devices.(rms.TerminalFinder).TerminalDevice(c.device); terminal != c.terminal || own != c.owned {
			t.Errorf("TerminalDevice(%s) = %v, %v; want %v, %v", c.device, terminal, own, c.terminal, c.owned)
		}
	}

	// A process on a terminal in no table stands for the console, by
	// whatever name the console has.
	child, err := NewEnvironment(sys, logicals, nil, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}

	if child.Process.Terminal != "OPA0:" {
		t.Errorf("stream process's terminal %q; want the console's, OPA0:", child.Process.Terminal)
	}

	if _, own := child.TerminalDevice("OPA0"); !own {
		t.Error("stream process: OPA0 isn't its own terminal")
	}
}

// TestTerminal_interrupts: an interrupt key is noted on the terminal it
// was typed at (PHASE-141, subtask 6), from any goroutine, and the
// scheduler's next look offers it once to the ASTs enabled on channels to
// that terminal, and to no other terminal's. One nobody takes is left
// pending for the terminal's command interpreter. A process on a
// terminal in no table has its channels to TTA0 reach the console's. The
// System's TerminalAttention, when set, is what's offered the key.
func TestTerminal_interrupts(t *testing.T) {
	env, _, a, ch0 := qioFixture(t, "")
	withScheduler(env)

	console := env.NewConsoleTerminal(nil, nil)
	tta1 := NewTerminal("TTA1", nil, &bytes.Buffer{})
	env.AddTerminal(tta1)
	defineTestDevice(env, "TTA1", iodev.DeviceClassTT)

	ch1 := assignCall(t, env, a, "TTA1", uint32(registers.User))

	enableAST(t, env, ch0, fnCtrlCAST, 0x4000, 0, 0)
	enableAST(t, env, ch1, fnCtrlCAST, 0x4100, 1, 0)

	routines := func() []uint32 {
		var r []uint32
		for _, q := range queuedASTs(env) {
			r = append(r, q.routine)
		}

		env.Process.ast.queue = nil

		return r
	}

	// Typed at TTA1, on another goroutine: TTA1's AST, not the console's.
	done := make(chan struct{})

	go func() {
		tta1.Interrupt(AttentionCtrlC)
		close(done)
	}()
	<-done

	env.pollEvents()

	if got := routines(); len(got) != 1 || got[0] != 0x4100 || env.AttentionASTs() != 1 {
		t.Fatalf("queued %X, %d left; want TTA1's AST, the console's left", got, env.AttentionASTs())
	}

	if tta1.PendingInterrupt() != 0 {
		t.Errorf("TTA1 has %#x pending; want the key taken", tta1.PendingInterrupt())
	}

	// A Ctrl/Y nobody takes at TTA1 is left pending, offered only once.
	tta1.Interrupt(AttentionCtrlY)
	env.pollEvents()
	env.pollEvents()

	if got := routines(); len(got) != 0 || env.AttentionASTs() != 1 {
		t.Errorf("queued %X, %d left; want nothing, the console's left", got, env.AttentionASTs())
	}

	if tta1.TakeInterrupt() != AttentionCtrlY || tta1.TakeInterrupt() != 0 {
		t.Error("TTA1's Ctrl/Y wasn't left pending, once")
	}

	// The console's key reaches the AST its process enabled on TTA0,
	// though its own terminal is in no table.
	if !env.AttentionAt(console, env, AttentionCtrlC) {
		t.Fatal("the console's Ctrl/C wasn't taken")
	}

	if got := routines(); len(got) != 1 || got[0] != 0x4000 {
		t.Errorf("queued %X; want the console's AST", got)
	}

	// The System's hook is offered the key, with its terminal.
	var offered *Terminal

	env.TerminalAttention = func(t *Terminal, key byte) bool {
		offered = t

		return key == AttentionCtrlY
	}

	tta1.Interrupt(AttentionCtrlY)
	env.pollEvents()

	if offered != tta1 || tta1.PendingInterrupt() != 0 {
		t.Errorf("hook offered %v, TTA1 pending %#x; want TTA1, taken", offered, tta1.PendingInterrupt())
	}
}
