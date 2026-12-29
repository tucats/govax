package console_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// Process 1 of a single-user govax on the footing of every other
// process's command interpreter (docs/planning/PHASE-210 - DCL in
// supervisor mode.md, subtask 9): once STARTUP.COM has run, the
// console's DCL is in supervisor mode on the supervisor stack, RUN
// starts each image in user mode on a user stack of its own, and the
// image's end reads nothing of that stack.

// supervisorPSL is the PSL of the console's DCL: current and previous
// mode supervisor, and every flag clear.
const supervisorPSL = 0x02800000

// mode210Console is a console that STARTUP.COM has started, with its
// output a cueBuffer.
func mode210Console(t *testing.T) (*console.Console, *console.Dispatcher, *cueBuffer) {
	t.Helper()

	out := &cueBuffer{}

	c := console.New(out)
	c.Paths = respath.New(nil, bootdata.FS)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
	consoletest.InstallDebugger(t, c, d)

	c.In = strings.NewReader("")

	if err := c.RunHostProcedure("startup.com", d.Dispatch); err != nil {
		t.Fatalf("STARTUP.COM: %v\n%s", err, out.String())
	}

	out.Reset()

	return c, d, out
}

// atPrompt checks that the CPU is as the console's DCL has it between
// commands: supervisor mode with a PSL that is new, the supervisor stack
// pointer at the stack's high end, and the user stack pointer at the
// user stack's.
func atPrompt(t *testing.T, c *console.Console, when string) {
	t.Helper()

	if got := uint32(c.CPU.PSL()); got != supervisorPSL {
		t.Errorf("%s: PSL %08X, want %08X", when, got, uint32(supervisorPSL))
	}

	if got := c.CPU.GPR(registers.SP); got != corevms.SupervisorStackTop {
		t.Errorf("%s: SP %08X, want the supervisor stack's top, %08X", when, got, uint32(corevms.SupervisorStackTop))
	}

	if got := c.CPU.PR(registers.USP); got != corevms.UserStackTop {
		t.Errorf("%s: USP %08X, want the user stack's top, %08X", when, got, uint32(corevms.UserStackTop))
	}
}

// modesSource says what mode and stack it runs on, and whether the
// stack is new: it looks for the mark that the run before left 1,024
// bytes below the stack's top, and leaves one. It ends as ENDING says.
const modesSource = `	.title	modes
	.psect	data,noexe,wrt
umsg:	.ascid	/user mode/
smsg:	.ascid	/user stack/
zmsg:	.ascid	/a new stack/
	.psect	code,exe,nowrt
	.entry	start,^m<>
	movpsl	r2
	bicl2	#^xFF,r2
	cmpl	r2,#^x03C00000
	bneq	10$
	pushaq	umsg
	calls	#1,g^lib$put_output
10$:	cmpl	sp,#^x7FE00000
	bgequ	20$
	cmpl	sp,#^x7FDFFE00
	blssu	20$
	pushaq	smsg
	calls	#1,g^lib$put_output
20$:	tstl	@#^x7FDFFC00
	bneq	30$
	pushaq	zmsg
	calls	#1,g^lib$put_output
30$:	movl	#^xDEADBEEF,@#^x7FDFFC00
ENDING
	.end	start
`

// The endings of modesSource. The first exits with a frame pointer that
// names no memory and a stack whose frames are written over. The second
// leaves its stack pointer naming no memory too, so that it can't even
// call $EXIT: the push faults, no condition handler can be called, and
// the image ends with the access violation.
const (
	modesExit = `	movl	#16,fp
	clrq	(sp)
	clrq	8(sp)
	clrq	16(sp)
	$exit_s	#1`
	modesNoStack = `	movl	#16,fp
	movl	#16,sp
	pushl	#1`
)

