package corevms

import (
	"testing"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
)

// inMode puts the CPU in mode, its previous mode the same.
func inMode(env *Environment, mode registers.AccessMode) {
	psl := env.cpu.PSL()
	psl.SetCurMod(mode)
	psl.SetPrvMod(mode)
	env.cpu.SetPSL(psl)
}

// $DCLCMH declares the handler of the caller's mode, user or supervisor,
// writing the one it replaces to prvhnd; an inner mode is SS$_IVSSRQ, a
// prvhnd it can't write SS$_ACCVIO with nothing changed; type 1 is the
// compatibility mode handler, never a change mode one; image rundown
// forgets the user-mode handler and keeps the supervisor-mode one.
func TestDclcmh(t *testing.T) {
	env, _ := fixture()
	const prvhnd = 0x3000

	inMode(env, registers.User)

	if r0, _ := serviceSysDclcmh(env, []uint32{0x1234, prvhnd, 0}); r0 != ssNormal || env.ChangeModeHandler(registers.User) != 0x1234 {
		t.Fatalf("user: R0 %08X, handler %#x", r0, env.ChangeModeHandler(registers.User))
	}

	if r0, _ := serviceSysDclcmh(env, []uint32{0x5678, prvhnd, 0}); r0 != ssNormal {
		t.Fatalf("user again: R0 %08X", r0)
	}

	if prev, _ := env.mem.LoadLongword(env.cpu, prvhnd); prev != 0x1234 {
		t.Errorf("prvhnd %#x, want the first handler, 0x1234", prev)
	}

	if r0, _ := serviceSysDclcmh(env, []uint32{0x9999, 0xFFFFFFF0, 0}); r0 != ssAccVio || env.ChangeModeHandler(registers.User) != 0x5678 {
		t.Errorf("unwritable prvhnd: R0 %08X, handler %#x; want SS$_ACCVIO, unchanged", r0, env.ChangeModeHandler(registers.User))
	}

	if r0, _ := serviceSysDclcmh(env, []uint32{0x7000, 0, 1}); r0 != ssNormal || env.ChangeModeHandler(registers.User) != 0x5678 {
		t.Errorf("type 1: R0 %08X, change mode handler %#x; want it unchanged", r0, env.ChangeModeHandler(registers.User))
	}

	inMode(env, registers.Supervisor)

	if r0, _ := serviceSysDclcmh(env, []uint32{0x2222, 0, 0}); r0 != ssNormal || env.ChangeModeHandler(registers.Supervisor) != 0x2222 {
		t.Errorf("supervisor: R0 %08X, handler %#x", r0, env.ChangeModeHandler(registers.Supervisor))
	}

	for _, mode := range []registers.AccessMode{registers.Kernel, registers.Executive} {
		inMode(env, mode)

		if r0, _ := serviceSysDclcmh(env, []uint32{0x3333, 0, 0}); r0 != ssIvSsRq {
			t.Errorf("mode %v: R0 %08X, want SS$_IVSSRQ", mode, r0)
		}
	}

	env.cancelUserChangeMode()

	if env.ChangeModeHandler(registers.User) != 0 || env.ChangeModeHandler(registers.Supervisor) != 0x2222 {
		t.Errorf("after rundown: user %#x, supervisor %#x; want 0 and 0x2222",
			env.ChangeModeHandler(registers.User), env.ChangeModeHandler(registers.Supervisor))
	}
}

// $SETSFM sets the caller's mode's bit alone, returning what it was.
func TestSetsfm(t *testing.T) {
	env, _ := fixture()
	inMode(env, registers.User)

	for i, tt := range []struct {
		enable uint32
		want   uint32
	}{{1, ssWasClrStatus}, {1, ssWasSetStatus}, {0, ssWasSetStatus}, {0, ssWasClrStatus}} {
		if r0, _ := serviceSysSetsfm(env, []uint32{tt.enable}); r0 != tt.want {
			t.Errorf("call %d: R0 %08X, want %08X", i, r0, tt.want)
		}
	}

	inMode(env, registers.Supervisor)
	_, _ = serviceSysSetsfm(env, []uint32{1})

	if env.FailureExceptions(registers.User) || !env.FailureExceptions(registers.Supervisor) {
		t.Error("supervisor's $SETSFM changed another mode's bit")
	}
}

