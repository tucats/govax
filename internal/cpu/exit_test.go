package cpu

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/registers"
)

// p1Stub writes a P1-vector-style service stub at addr: an empty entry
// mask, then XFC with selector XFC$P1VECTOR.
func p1Stub(t *testing.T, e *Engine, addr uint32) {
	t.Helper()
	putBytes(t, e.cpu, e.mem, addr, 0x00, 0x00, 0xFC, xfcP1Vector)
}

// TestXfcServiceCallCallsProcedure: a service answering with a
// *ServiceCall has the routine called as CALLG ArgList, Routine would,
// with the XFC as the return address and R0 left alone. The routine's RET
// lands back on the XFC.
func TestXfcServiceCallCallsProcedure(t *testing.T) {
	e := newEngine()
	c := e.cpu

	const (
		stub    = 0x1000
		routine = 0x2000
		argList = 0x8F00
	)

	p1Stub(t, e, stub)
	putBytes(t, c, e.mem, routine, 0x00, 0x00, 0x04) // entry mask, RET

	c.SetGPR(registers.PC, stub+2) // at the XFC, as after CALLS to the stub
	c.SetGPR(registers.SP, 0x9000)
	c.SetGPR(registers.R0, 0x55)

	e.SetSystemServices(&fakeServices{serviceHandled: true, serviceErr: &ServiceCall{Routine: routine, ArgList: argList}})

	if err := e.Step(); err != nil {
		t.Fatal(err)
	}

	if c.GPR(registers.PC) != routine+2 || c.GPR(registers.AP) != argList {
		t.Errorf("after the XFC: PC=%#x AP=%#x, want the routine (%#x) with AP at the argument list (%#x)",
			c.GPR(registers.PC), c.GPR(registers.AP), routine+2, argList)
	}

	if c.GPR(registers.R0) != 0x55 {
		t.Errorf("R0 = %#x, want it untouched (0x55)", c.GPR(registers.R0))
	}

	if err := e.Step(); err != nil { // the routine's RET
		t.Fatal(err)
	}

	if c.GPR(registers.PC) != stub+2 {
		t.Errorf("after the routine's RET: PC=%#x, want the XFC at %#x again", c.GPR(registers.PC), stub+2)
	}
}

// TestXfcImageExitUnwindsToConsoleCall: ErrImageExit from a service two
// procedure calls deep sets R0 and returns from the console's CallEntry
// frame, discarding the frame in between: ErrConsoleCallReturned, with
// SP back where it was before the console's call.
func TestXfcImageExitUnwindsToConsoleCall(t *testing.T) {
	e := newEngine()
	c := e.cpu

	const (
		main = 0x1000
		stub = 0x1100
	)

	// main: entry mask, then CALLS #0, @#stub.
	putBytes(t, c, e.mem, main, 0x00, 0x00, 0xFB, 0x00, 0x9F, 0x00, 0x11, 0x00, 0x00)
	p1Stub(t, e, stub)

	c.SetGPR(registers.SP, 0x9000)

	if err := e.CallEntry(main); err != nil {
		t.Fatal(err)
	}

	e.SetSystemServices(&fakeServices{serviceHandled: true, serviceRC: 0x2A, serviceErr: ErrImageExit})

	if err := e.Step(); err != nil { // CALLS to the stub
		t.Fatal(err)
	}

	if err := e.Step(); !errors.Is(err, ErrConsoleCallReturned) { // the XFC
		t.Fatalf("Step at the XFC = %v, want ErrConsoleCallReturned", err)
	}

	if c.GPR(registers.R0) != 0x2A {
		t.Errorf("R0 = %#x, want the exit status 0x2A", c.GPR(registers.R0))
	}

	if c.GPR(registers.SP) != 0x9000 {
		t.Errorf("SP = %#x, want 0x9000, as before the console's call", c.GPR(registers.SP))
	}
}

// TestXfcImageExitWithoutConsoleCallHalts: with no CallEntry frame to
// return to, ErrImageExit halts the machine, leaving the status in R0.
func TestXfcImageExitWithoutConsoleCallHalts(t *testing.T) {
	e := newEngine()
	c := e.cpu

	p1Stub(t, e, 0x1000)
	c.SetGPR(registers.PC, 0x1002)
	c.SetGPR(registers.SP, 0x9000)
	c.SetGPR(registers.FP, 0)

	e.SetSystemServices(&fakeServices{serviceHandled: true, serviceRC: 0x2A, serviceErr: ErrImageExit})

	if err := e.Step(); !errors.Is(err, ErrHalted) {
		t.Fatalf("Step = %v, want ErrHalted", err)
	}

	if c.GPR(registers.R0) != 0x2A {
		t.Errorf("R0 = %#x, want the exit status 0x2A", c.GPR(registers.R0))
	}
}