// TestConsoleSupervisor210: after STARTUP.COM the console is in
// supervisor mode on the supervisor stack. An image runs in user mode
// at the top of a user stack that holds nothing of the image before,
// and the console has its mode and stack pointers back afterwards,
// whether the image exited with its frames written over or ended with
// a stack pointer that names no memory. With paging off and on.
func TestConsoleSupervisor210(t *testing.T) {
	testproc.Parallel(t)

	for _, paging := range []string{"false", "true"} {
		t.Run("paging "+paging, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			setSetting(t, machine.PagingSetting, paging)

			c, d, out := mode210Console(t)
			atPrompt(t, c, "after STARTUP.COM")

			exits := buildImage(t, c, "exits", strings.Replace(modesSource, "ENDING", modesExit, 1))
			noStack := buildImage(t, c, "nostack", strings.Replace(modesSource, "ENDING", modesNoStack, 1))

			const accvio = 0x0000000C // SS$_ACCVIO

			for run, tc := range []struct {
				image  string
				status uint32
			}{{exits, 1}, {noStack, accvio}, {exits, 1}, {noStack, accvio}, {exits, 1}} {
				out.Reset()

				err := d.Dispatch(`RUN "` + tc.image + `"`)
				if (err != nil) != (tc.status != 1) || (err != nil && !strings.Contains(err.Error(), "ACCVIO")) {
					t.Fatalf("run %d: error %v, want status %08X\n%s", run, err, tc.status, out.String())
				}

				if got, want := out.String(), "user mode\nuser stack\na new stack\n"; got != want {
					t.Errorf("run %d wrote %q, want %q", run, got, want)
				}

				atPrompt(t, c, fmt.Sprintf("after run %d", run))

				if c.ImageActive() || c.Status()&^0x10000000 != tc.status {
					t.Errorf("run %d: image active %v, $STATUS %08X; want false, %08X", run, c.ImageActive(), c.Status(), tc.status)
				}
			}
		})
	}
}

// chmsSource executes a CHMS and says what it has in R0 afterwards.
var chmsSource = fmt.Sprintf(`	.title	chms
	.psect	data,noexe,wrt
imsg:	.ascid	/invalid request/
amsg:	.ascid	/after/
	.psect	code,exe,nowrt
	.entry	start,^m<>
	clrl	r0
	chms	#5
	cmpl	r0,#^x%X
	bneq	10$
	pushaq	imsg
	calls	#1,g^lib$put_output
10$:	movpsl	r2
	bicl2	#^xFF,r2
	cmpl	r2,#^x03C00000
	bneq	20$
	pushaq	amsg
	calls	#1,g^lib$put_output
20$:	movl	#1,r0
	ret
	.end	start
`, vmsdef.LibrarySymbols["CLI$_INVREQTYP"])

// TestConsoleCHMS210: a CHMS that an image executes in process 1 comes
// to the console's change mode handler, which answers CLI$_INVREQTYP in
// R0, as VMS 7.1's DCL did (testdata/mode210's C1), and the image goes
// on in user mode. The handler's page is one that user mode can't
// write.
func TestConsoleCHMS210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, d, out := mode210Console(t)
	image := buildImage(t, c, "chms", chmsSource)

	for run := 1; run <= 2; run++ {
		out.Reset()

		if err := d.Dispatch(`RUN "` + image + `"`); err != nil {
			t.Fatalf("run %d: %v\n%s", run, err, out.String())
		}

		if got, want := out.String(), "invalid request\nafter\n"; got != want {
			t.Errorf("run %d wrote %q, want %q", run, got, want)
		}

		atPrompt(t, c, fmt.Sprintf("after run %d", run))
	}

	handler := c.ProcessOne().ChangeModeHandler(registers.Supervisor)
	if handler < 0x80000000 {
		t.Fatalf("the console's change mode handler is at %08X, want an address in S0", handler)
	}

	c.Engine.SetModeStack(registers.User, false)
	defer c.Engine.SetModeStack(registers.Supervisor, false)

	if _, err := c.Mem.LoadLongword(c.CPU, handler); err != nil {
		t.Errorf("user mode can't read the handler's page: %v", err)
	}

	if err := c.Mem.StoreLongword(c.CPU, handler, 0); err == nil {
		t.Error("user mode can write the handler's page")
	}
}

