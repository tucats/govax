package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestControlY210: what DCL does with an image that Ctrl/Y interrupted,
// in a session whose DCL is in supervisor mode
// (docs/planning/PHASE-210 - DCL in supervisor mode.md, subtask 6). The
// rules are the DCL Dictionary's (EXIT and STOP) and VMS 7.1's answers to
// testdata/mode210's Y1 to Y4:
//
//   - EXIT lets the image exit: its exit handlers are called, with
//     SS$_CLIFRCEXT, and $STATUS stays as it was.
//   - STOP ends the image with no exit handler called, and leaves
//     $STATUS %X00000001.
//   - A command that runs another image lets the interrupted one exit
//     first, its exit handlers called before the new image runs.
//   - CONTINUE lets the image go on, and it can be interrupted again.
//
// ALICE runs YEXH, which declares an exit handler and loops, once for
// each of those. Then come the images that DCL's AST must not depend on:
//
//   - YTBIT loops with the T bit set, a handler continuing each trace
//     trap. DCL's AST runs with a PSL of its own, untraced, and the image
//     goes on traced after CONTINUE.
//   - YNOSTK makes its stack pointer 4 and loops. It is interrupted, and
//     EXIT ends it: with no stack to call $EXIT on, it ends on the access
//     violation.
//   - YHANG's exit handler never returns. EXIT starts the exit, a second
//     Ctrl/Y interrupts the handler, and STOP ends the image.
//
// Last, the same in command procedures: EXIT at a procedure's Ctrl/Y
// prompt, and a Ctrl/Y that an ON CONTROL_Y action takes. Each lets the
// image's exit handler run.
//
// Afterwards DCL's context is the one it began with: supervisor mode, its
// stack pointer at its base, nothing of an AST left active.
func TestControlY210(t *testing.T) {
	testproc.Parallel(t)

	for name, settings := range map[string]map[string]string{
		"fixed":  nil,
		"paging": {"vax.sysgen.paging.enable": "true"},
	} {
		t.Run(name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			controlY210(t, settings)
		})
	}
}