// TestImageExitLongChain: image exit finds the console's frame however
// many frames a runaway recursion left above it. The chain climbs, 8
// bytes a frame (only each frame's saved FP and PC are read), for more
// frames than maxUnwindFrames; the console's frame is last.
func TestImageExitLongChain(t *testing.T) {
	e := newEngine()
	c := e.cpu

	const (
		first   = 0x1000
		console = 0xF0000
		stride  = 8
	)

	fp := uint32(first)
	for ; fp+stride < console-20; fp += stride {
		putLongword(t, c, e.mem, fp+12, fp+stride)
		putLongword(t, c, e.mem, fp+16, 0x2000) // a return PC in the program
	}

	if frames := (fp - first) / stride; frames <= maxUnwindFrames {
		t.Fatalf("only %d frames; the test needs more than %d", frames, maxUnwindFrames)
	}

	putLongword(t, c, e.mem, fp+12, console) // the last frame's caller
	putLongword(t, c, e.mem, console+4, 0)  // no registers saved
	putLongword(t, c, e.mem, console+12, SentinelReturn)
	putLongword(t, c, e.mem, console+16, SentinelReturn)

	c.SetGPR(registers.FP, first)

	if err := e.exitImage(); !errors.Is(err, ErrConsoleCallReturned) {
		t.Fatalf("exitImage = %v, want ErrConsoleCallReturned", err)
	}

	if sp := c.GPR(registers.SP); sp != console+20 {
		t.Errorf("SP = %#x, want %#x, past the console's frame", sp, console+20)
	}
}

// TestImageExitLoopingChain: a chain that loops back on itself ends in
// a halt, not a hang.
func TestImageExitLoopingChain(t *testing.T) {
	e := newEngine()
	c := e.cpu

	putLongword(t, c, e.mem, 0x1000+12, 0x2000)
	putLongword(t, c, e.mem, 0x2000+12, 0x1000)
	c.SetGPR(registers.FP, 0x1000)

	if err := e.exitImage(); !errors.Is(err, ErrHalted) {
		t.Fatalf("exitImage = %v, want ErrHalted", err)
	}
}