// chmsCodeSource executes a CHMS with the code in its command line (one
// digit), having declared an exit handler, and writes R0 in hex if the
// instruction comes back. Its exit handler writes the exit status.
const chmsCodeSource = `	.title	chmscode
	.psect	data,noexe,wrt
exh:	.long	0
	.address handler
	.long	1
	.address exsts
exsts:	.long	0
cmd:	.ascid	/        /
fao:	.ascid	/R0 !XL/
faoh:	.ascid	/exit handler !XL/
obuf:	.ascid	/                                /
hbuf:	.ascid	/                                /
olen:	.long	0
	.psect	code,exe,nowrt
	.entry	start,^m<r2>
	pushal	exh
	calls	#1,g^sys$dclexh
	pushaq	cmd
	calls	#1,g^lib$get_foreign
	movab	cmd+8,r2
	subb3	#^a/0/,(r2),r2
	movzbl	r2,r2
	clrl	r0
	caseb	r2,#1,#3
10$:	.word	21$-10$,22$-10$,23$-10$,24$-10$
	chms	#5
	brb	30$
21$:	chms	#1
	brb	30$
22$:	chms	#2
	brb	30$
23$:	chms	#3
	brb	30$
24$:	chms	#4
30$:	pushl	r0
	pushaq	obuf
	pushal	olen
	pushaq	fao
	calls	#4,g^sys$fao
	movw	olen,obuf
	pushaq	obuf
	calls	#1,g^lib$put_output
	movl	#1,r0
	ret
	.entry	handler,^m<>
	pushl	exsts
	pushaq	hbuf
	pushal	olen
	pushaq	faoh
	calls	#4,g^sys$fao
	movw	olen,hbuf
	pushaq	hbuf
	calls	#1,g^lib$put_output
	ret
	.end	start
`

// TestConsoleCHMSCodes211: the console's change mode handler answers a
// CHMS by its code as VMS 7.1's DCL did (testdata/svc211's C cases): 2,
// 3, and 4 come back with SS$_ACCVIO in R0, and 1 doesn't come back.
// The image exits there with SS$_NORMAL, its exit handler called, and
// the console goes on.
func TestConsoleCHMSCodes211(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, d, out := mode210Console(t)
	image := buildImage(t, c, "chmscode", chmsCodeSource)

	if err := d.Dispatch(`CC :== $` + image); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ code, want string }{
		{"5", fmt.Sprintf("R0 %08X\nexit handler 00000001\n", vmsdef.LibrarySymbols["CLI$_INVREQTYP"])},
		{"2", "R0 0000000C\nexit handler 00000001\n"},
		{"3", "R0 0000000C\nexit handler 00000001\n"},
		{"4", "R0 0000000C\nexit handler 00000001\n"},
		{"1", "exit handler 00000001\n"},
		{"2", "R0 0000000C\nexit handler 00000001\n"}, // and the console goes on
	} {
		out.Reset()

		if err := d.Dispatch("CC " + tc.code); err != nil {
			t.Fatalf("code %s: %v\n%s", tc.code, err, out.String())
		}

		if got := out.String(); got != tc.want {
			t.Errorf("code %s wrote %q, want %q", tc.code, got, tc.want)
		}

		atPrompt(t, c, "after code "+tc.code)
	}
}

