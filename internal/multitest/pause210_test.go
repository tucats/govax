package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestPause210: an image enters DCL by a change mode trap, in a session
// whose DCL is in supervisor mode (docs/planning/PHASE-210 - DCL in
// supervisor mode.md, subtask 7).
//
// A CHMS that a program executes reaches DCL's change mode handler, as
// on VMS, where DCL answers a request that it doesn't know with
// CLI$_INVREQTYP in R0 and the program goes on (VMS 7.1,
// testdata/mode210's C1). ZC executes one with the probe's code, ZC2
// with the code that govax's LIB$PAUSE uses, and ZCS with a stack
// pointer that addresses no memory: each gets that answer, and none of
// them pauses. The codes are ones that VMS answers so: 1 is an exit
// and 2 to 4 are SS$_ACCVIO (testdata/svc211's C cases, held by
// console's TestConsoleCHMSCodes211 and by TestSvc211Oracle).
//
// LIB$PAUSE enters DCL by the same trap, and DCL reads commands with the
// image stopped. The statuses are VMS 7.1's (testdata/lib57's
// interactive part): CONTINUE lets the image go on, and its end leaves
// $STATUS as the command before left it (I1); STOP ends it with no exit
// handler called, and EXIT lets it exit, and either leaves SS$_NORMAL
// (I2, I3); STOP in a procedure does too, and ends the procedure (I6). A
// command that runs another image lets the paused one exit first. A
// traced image pauses and goes on traced. A subprocess's image pauses at
// the subprocess's own DCL.
//
// Afterwards DCL's context is the one it began with.
func TestPause210(t *testing.T) {
	testproc.Parallel(t)

	for name, settings := range map[string]map[string]string{
		"fixed":  nil,
		"paging": {"vax.sysgen.paging.enable": "true"},
	} {
		t.Run(name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			pause210(t, settings)
		})
	}
}