// TestXfcShimImageCall: a shim answering with an image's *ServiceCall
// (a command interpreter's RUN, docs/planning/PHASE-210 - DCL in
// supervisor mode.md, Decision 4) has the image started in user mode:
// the shim's own stack pointer is kept in its mode's register, the PSL
// is new, and the image's first frame, on the user stack, saves an FP of
// 0 and the return address that the call named. The image's $EXIT then
// ends it where it is, with nothing of its stack read: the frame is
// written over first.
func TestXfcShimImageCall(t *testing.T) {
	e := newEngine()
	c := e.cpu

	const (
		cli       = 0x1000
		image     = 0x1100
		stub      = 0x1200
		exitTail  = 0x1300
		argList   = 0x8F00
		cliStack  = 0x9000
		userStack = 0x7000
	)

	// The CLI: XFC #XFC$SHIM, in supervisor mode with flags set that an
	// image must not inherit.
	putBytes(t, c, e.mem, cli, 0xFC, xfcShim)
	// The image: entry mask, then CALLS #0, @#stub (a service).
	putBytes(t, c, e.mem, image, 0x00, 0x00, 0xFB, 0x00, 0x9F, 0x00, 0x12, 0x00, 0x00)
	p1Stub(t, e, stub)

	psl := registers.PSL(0)
	psl.SetCurMod(registers.Supervisor)
	psl.SetPrvMod(registers.Supervisor)
	c.SetPSL(psl | 0x2F) // IV, and the condition codes
	c.SetGPR(registers.SP, cliStack)
	c.SetGPR(registers.FP, 0x8800)
	c.SetGPR(registers.PC, cli)

	services := &endingServices{ends: true}
	services.shimHandled = true
	services.shimErr = &ServiceCall{Routine: image, ArgList: argList, Image: true, Stack: userStack, Return: exitTail}
	e.SetSystemServices(services)

	if err := e.Step(); err != nil { // the shim's XFC: starts the image
		t.Fatal(err)
	}

	if c.GPR(registers.PC) != image+2 || c.GPR(registers.AP) != argList {
		t.Fatalf("after the shim: PC=%#x AP=%#x, want the image (%#x), AP %#x", c.GPR(registers.PC), c.GPR(registers.AP), image+2, argList)
	}

	if got := c.PSL(); got != imageStartPSL || uint32(got) != 0x03C00000 {
		t.Errorf("the image's PSL = %08X, want 03C00000", uint32(got))
	}

	if ssp := c.PR(registers.SSP); ssp != cliStack {
		t.Errorf("SSP = %#x, want the CLI's stack pointer %#x", ssp, uint32(cliStack))
	}

	fp := c.GPR(registers.FP)
	if fp != userStack-20 || c.GPR(registers.SP) != fp {
		t.Errorf("FP = %#x, SP = %#x, want both %#x, a frame at the user stack's high end", fp, c.GPR(registers.SP), uint32(userStack-20))
	}

	for off, want := range map[uint32]uint32{8: 0, 12: 0, 16: exitTail} {
		if v, err := e.mem.LoadLongword(c, fp+off); err != nil || v != want {
			t.Errorf("the image's frame at FP+%d = %#x (%v), want %#x", off, v, err, want)
		}
	}

	// The image writes over its frame, and calls $EXIT.
	for off := uint32(0); off < 20; off += 4 {
		putLongword(t, c, e.mem, fp+off, 0x7F7F7F7F)
	}

	services.serviceHandled, services.serviceRC, services.serviceErr = true, 0x2A, ErrImageExit

	if err := e.Step(); err != nil { // CALLS to the service stub
		t.Fatal(err)
	}

	if err := e.Step(); !errors.Is(err, ErrConsoleCallReturned) { // $EXIT
		t.Fatalf("Step at the service = %v, want ErrConsoleCallReturned", err)
	}

	if c.GPR(registers.R0) != 0x2A || services.asked != 1 {
		t.Errorf("R0=%#x, asked %d times, want the status 0x2A and once", c.GPR(registers.R0), services.asked)
	}

	if c.PR(registers.SSP) != cliStack {
		t.Errorf("SSP = %#x after the image's end, want %#x still", c.PR(registers.SSP), uint32(cliStack))
	}
}

// TestStartImageFails: an image whose first frame can't be built (no
// entry mask to read) isn't started, and the CPU is as it was.
func TestStartImageFails(t *testing.T) {
	e := newEngine()
	c := e.cpu

	psl := registers.PSL(0)
	psl.SetCurMod(registers.Supervisor)
	psl.SetPrvMod(registers.Supervisor)
	c.SetPSL(psl)
	c.SetGPR(registers.SP, 0x9000)
	c.SetGPR(registers.FP, 0x8800)
	c.SetGPR(registers.AP, 0x8900)

	if err := e.StartImage(0xF0000000, 0x8F00, 0x7000, 0x1300); err == nil {
		t.Fatal("StartImage of an address that can't be read succeeded")
	}

	if c.PSL() != psl || c.GPR(registers.SP) != 0x9000 || c.GPR(registers.FP) != 0x8800 || c.GPR(registers.AP) != 0x8900 {
		t.Errorf("after the failure: PSL %08X SP %#x FP %#x AP %#x, want them as they were",
			uint32(c.PSL()), c.GPR(registers.SP), c.GPR(registers.FP), c.GPR(registers.AP))
	}
}

// endingServices is fakeServices that can end an image whose frame is
// gone (ImageEnder), or decline to; asked counts the times it was asked.
type endingServices struct {
	fakeServices
	ends  bool
	asked int

	// onFrame says the program was called on a frame of the console's
	// (ImageOnFrame), which exitImage looks for.
	onFrame bool
}

func (s *endingServices) ImageOnFrame() bool { return s.onFrame }

func (s *endingServices) EndImageWithoutFrame() bool {
	s.asked++

	return s.ends
}