// exitSpinSource declares an exit handler, writes the cue, and loops
// COUNT times (forever when COUNT is 0). Its exit handler says that it
// ran, and whether the status it was given is SS$_CLIFRCEXT. CHANGE and
// QUIT are routines for the debugger's CALL: CHANGE changes R1 and R2
// (R2 is in its entry mask) and returns 77 (hex), and QUIT calls $EXIT.
var exitSpinSource = fmt.Sprintf(`	.title	exitspin
	.psect	data,noexe,wrt
exh:	.long	0
	.address handler
	.long	1
	.address exsts
exsts:	.long	0
hmsg:	.ascid	/exit handler/
fmsg:	.ascid	/forced exit/
going:	.ascid	/%s/
spun:	.ascid	/spun/
cmsg:	.ascid	/changed/
	.psect	code,exe,nowrt
	.entry	start,^m<r2>
	pushal	exh
	calls	#1,g^sys$dclexh
	pushaq	going
	calls	#1,g^lib$put_output
	movl	#COUNT,r2
	beql	forever
loop:	sobgtr	r2,loop
	pushaq	spun
	calls	#1,g^lib$put_output
	movl	#1,r0
	ret
forever: brb	forever
	.entry	handler,^m<>
	pushaq	hmsg
	calls	#1,g^lib$put_output
	cmpl	exsts,#^x%X
	bneq	10$
	pushaq	fmsg
	calls	#1,g^lib$put_output
10$:	ret
	.entry	change,^m<r2,r3>
	movl	#^x1234,r2
	movl	#^x5678,r1
	pushaq	cmsg
	calls	#1,g^lib$put_output
	movl	#^x77,r0
	ret
	.entry	quit,^m<>
	pushl	#1
	calls	#1,g^sys$exit
	ret
	.end	start
`, spinCue, vmsdef.Symbols["SS$_CLIFRCEXT"])