func pause210(t *testing.T, settings map[string]string) {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}, Settings: settings})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	data := []string{
		"RAN:\t.ASCID\t/handler ran/",
		"AFTER:\t.ASCID\t/after the pause/",
		"ODD:\t.ASCID\t/LIB$PAUSE didn't return SS$_NORMAL/",
		"EXST:\t.LONG\t0",
		"EXH:\t.LONG\t0",
		"\t.ADDRESS EH",
		"\t.LONG\t1",
		"\t.ADDRESS EXST",
	}

	// The image's end: a line after the pause, and the exit handler.
	tail := []string{
		"\tCMPL\tR0,#1",
		"\tBEQL\t10$",
		"\tPUSHAQ\tODD",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
		"10$:\tPUSHAQ\tAFTER",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
		"\tMOVL\t#1,R0",
		"\tRET",
		"\t.ENTRY\tEH,^M<>",
		"\tPUSHAQ\tRAN",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
	}

	security1Program(s, "ZP", data, append([]string{
		"\tPUSHAB\tEXH",
		"\tCALLS\t#1,G^SYS$DCLEXH",
		"\tCALLS\t#0,G^LIB$PAUSE",
	}, tail...)...)

	// ZT pauses with the T bit set, a handler continuing each trace
	// trap.
	security1Program(s, "ZT", data, append([]string{
		"\tPUSHAB\tEXH",
		"\tCALLS\t#1,G^SYS$DCLEXH",
		"\tMOVAB\tHT,(FP)",
		"\tBISPSW\t#^X10",
		"\tCALLS\t#0,G^LIB$PAUSE",
		"\tBICPSW\t#^X10",
	}, append(tail,
		"\tRET",
		"\t.ENTRY\tHT,^M<>",
		"\tMOVL\t4(AP),R0",
		"\tCMPL\t4(R0),#^X464", // SS$_TBIT
		"\tBNEQ\t20$",
		"\tMOVL\t#1,R0", // SS$_CONTINUE
		"\tRET",
		"20$:\tMOVL\t#^X918,R0", // SS$_RESIGNAL
	)...)...)

	security1Program(s, "ZC", nil, "\tCLRL\tR0", "\tCHMS\t#^X1234")
	security1Program(s, "ZC2", nil, "\tCLRL\tR0", "\tCHMS\t#^X50")
	security1Program(s, "ZCS", nil,
		"\tCLRL\tR0",
		"\tMOVL\tSP,R6",
		"\tMOVL\t#4,SP",
		"\tCHMS\t#5",
		"\tMOVL\tR6,SP")
	security1Program(s, "ZRET", []string{"SECOND:\t.ASCID\t/second image/"},
		"\tPUSHAQ\tSECOND", "\tCALLS\t#1,G^LIB$PUT_OUTPUT", "\tMOVL\t#1,R0")

	s.WriteFile("DUA1:[ALICE]ZPP.COM", `$ X = "in ZPP"`, "$ RUN ZP", `$ WRITE SYS$OUTPUT "next command"`)

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SET NOON")

	for _, name := range []string{"ZP", "ZT", "ZC", "ZC2", "ZCS", "ZRET"} {
		remote.Type("MACRO "+name, "LINK "+name)
	}

	// Each step begins with a command that fails, so that $STATUS is
	// known, and ends by showing $STATUS.
	const (
		begin  = "SHOW SYMBOL NO_SUCH_SYMBOL"
		show   = "SHOW SYMBOL $STATUS"
		failed = `$STATUS == "%X00038140"`
		normal = `$STATUS == "%X00000001"`
		invreq = `$STATUS == "%X00038822"`
	)

	steps := [][]string{
		{"RUN ZC"},                   // 1
		{"RUN ZC2"},                  // 2
		{"RUN ZCS"},                  // 3
		{"RUN ZP", show, "CONTINUE"}, // 4: I1
		{"RUN ZP", "STOP"},           // 5: I2
		{"RUN ZP", "EXIT"},           // 6: I3
		{"@ZPP", "STOP"},             // 7: I6
		{"@ZPP", "CONTINUE"},         // 8
		{"RUN ZP", "RUN ZRET"},       // 9
		{"RUN ZT", "CONTINUE"},       // 10
		{"SPAWN RUN ZP", "CONTINUE"}, // 11
	}

	for _, step := range steps {
		remote.Type(begin)
		remote.Type(step...)
		remote.Type(show)
	}

	// DCL's context at the end, read when the session is back at its
	// prompt with the last status shown.
	var last stubContext

	remote.TypeWhen(func() bool {
		text := remote.Transcript()
		if strings.Count(text, "$ "+show+"\n") != len(steps)+1 || !strings.HasSuffix(text, "$ ") {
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

	for _, bad := range []string{"HALT", "BUGCHECK", "PROCFAIL", "CMODSUPR", "-F-TBIT", "LIB$PAUSE didn't"} {
		if strings.Contains(got, bad) || strings.Contains(s.Out.String(), bad) {
			t.Errorf("%q is shown:\n%s\n%s", bad, got, s.Out.String())
		}
	}

	parts := strings.Split(got, "$ "+begin+"\n")
	if len(parts) != len(steps)+1 {
		t.Fatalf("%d steps began, want %d:\n%s", len(parts)-1, len(steps), got)
	}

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
			t.Errorf("step %d: %s:\n%s", n, what, parts[n])
		}
	}

	// 1 to 3: a program's own CHMS is answered and the program goes on.
	for n := 1; n <= 3; n++ {
		check(n, "the CHMS wasn't answered with CLI$_INVREQTYP", in(parts[n], "$ "+show, invreq))
		check(n, "the CHMS paused the image", !strings.Contains(parts[n], "$ CONTINUE"))
	}

	// 4: the prompt of a pause shows $STATUS as it was, CONTINUE lets
	// the image go on, and its end leaves $STATUS as it was.
	check(4, "CONTINUE didn't resume the image with $STATUS kept",
		in(parts[4], "$ RUN ZP\n$ "+show, failed, "$ CONTINUE\n", "after the pause", "handler ran", "$ "+show, failed))

	// 5: STOP. No exit handler, SS$_NORMAL.
	check(5, "STOP didn't leave SS$_NORMAL", in(parts[5], "$ RUN ZP\n$ STOP\n", normal))
	check(5, "STOP ran the exit handler or the image went on",
		!strings.Contains(parts[5], "handler ran") && !strings.Contains(parts[5], "after the pause"))

	// 6: EXIT. The exit handler, SS$_NORMAL, and the image doesn't go on.
	check(6, "EXIT didn't run the exit handler and leave SS$_NORMAL",
		in(parts[6], "$ RUN ZP\n$ EXIT\n", "handler ran", normal))
	check(6, "the image went on after EXIT", !strings.Contains(parts[6], "after the pause"))

	// 7: STOP in a procedure ends it, with SS$_NORMAL.
	check(7, "STOP in the procedure didn't leave SS$_NORMAL", in(parts[7], "$ @ZPP\n$ STOP\n", normal))
	check(7, "the procedure or its image went on",
		!strings.Contains(parts[7], "next command") && !strings.Contains(parts[7], "after the pause"))

	// 8: CONTINUE in a procedure, which goes on.
	check(8, "the procedure didn't go on after CONTINUE",
		in(parts[8], "$ @ZPP\n$ CONTINUE\n", "after the pause", "handler ran", "next command"))

	// 9: a command that runs an image lets the paused one exit first.
	check(9, "RUN ZRET didn't let the paused image exit first",
		in(parts[9], "$ RUN ZP\n$ RUN ZRET\n", "handler ran", "second image", normal))
	check(9, "the paused image went on", !strings.Contains(parts[9], "after the pause"))

	// 10: the traced image.
	check(10, "the traced image didn't pause and go on",
		in(parts[10], "$ RUN ZT\n$ CONTINUE\n", "after the pause", "handler ran"))

	// 11: the subprocess's image pauses at the subprocess's DCL.
	check(11, "the subprocess's image didn't pause and go on",
		in(parts[11], "$ SPAWN RUN ZP\n", "$ CONTINUE\n", "after the pause", "handler ran"))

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
		t.Error("a supervisor-mode AST is active at the end")
	}
}