// failureException raises SS$_SSFAIL only for an error or severe status, in
// a mode with the exceptions enabled, from a service that changes mode.
func TestFailureException_which(t *testing.T) {
	env := conditionFixture(t)
	inMode(env, registers.User)
	env.Process.failureExceptions[registers.User] = true

	for _, tt := range []struct {
		name   string
		status uint32
		want   bool
	}{
		{"SYS$ASSIGN", ssNormal, false},
		{"SYS$ASSIGN", 0x908, false}, // SS$_NOSUCHDEV, a warning
		{"SYS$FAO", ssAccVio, false}, // runs in the caller's mode
		{"SYS$GETTIM", ssAccVio, true},
	} {
		env.Process.conditions = nil

		if got := env.failureException(tt.name, 0x7FFEDE00, tt.status); got != tt.want {
			t.Errorf("%s returning %08X: signaled %v, want %v", tt.name, tt.status, got, tt.want)
		}
	}

	d := env.Process.conditions[0]
	if words, err := env.sigWords(d); err != nil || len(words) != 4 || words[0] != ssSSFail ||
		words[1] != ssAccVio || words[2] != 0x7FFEDE04 {
		t.Errorf("signal array %08X (%v), want SS$_SSFAIL, the status, the entry's RET, the PSL", words, err)
	}
}

// TestSetChangeModeHandler: a command interpreter declares its
// supervisor-mode change mode handler from Go, and a program's $DCLCMH
// from user mode neither sees nor replaces it.
func TestSetChangeModeHandler(t *testing.T) {
	env, _ := fixture()
	c := env.cpu

	env.SetChangeModeHandler(registers.Supervisor, 0x80001234)
	env.SetChangeModeHandler(registers.Kernel, 0x5555) // no such handler: ignored

	if got := env.ChangeModeHandler(registers.Supervisor); got != 0x80001234 {
		t.Fatalf("the supervisor-mode handler is %#x, want 0x80001234", got)
	}

	if got := env.ChangeModeHandler(registers.Kernel); got != 0 {
		t.Errorf("kernel mode has a change mode handler, %#x", got)
	}

	// $DCLCMH from user mode: the previous handler it reports is user
	// mode's (none), and the handler it declares is CHMU's.
	c.SetPSL(modePSL(registers.User))

	const prev = 0x2000

	putLongword(t, env, prev, 0xFFFFFFFF)

	if st, err := serviceSysDclcmh(env, []uint32{0x3000, prev, 0}); err != nil || st != ssNormal {
		t.Fatalf("$DCLCMH = %#x, %v", st, err)
	}

	if got, _ := env.mem.LoadLongword(c, prev); got != 0 {
		t.Errorf("$DCLCMH from user mode reports a previous handler of %#x, want 0", got)
	}

	if s, u := env.ChangeModeHandler(registers.Supervisor), env.ChangeModeHandler(registers.User); s != 0x80001234 || u != 0x3000 {
		t.Errorf("handlers: supervisor %#x, user %#x; want 0x80001234 and 0x3000", s, u)
	}

	// Image rundown forgets the user-mode handler and keeps the
	// supervisor-mode one.
	env.cancelUserChangeMode()

	if s, u := env.ChangeModeHandler(registers.Supervisor), env.ChangeModeHandler(registers.User); s != 0x80001234 || u != 0 {
		t.Errorf("after rundown: supervisor %#x, user %#x; want 0x80001234 and 0", s, u)
	}
}

// TestExitFromChangeMode: the trap's frame is rewritten so that the
// handler's REI leaves the image at its exit, in user mode with no flag.
func TestExitFromChangeMode(t *testing.T) {
	env, _ := fixture()
	c := env.cpu

	const frame = 0x6000

	putLongword(t, env, frame, 0x50)         // the change mode code
	putLongword(t, env, frame+4, 0x4321)     // the PC after the CHMS
	putLongword(t, env, frame+8, 0x03C0001F) // the image's PSL, flags set

	if err := env.ExitFromChangeMode(frame, 0x5000); err != nil {
		t.Fatal(err)
	}

	code, _ := env.mem.LoadLongword(c, frame)
	pc, _ := env.mem.LoadLongword(c, frame+4)
	psl, _ := env.mem.LoadLongword(c, frame+8)

	if code != 0x50 || pc != 0x5000 || psl != 0x03C00000 {
		t.Errorf("the frame: code %#x, PC %#x, PSL %08X; want 0x50, 0x5000, 03C00000", code, pc, psl)
	}

	if err := env.ExitFromChangeMode(0xFFFFFF00, 0x5000); err == nil {
		t.Error("a frame at no memory was written")
	}
}

// TestEngineError_changeMode: a shim's ChangeModeRequest becomes the
// engine's ChangeModeTrap.
func TestEngineError_changeMode(t *testing.T) {
	err := EngineError(&ChangeModeRequest{Mode: registers.Supervisor, Code: 0x50})

	trap, ok := err.(*cpu.ChangeModeTrap)
	if !ok || trap.Mode != registers.Supervisor || trap.Code != 0x50 {
		t.Errorf("EngineError = %#v, want a supervisor-mode ChangeModeTrap with code 0x50", err)
	}
}