// TestConsoleControlYExit210: at the Ctrl/Y level of process 1's image,
// EXIT lets the image exit, its exit handler called with SS$_CLIFRCEXT
// (VMS 7.1, testdata/mode210's Y3), and so does a command that runs
// another image; STOP ends it with none called. $STATUS is as at any
// Ctrl/Y level: kept after EXIT, SS$_NORMAL after STOP. In a procedure,
// an ON CONTROL_Y's image exits the same way before the command runs,
// and STOP at the procedure's Ctrl/Y level calls no handler.
func TestConsoleControlYExit210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, d, out := mode210Console(t)

	forever := buildImage(t, c, "forever", strings.Replace(exitSpinSource, "COUNT", "0", 1))
	finite := buildImage(t, c, "finite", strings.Replace(exitSpinSource, "COUNT", "100", 1))

	const forced = "exit handler\nforced exit\n"

	// interrupted dispatches line, types Ctrl/Y when the image has
	// begun, and then typed at the Ctrl/Y level.
	interrupted := func(line, typed string) string {
		t.Helper()

		out.Reset()
		c.In = strings.NewReader(typed)

		done := typeCtrlYOnCue(t, c.Engine, out)

		if err := d.Dispatch(line); err != nil {
			_, _ = out.WriteString("%" + err.Error() + "\n")
		}

		done()

		return strings.ReplaceAll(strings.Replace(out.String(), spinCue+"\n", "", 1), c.Prompt(), "")
	}

	run := `RUN "` + forever + `"`

	for _, tc := range []struct {
		name, typed, want string
		status            func(before uint32) uint32
	}{
		{"EXIT", "EXIT\n", forced, func(before uint32) uint32 { return before | 0x10000000 }},
		{"STOP", "STOP\n", "", func(uint32) uint32 { return 1 }},
		{"RUN", `RUN "` + finite + "\"\n", forced + spinCue + "\nspun\nexit handler\n", func(uint32) uint32 { return 1 }},
	} {
		_ = d.Dispatch("SHOW SYMBOL NO_SUCH_SYMBOL")
		before := c.Status()

		got := interrupted(run, tc.typed)
		if got != tc.want || c.ImageActive() || c.Status() != tc.status(before) || !c.Running() {
			t.Errorf("%s: output %q, image active %v, $STATUS %08X, running %v; want %q, false, %08X, true",
				tc.name, got, c.ImageActive(), c.Status(), c.Running(), tc.want, tc.status(before))
		}

		atPrompt(t, c, "after "+tc.name)
	}

	for _, tc := range []struct {
		name, typed string
		lines       []string
		want        string
	}{
		{"ON CONTROL_Y", "", []string{
			"$ ON CONTROL_Y THEN GOTO DONE",
			"$ " + run,
			`$ WRITE SYS$OUTPUT "after"`,
			`$ DONE: WRITE SYS$OUTPUT "done"`,
		}, forced + "done\n"},
		{"a procedure's STOP", "STOP\n", []string{"$ " + run, `$ WRITE SYS$OUTPUT "after"`}, ""},
		{"a procedure's EXIT", "EXIT\n", []string{"$ " + run, `$ WRITE SYS$OUTPUT "after"`}, forced},
	} {
		proc := filepath.Join(t.TempDir(), "spin.com")
		if err := os.WriteFile(proc, []byte(strings.Join(tc.lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		got := interrupted(`@"`+proc+`"`, tc.typed)
		if got != tc.want || c.CommandLevel() != 0 || c.ImageActive() {
			t.Errorf("%s: output %q, level %d, image active %v; want %q, 0, false", tc.name, got, c.CommandLevel(), c.ImageActive(), tc.want)
		}

		atPrompt(t, c, "after "+tc.name)
	}
}

// TestConsoleAbandoned210: an image that Ctrl/C stopped is left where it
// was, in user mode, until the next RUN runs it down. The console then
// has its own mode and stack again, and the new image a new stack.
func TestConsoleAbandoned210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, d, out := mode210Console(t)

	forever := buildImage(t, c, "forever", strings.Replace(exitSpinSource, "COUNT", "0", 1))
	modes := buildImage(t, c, "modes", strings.Replace(modesSource, "ENDING", modesExit, 1))

	// With no image running there is none to make exit, and the console's
	// own registers aren't touched.
	if c.ForceImageExit(1) {
		t.Error("ForceImageExit took an image where none runs")
	}

	atPrompt(t, c, "after ForceImageExit with no image")

	seen := out.await(spinCue)
	engine := c.Engine

	go func() {
		<-seen
		engine.AttentionKey(cpu.AttentionCtrlC)
	}()

	_ = d.Dispatch(`RUN "` + forever + `"`)

	if got := out.String(); !strings.Contains(got, "%GOVAX-I-ATTENTION") || !c.ImageActive() {
		t.Fatalf("after Ctrl/C: output %q, image active %v; want ATTENTION, true", got, c.ImageActive())
	}

	if psl := c.CPU.PSL(); psl.CurMod() != registers.User {
		t.Errorf("the stopped image's PSL is %08X, want user mode", uint32(psl))
	}

	out.Reset()

	if err := d.Dispatch(`RUN "` + modes + `"`); err != nil {
		t.Fatalf("RUN: %v\n%s", err, out.String())
	}

	// The abandoned image's exit handler isn't called: it is run down.
	if got, want := out.String(), "user mode\nuser stack\na new stack\n"; got != want {
		t.Errorf("the next image wrote %q, want %q", got, want)
	}

	atPrompt(t, c, "after the next image")
}

// TestConsoleDebug210: under the debugger, process 1's image stops at
// its first instruction in user mode on the user stack, and EXIT at
// DBG> calls its exit handler and gives the console its mode back.
func TestConsoleDebug210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, d, out := mode210Console(t)
	image := buildImage(t, c, "finite", strings.Replace(exitSpinSource, "COUNT", "100", 1))

	if err := d.Dispatch(`RUN/DEBUG "` + image + `"`); err != nil {
		t.Fatalf("RUN/DEBUG: %v\n%s", err, out.String())
	}

	if !c.InDebugger() || !c.ImageActive() {
		t.Fatalf("in the debugger %v, image active %v; want both\n%s", c.InDebugger(), c.ImageActive(), out.String())
	}

	if psl, sp := c.CPU.PSL(), c.CPU.GPR(registers.SP); psl.CurMod() != registers.User ||
		sp >= corevms.UserStackTop || sp < corevms.UserStackTop-512 {
		t.Errorf("at the first stop: PSL %08X, SP %08X; want user mode on the user stack's first page", uint32(psl), sp)
	}

	// Two instructions declare the exit handler.
	if err := d.Dispatch("STEP 2"); err != nil {
		t.Fatalf("STEP 2: %v\n%s", err, out.String())
	}

	out.Reset()

	if err := d.Dispatch("EXIT"); err != nil {
		t.Fatalf("EXIT: %v\n%s", err, out.String())
	}

	if got := out.String(); !strings.Contains(got, "exit handler\n") || c.InDebugger() || c.ImageActive() {
		t.Errorf("after EXIT: output %q, in the debugger %v, image active %v; want the exit handler, false, false",
			got, c.InDebugger(), c.ImageActive())
	}

	atPrompt(t, c, "after the debugger's EXIT")

	// A session that ends at a stop inside a routine that CALL called:
	// the exit handler runs, and the console has its mode and stack.
	out.Reset()

	for _, line := range []string{`RUN/DEBUG "` + image + `"`, "STEP 2", "SET BREAK HANDLER", "CALL HANDLER", "EXIT"} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, out.String())
		}
	}

	if got := out.String(); !strings.Contains(got, "exit handler\n") || c.InDebugger() || c.ImageActive() {
		t.Errorf("after a break in CALL's routine and EXIT: output %q, in the debugger %v, image active %v; "+
			"want the exit handler, false, false", got, c.InDebugger(), c.ImageActive())
	}

	atPrompt(t, c, "after the debugger's CALL and EXIT")
}

