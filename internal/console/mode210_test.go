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

// exitSpinSource declares an exit handler, writes the cue, and loops
// COUNT times (forever when COUNT is 0). Its exit handler says that it
// ran, and whether the status it was given is SS$_CLIFRCEXT.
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

	// A routine that CALL runs at DBG> while the image is stopped runs
	// on the image's stack, and its return counts as the image's end.
	// The console has its mode and stack back after that end too.
	out.Reset()

	for _, line := range []string{`RUN/DEBUG "` + image + `"`, "STEP 2", "CALL HANDLER", "EXIT"} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, out.String())
		}
	}

	if got := out.String(); !strings.Contains(got, "exit handler\n") || c.InDebugger() || c.ImageActive() {
		t.Errorf("after CALL and EXIT: output %q, in the debugger %v, image active %v; want the exit handler, false, false",
			got, c.InDebugger(), c.ImageActive())
	}

	atPrompt(t, c, "after the debugger's CALL and EXIT")
}