func controlY210(t *testing.T, settings map[string]string) {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}, Settings: settings})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	// Each program writes "looping" once it is ready to be interrupted.
	data := []string{
		"SAID:\t.ASCID\t/looping/",
		"RAN:\t.ASCID\t/handler ran/",
		"EXST:\t.LONG\t0",
		"EXH:\t.LONG\t0",
		"\t.ADDRESS EH",
		"\t.LONG\t1",
		"\t.ADDRESS EXST",
	}
	declare := []string{"\tPUSHAB\tEXH", "\tCALLS\t#1,G^SYS$DCLEXH"}
	say := []string{"\tPUSHAQ\tSAID", "\tCALLS\t#1,G^LIB$PUT_OUTPUT"}
	loop := "10$:\tBRB\t10$"

	// The exit handler writes its line with the status it was given.
	handler := []string{
		"\t.ENTRY\tEH,^M<>",
		"\tPUSHAQ\tRAN",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
		"\tCMPL\tEXST,#^X980", // SS$_CLIFRCEXT
		"\tBNEQ\t30$",
		"\tPUSHAQ\tFORCED",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
		"30$:\tNOP",
	}

	body := func(parts ...[]string) []string {
		var lines []string
		for _, p := range parts {
			lines = append(lines, p...)
		}

		return lines
	}

	security1Program(s, "YEXH", append(data, "FORCED:\t.ASCID\t/forced exit/"),
		body(declare, say, []string{loop}, handler)...)

	security1Program(s, "YTBIT", data[:1],
		body([]string{"\tMOVAB\tHT,(FP)"}, say, []string{
			"\tBISPSW\t#^X10",
			loop,
			"\t.ENTRY\tHT,^M<>",
			"\tMOVL\t4(AP),R0",
			"\tCMPL\t4(R0),#^X464", // SS$_TBIT
			"\tBNEQ\t20$",
			"\tMOVL\t#1,R0", // SS$_CONTINUE
			"\tRET",
			"20$:\tMOVL\t#^X918,R0", // SS$_RESIGNAL
		})...)

	security1Program(s, "YNOSTK", data[:1], body(say, []string{"\tMOVL\t#4,SP", loop})...)

	security1Program(s, "YHANG", append(data, "IN:\t.ASCID\t/in handler/"),
		body(declare, say, []string{
			loop,
			"\t.ENTRY\tEH,^M<>",
			"\tPUSHAQ\tIN",
			"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
			"20$:\tBRB\t20$",
		})...)

	security1Program(s, "YRET", []string{"SECOND:\t.ASCID\t/second image/"},
		"\tPUSHAQ\tSECOND", "\tCALLS\t#1,G^LIB$PUT_OUTPUT", "\tMOVL\t#1,R0")

	s.WriteFile("DUA1:[ALICE]YP.COM", "$ RUN YEXH", `$ WRITE SYS$OUTPUT "after the image"`)
	s.WriteFile("DUA1:[ALICE]YON.COM",
		`$ ON CONTROL_Y THEN WRITE SYS$OUTPUT "caught"`, "$ RUN YEXH", `$ WRITE SYS$OUTPUT "next command"`)

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SET NOON")

	for _, name := range []string{"YEXH", "YTBIT", "YNOSTK", "YHANG", "YRET"} {
		remote.Type("MACRO "+name, "LINK "+name)
	}

	// interrupt types Ctrl/Y once the transcript shows text count times.
	interrupt := func(text string, count int) {
		remote.TypeWhen(func() bool { return strings.Count(remote.Transcript(), text) == count }, "\x19")
	}

	// Each run's part of the transcript starts at its "looping".
	runs := 0
	run := func(command string, answers ...string) {
		runs++

		remote.Type(command)
		interrupt("looping", runs)
		remote.Type(answers...)
	}

	run("RUN YEXH", "EXIT", "SHOW SYMBOL $STATUS")     // 1
	run("RUN YEXH", "STOP", "SHOW SYMBOL $STATUS")     // 2
	run("RUN YEXH", "RUN YRET", "SHOW SYMBOL $STATUS") // 3
	run("RUN YEXH", "CONTINUE")                        // 4
	interrupt("$ CONTINUE\n", 1)
	remote.Type("STOP", "SHOW SYMBOL $STATUS")
	run("RUN YTBIT", "SHOW SYMBOL $STATUS", "CONTINUE") // 5
	interrupt("$ CONTINUE\n", 2)
	remote.Type("STOP", "SHOW SYMBOL $STATUS")
	run("RUN YNOSTK", "EXIT", "SHOW SYMBOL $STATUS") // 6
	run("RUN YHANG", "EXIT")                         // 7
	interrupt("in handler", 1)
	remote.Type("STOP", "SHOW SYMBOL $STATUS")
	run("@YP", "EXIT", "SHOW SYMBOL $STATUS") // 8
	run("@YON")                               // 9
	remote.Type("SHOW SYMBOL $STATUS")

	// DCL's context at the end, read when the session is back at its
	// prompt.
	var last stubContext

	remote.TypeWhen(func() bool {
		text := remote.Transcript()
		if !strings.Contains(text, "next command") || !strings.HasSuffix(text, "$ ") {
			return false
		}

		ctx, err := stubContextOf(s, remote.Env)
		if err != nil {
			t.Errorf("DCL's context: %v", err)
		}

		last = ctx

		return true
	}, "! the end\r")

	remote.Type("SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s", err, remote.Transcript())
	}

	got := remote.Transcript()

	if !strings.Contains(got, "$ SHOW TIME\n  ") || !strings.Contains(got, "logged out at") {
		t.Fatalf("ALICE's session didn't go on to its end:\n%s", got)
	}

	for _, bad := range []string{"HALT", "BUGCHECK", "PROCFAIL", "-F-TBIT"} {
		if strings.Contains(got, bad) || strings.Contains(s.Out.String(), bad) {
			t.Errorf("%q is shown:\n%s\n%s", bad, got, s.Out.String())
		}
	}

	// part is the transcript from the nth "looping" to the next.
	parts := strings.Split(got, "looping")
	if len(parts) != runs+1 {
		t.Fatalf("%d programs wrote their line, want %d:\n%s", len(parts)-1, runs, got)
	}

	part := func(n int) string { return parts[n] }

	// in reports whether text has each of the strings, in order.
	in := func(text string, want ...string) bool {
		for _, w := range want {
			i := strings.Index(text, w)
			if i < 0 {
				return false
			}

			text = text[i+len(w):]
		}

		return true
	}

	check := func(n int, what string, ok bool) {
		t.Helper()

		if !ok {
			t.Errorf("run %d: %s:\n%s", n, what, part(n))
		}
	}

	// 1: EXIT. The handler runs, with SS$_CLIFRCEXT, before the prompt,
	// and $STATUS isn't the image's.
	check(1, "EXIT didn't run the exit handler with SS$_CLIFRCEXT",
		in(part(1), "Interrupt", "$ EXIT\n", "handler ran", "forced exit", "$ SHOW SYMBOL $STATUS"))
	check(1, "EXIT left the image's status in $STATUS", !strings.Contains(part(1), "0980\""))

	// 2: STOP. No handler, and $STATUS is SS$_NORMAL.
	check(2, "STOP ran the exit handler", !strings.Contains(part(2), "handler ran"))
	check(2, "STOP didn't leave %X00000001", in(part(2), "$ STOP\n", `$STATUS == "%X00000001"`))

	// 3: a command that runs an image. The handler runs first.
	check(3, "RUN YRET didn't let the interrupted image exit first",
		in(part(3), "$ RUN YRET\n", "handler ran", "forced exit", "second image", `$STATUS == "%X00000001"`))

	// 4: CONTINUE, a second Ctrl/Y, STOP.
	check(4, "the image wasn't interrupted again after CONTINUE",
		in(part(4), "Interrupt", "$ CONTINUE\n", "Interrupt", "$ STOP\n", `$STATUS == "%X00000001"`))
	check(4, "the exit handler ran", !strings.Contains(part(4), "handler ran"))

	// 5: the traced image.
	check(5, "the traced image wasn't interrupted, continued, and stopped",
		in(part(5), "Interrupt", "$ SHOW SYMBOL $STATUS", "$ CONTINUE\n", "Interrupt", "$ STOP\n", `$STATUS == "%X00000001"`))

	// 6: the image with no stack.
	check(6, "the image with no stack wasn't interrupted and ended",
		in(part(6), "Interrupt", "$ EXIT\n", "$ SHOW SYMBOL $STATUS", "$STATUS =="))

	// 7: the exit handler that never returns.
	check(7, "the looping exit handler wasn't interrupted and stopped",
		in(part(7), "Interrupt", "$ EXIT\n", "in handler", "Interrupt", "$ STOP\n", `$STATUS == "%X00000001"`))

	// 8: EXIT at a procedure's Ctrl/Y prompt.
	check(8, "EXIT in the procedure didn't run the exit handler",
		in(part(8), "Interrupt", "$ EXIT\n", "handler ran", "forced exit", "$ SHOW SYMBOL $STATUS"))
	check(8, "the procedure went on", !strings.Contains(part(8), "after the image"))

	// 9: ON CONTROL_Y. The handler, the action, and the next command all
	// show.
	for _, want := range []string{"handler ran", "forced exit", "caught", "next command"} {
		check(9, fmt.Sprintf("ON CONTROL_Y: no %q", want), strings.Contains(part(9), want))
	}

	// DCL's context.
	if want := uint32(0x02800000); last.PSL != want {
		t.Errorf("DCL's PSL at the end is %08X, want %08X", last.PSL, want)
	}

	if want := uint32(corevms.SupervisorStackTop - 20); last.SP != want {
		t.Errorf("DCL's stack pointer at the end is %08X, want %08X", last.SP, want)
	}

	if last.USP != corevms.UserStackTop {
		t.Errorf("the user stack pointer at the end is %08X, want %08X", last.USP, uint32(corevms.UserStackTop))
	}

	if remote.Env.CLIASTActive() {
		t.Error("a supervisor-mode AST is still active at the end")
	}
}