// TestConsoleCall210: a routine that the debugger's CALL runs while
// process 1's image is stopped returns to the image, which is as it
// stopped: its PC, its registers (R0 too, as VMS V7.1's debugger left
// them, testdata/dbgcmd's call.dlg), its mode, and its stack pointer.
// GO then runs the image to its own end. A called routine that calls
// $EXIT is the image's exit instead: the exit handler runs and the
// session says that the image has exited.
func TestConsoleCall210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, d, out := mode210Console(t)
	image := buildImage(t, c, "finite", strings.Replace(exitSpinSource, "COUNT", "100", 1))

	do := func(lines ...string) string {
		t.Helper()

		out.Reset()

		for _, line := range lines {
			if err := d.Dispatch(line); err != nil {
				t.Fatalf("%s: %v\n%s", line, err, out.String())
			}
		}

		return out.String()
	}

	// stopped is what the image has where it is stopped.
	type stopped struct {
		gpr [16]uint32
		psl registers.PSL
	}

	look := func() (s stopped) {
		for r := range s.gpr {
			s.gpr[r] = c.CPU.GPR(registers.Reg(r))
		}

		s.psl = c.CPU.PSL()

		return s
	}

	// Two instructions declare the exit handler. R2 and R0 are given
	// values that the called routine changes.
	do(`RUN/DEBUG "`+image+`"`, "STEP 2", "DEPOSIT R2 = 0AAAA", "DEPOSIT R0 = 0BBBB")

	before := look()

	if before.psl.CurMod() != registers.User {
		t.Fatalf("the image is stopped with PSL %08X, want user mode", uint32(before.psl))
	}

	got := do("CALL CHANGE")

	if want := "changed\nvalue returned is 00000077\n"; got != want {
		t.Errorf("CALL CHANGE: output %q, want %q", got, want)
	}

	if after := look(); after != before || !c.InDebugger() || !c.ImageActive() {
		t.Errorf("after CALL: registers and PSL\n %08X %08X\nwere\n %08X %08X\nin the debugger %v, image active %v; want both",
			after.gpr, uint32(after.psl), before.gpr, uint32(before.psl), c.InDebugger(), c.ImageActive())
	}

	// A second CALL, and one made at a stop inside the first's routine:
	// each return is to where its CALL was typed.
	got = do("SET BREAK CHANGE", "CALL CHANGE")

	inside := look()

	if !strings.Contains(got, "break at") || inside.gpr[registers.PC] == before.gpr[registers.PC] {
		t.Fatalf("CALL CHANGE with a break at CHANGE: output %q, PC %08X; want a break inside it", got, inside.gpr[registers.PC])
	}

	got = do("CANCEL BREAK/ALL", "CALL HANDLER")

	if want := "exit handler\nvalue returned is"; !strings.HasPrefix(got, want) {
		t.Errorf("CALL HANDLER inside CALL CHANGE: output %q, want it to begin %q", got, want)
	}

	if after := look(); after != inside {
		t.Errorf("after the inner CALL: registers and PSL\n %08X %08X\nwere\n %08X %08X",
			after.gpr, uint32(after.psl), inside.gpr, uint32(inside.psl))
	}

	// SHOW CALLS at that stop names the program beneath the routine.
	got = do("SHOW CALLS")

	if want := "----- above routine called from DEBUG CALL command\n"; strings.Count(got, want) != 1 {
		t.Errorf("SHOW CALLS inside CALL's routine:\n%s\nwant one %q", got, want)
	}

	got = do("GO")

	if want := "changed\nvalue returned is 00000077\n"; got != want {
		t.Errorf("GO from inside CALL CHANGE: output %q, want %q", got, want)
	}

	if after := look(); after != before {
		t.Errorf("after the outer CALL's return: registers and PSL\n %08X %08X\nwere\n %08X %08X",
			after.gpr, uint32(after.psl), before.gpr, uint32(before.psl))
	}

	// The image goes on from where it stopped, to its own end. R0 was
	// deposited, and the image sets its own before it returns.
	got = do("GO")

	if !strings.Contains(got, "spun\nexit handler\n") || !strings.Contains(got, "%DEBUG-I-EXITSTATUS") ||
		!strings.Contains(got, "%SYSTEM-S-NORMAL") || c.ImageActive() {
		t.Errorf("GO after the CALLs: output %q, image active %v; want the image's own end with SS$_NORMAL",
			got, c.ImageActive())
	}

	do("EXIT")
	atPrompt(t, c, "after an image that CALL was used in")

	// A called routine that calls $EXIT: the image exits, with the
	// routine's status, and nothing returns to the stopped image.
	got = do(`RUN/DEBUG "`+image+`"`, "STEP 2", "CALL QUIT")

	if !strings.Contains(got, "exit handler\n") || !strings.Contains(got, "%DEBUG-I-EXITSTATUS") ||
		strings.Contains(got, "value returned") || c.ImageActive() || !c.InDebugger() {
		t.Errorf("CALL QUIT: output %q, image active %v, in the debugger %v; want the exit handler and "+
			"the image's exit, false, true", got, c.ImageActive(), c.InDebugger())
	}

	if err := d.Dispatch("GO"); err == nil {
		t.Errorf("GO after CALL QUIT ran something:\n%s", out.String())
	}

	do("EXIT")
	atPrompt(t, c, "after a called routine's $EXIT")
}

// TestConsoleSpawnAtControlY210: a command at the Ctrl/Y level that
// calls a routine of the library (SPAWN) leaves the interrupted image as
// it was, so EXIT afterwards still makes that image exit.
func TestConsoleSpawnAtControlY210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, d, out := mode210Console(t)
	forever := buildImage(t, c, "forever", strings.Replace(exitSpinSource, "COUNT", "0", 1))

	c.In = strings.NewReader("SPAWN/NOWAIT/OUTPUT=NL: SHOW TIME\nEXIT\n")

	done := typeCtrlYOnCue(t, c.Engine, out)

	if err := d.Dispatch(`RUN "` + forever + `"`); err != nil {
		_, _ = out.WriteString("%" + err.Error() + "\n")
	}

	done()

	if got := out.String(); !strings.Contains(got, "%DCL-S-SPAWNED") || !strings.Contains(got, "exit handler\nforced exit\n") ||
		c.ImageActive() {
		t.Errorf("SPAWN and EXIT at the Ctrl/Y level: output %q, image active %v; want the subprocess spawned, "+
			"then the image's exit handler with SS$_CLIFRCEXT, false", got, c.ImageActive())
	}

	atPrompt(t, c, "after SPAWN and EXIT at the Ctrl/Y level")
}