// TestImageExitWithoutFrame: an image whose frame chain leads nowhere
// (the program wrote over its stack, or cleared FP) ends all the same
// when the services can end one so (ImageEnder): ErrConsoleCallReturned,
// with FP and PC as the frame's RET would have left them and R0 the
// exit status. Services that decline leave the machine to halt, as it
// does with none.
func TestImageExitWithoutFrame(t *testing.T) {
	for _, ends := range []bool{true, false} {
		e := newEngine()
		c := e.cpu

		// A frame whose saved FP and PC were written over: the chain
		// goes on to memory that holds no frame, and ends there.
		putLongword(t, c, e.mem, 0x8000+12, 0x7F7C)
		putLongword(t, c, e.mem, 0x8000+16, 0x7F7F7F7F)
		p1Stub(t, e, 0x1000)
		c.SetGPR(registers.PC, 0x1002)
		c.SetGPR(registers.SP, 0x7000)
		c.SetGPR(registers.FP, 0x8000)

		services := &endingServices{ends: ends, onFrame: true}
		services.serviceHandled, services.serviceRC, services.serviceErr = true, 0x2A, ErrImageExit
		e.SetSystemServices(services)

		want := ErrHalted
		if ends {
			want = ErrConsoleCallReturned
		}

		if err := e.Step(); !errors.Is(err, want) {
			t.Fatalf("ends %v: Step = %v, want %v", ends, err, want)
		}

		if services.asked != 1 {
			t.Errorf("ends %v: the services were asked %d times, want once", ends, services.asked)
		}

		if c.GPR(registers.R0) != 0x2A {
			t.Errorf("ends %v: R0 = %#x, want the exit status 0x2A", ends, c.GPR(registers.R0))
		}

		if ends && (c.GPR(registers.FP) != SentinelReturn || c.GPR(registers.PC) != SentinelReturn) {
			t.Errorf("FP = %#x, PC = %#x, want both %#x", c.GPR(registers.FP), c.GPR(registers.PC), uint32(SentinelReturn))
		}
	}
}

// TestImageExitFrameFoundNotAsked: an image whose frame is there ends by
// its RET, and the services aren't asked.
func TestImageExitFrameFoundNotAsked(t *testing.T) {
	e := newEngine()
	c := e.cpu

	const (
		main = 0x1000
		stub = 0x1100
	)

	putBytes(t, c, e.mem, main, 0x00, 0x00, 0xFB, 0x00, 0x9F, 0x00, 0x11, 0x00, 0x00)
	p1Stub(t, e, stub)
	c.SetGPR(registers.SP, 0x9000)

	if err := e.CallEntry(main); err != nil {
		t.Fatal(err)
	}

	services := &endingServices{ends: true, onFrame: true}
	services.serviceHandled, services.serviceRC, services.serviceErr = true, 0x2A, ErrImageExit
	e.SetSystemServices(services)

	if err := e.Step(); err != nil { // CALLS to the stub
		t.Fatal(err)
	}

	if err := e.Step(); !errors.Is(err, ErrConsoleCallReturned) {
		t.Fatalf("Step at the XFC = %v, want ErrConsoleCallReturned", err)
	}

	if services.asked != 0 || c.GPR(registers.SP) != 0x9000 {
		t.Errorf("asked %d times, SP = %#x; want 0 and 0x9000", services.asked, c.GPR(registers.SP))
	}
}

// TestImageExitFrameCannotReturn: the image's frame is found, its saved
// FP and PC intact, but the rest of it was written over: its register
// save mask sends RET to memory that isn't there. The image ends without
// the frame, as if it hadn't been found.
func TestImageExitFrameCannotReturn(t *testing.T) {
	e := newEngine()
	c := e.cpu

	// The frame is the last 20 bytes of memory: a mask saving every
	// register has RET read past them.
	frame := e.mem.Size() - 20

	putLongword(t, c, e.mem, frame+4, 0x2FFF0000)
	putLongword(t, c, e.mem, frame+12, SentinelReturn)
	putLongword(t, c, e.mem, frame+16, SentinelReturn)
	c.SetGPR(registers.FP, frame)

	services := &endingServices{ends: true, onFrame: true}
	e.SetSystemServices(services)

	if err := e.exitImage(); !errors.Is(err, ErrConsoleCallReturned) {
		t.Fatalf("exitImage = %v, want ErrConsoleCallReturned", err)
	}

	if services.asked != 1 {
		t.Errorf("the services were asked %d times, want once", services.asked)
	}
}
