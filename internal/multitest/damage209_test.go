package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// TestImageDamage209: what an image does to its own stack, PSL, and call
// frames ends with the image (docs/planning/PHASE-209 - a process's
// failure.md, subtask 5). Each program here is one that
// TestProcessAbuseRandom209's programs found: it took the user's session
// with it, or the whole system. In an unprivileged user's session of a
// multiuser system:
//
//   - XDELSTK deletes the page its stack pointer is in ($DELTVA) and
//     signals. It ends with the access violation and nothing said, there
//     being no stack to say it on. The page stayed deleted, and the
//     command interpreter, whose call frame is on that page, was deleted
//     at its next step.
//   - XPROSTK takes away its own access to the page below ($SETPRT) and
//     exits, and XDEEP, a sound program that uses four pages of stack,
//     runs after it. The page stayed protected: every later image that
//     reached it failed.
//   - XWIPE stores 7FFFFFFF in every longword from its stack pointer to
//     the stack's top, over the command interpreter's call frame and
//     argument list, and exits. The interpreter's next step read its
//     argument list, 255 arguments, off the stack's end.
//   - XTBIT's exit handler returns with the T bit set in its saved PSW.
//     The image ended with T set in the PSL, and the interpreter's own
//     stub took the trace trap.
//   - XUNWL's handler asks $UNWIND for two thousand million frames of a
//     chain that loops (its frame is its own caller). The list of frames
//     grew until the host's memory was gone. It is SS$_INSFRAME now.
//   - XPSL's AST routine stores a PSL with interrupt priority level 31
//     in its frame, and returns. The AST exit loaded it; the next time
//     the scheduler came to load the process, the CPU refused the PSL,
//     and the system stopped. It is a reserved operand fault now, as
//     VMS's REI makes it.
//
// After each the session takes its next command, and at the end a
// program that faults in the ordinary way gets its message and its
// traceback. It runs with paging off, where the user stack's pages are
// the process's from its creation, and with paging on, where an image's
// activation makes them.
//
// None of the first four can reach the interpreter now
// (docs/planning/PHASE-210 - DCL in supervisor mode.md): it runs in
// supervisor mode on the supervisor stack, with a PSL of its own, and
// the user stack is made new for each image.
func TestImageDamage209(t *testing.T) {
	testproc.Parallel(t)

	for _, tc := range []struct {
		name     string
		settings map[string]string
	}{
		{"fixed stack", nil},
		{"paging", map[string]string{"vax.sysgen.paging.enable": "true"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			damage209Run(t, tc.settings)
		})
	}
}

// damage209Run is TestImageDamage209 at a system with settings.
func damage209Run(t *testing.T, settings map[string]string) {
	t.Helper()

	s := multitest.New(t, multitest.Options{
		System: true, Homes: true, Accounts: []corevms.UserAccount{alice}, Settings: settings,
	})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	// pageOf stores in RANGE the page that register is in, less below
	// bytes.
	pageOf := func(register string, below int) []string {
		return []string{
			"\tBICL3\t#^X1FF," + register + ",RANGE",
			fmt.Sprintf("\tSUBL2\t#%d,RANGE", below),
			"\tADDL3\t#511,RANGE,RANGE+4",
		}
	}

	rangeData := []string{"RANGE:\t.LONG\t0,0"}

	security1Program(s, "XDELSTK", rangeData, append(pageOf("SP", 0),
		"\tCLRQ\t-(SP)",
		"\tPUSHAL\tRANGE",
		"\tCALLS\t#3,G^SYS$DELTVA",
		"\tPUSHL\t#^X2C",
		"\tCALLS\t#1,G^LIB$SIGNAL",
		"\tRET")...)

	// $SETPRT inadr, retadr, acmode, prot, prvprt: 3 is kernel read.
	security1Program(s, "XPROSTK", rangeData, append(pageOf("SP", 512),
		"\tCLRL\t-(SP)",
		"\tPUSHL\t#3",
		"\tCLRQ\t-(SP)",
		"\tPUSHAL\tRANGE",
		"\tCALLS\t#5,G^SYS$SETPRT",
		"\tPUSHL\tR0",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\tRET")...)

	security1Program(s, "XDEEP", nil,
		"\tSUBL2\t#2048,SP",
		"\tCLRL\t(SP)",
		"\tCLRL\t1024(SP)",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\tRET")

	security1Program(s, "XWIPE", nil,
		"\tMOVL\tSP,R1",
		"10$:\tMOVL\t#^X7FFFFFFF,(R1)+",
		"\tCMPL\tR1,#^X7FE00000",
		"\tBLSSU\t10$",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\tRET")

	// The exit control block: forward link, handler, argument count,
	// and the address the status is stored at.
	security1Program(s, "XTBIT", []string{
		"XST:\t.LONG\t0",
		"EXH:\t.LONG\t0",
		"\t.ADDRESS XH",
		"\t.LONG\t1",
		"\t.ADDRESS XST",
	},
		"\tPUSHAB\tEXH",
		"\tCALLS\t#1,G^SYS$DCLEXH",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\tRET",
		"\t.ENTRY\tXH,^M<R2>",
		"\tBISW2\t#^X10,4(FP)", // T, in the PSW that RET restores
		"\tRET")

	security1Program(s, "XUNWL", []string{"DEPTH:\t.LONG\t^X7FFFFFFF"},
		"\tMOVAB\tH,(FP)",
		"\tMOVL\tFP,12(FP)", // this frame's caller: this frame
		"\tCLRL\tR1",
		"\tDIVL3\tR1,#1,R0",
		"\tRET",
		"\t.ENTRY\tH,^M<R2>",
		"\tCLRL\t-(SP)",
		"\tPUSHAL\tDEPTH",
		"\tCALLS\t#2,G^SYS$UNWIND",
		"\tPUSHL\tR0",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\tRET")

	// The AST's argument list is its frame: the count, the parameter,
	// R0, R1, the PC, and the PSL, at 20(AP). 03DF0000 is user mode,
	// from user mode, at IPL 31.
	security1Program(s, "XPSL", nil,
		"\tPUSHL\t#3",
		"\tCLRL\t-(SP)",
		"\tPUSHAB\tAST",
		"\tCALLS\t#3,G^SYS$DCLAST",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\tRET",
		"\t.ENTRY\tAST,^M<R2>",
		"\tMOVL\t#^X03DF0000,20(AP)",
		"\tRET")

	security1Program(s, "XFAULT2", nil,
		"\tCLRL\t@#0",
		"\tRET")

	programs := []string{"XDELSTK", "XPROSTK", "XDEEP", "XWIPE", "XTBIT", "XUNWL", "XPSL", "XFAULT2"}
	got, operator, out := security1Sessions(t, s, programs)

	want := map[string]string{
		"XDELSTK": "%X1000000C",
		"XPROSTK": "%X00000001",
		"XDEEP":   "%X00000001",
		"XWIPE":   "%X00000001",
		"XTBIT":   "%X00000001",
		"XUNWL":   fmt.Sprintf("%%X%08X", vmsdef.Symbols["SS$_INSFRAME"]),
		"XPSL":    "%X10000454",
		"XFAULT2": "%X1000000C",
	}

	for _, p := range programs {
		run := security1Output(got, "RUN "+p)
		_, after, _ := strings.Cut(got, "$ RUN "+p+"\n")
		status := security1Output(after, "SHOW SYMBOL $STATUS")

		if !strings.Contains(status, `$STATUS == "`+want[p]+`"`) {
			t.Errorf("%s: %s, want %s; it wrote:\n%s", p, strings.TrimSpace(status), want[p], run)
		}

		for _, bad := range []string{"HALT", "BUGCHECK", "PROCFAIL", "rtl:", "TBIT"} {
			if strings.Contains(run, bad) {
				t.Errorf("%s shows %q:\n%s", p, bad, run)
			}
		}
	}

	// XPSL's refused PSL is the program's own reserved operand fault.
	if run := security1Output(got, "RUN XPSL"); !strings.Contains(run, "%SYSTEM-F-ROPRAND, reserved operand fault") {
		t.Errorf("XPSL wrote:\n%s", run)
	}

	// The last program's fault is reported as any is: a message and a
	// traceback, on a stack that is whole.
	run := security1Output(got, "RUN XFAULT2")
	if !strings.Contains(run, "%SYSTEM-F-ACCVIO, access violation, reason mask=04, virtual address=00000000") ||
		!strings.Contains(run, "%TRACE-F-TRACEBACK") {
		t.Errorf("XFAULT2 wrote:\n%s", run)
	}

	if strings.Contains(operator, "PROCFAIL") || strings.Contains(out, "PROCFAIL") {
		t.Errorf("a failure of govax's own was reported:\n%s\n%s", operator, out)
	}
}

// TestSearchLoop209: a program whose chain of call frames loops (its
// frame is its own caller, with no handler) and which then faults. The
// search for a condition handler follows the chain and never comes to
// its end, on VMS as in govax: a process that computes for ever, which
// its user interrupts. In govax the search is Go, run inside one
// instruction of the process, and it never came back: nothing else in
// the system ran again, and no key was looked at. Now it takes its
// turns (corevms's searchSlice): while XLOOP searches, the operator's
// session goes on, and the user's Ctrl/Y and STOP end the image
// (docs/planning/PHASE-209 - a process's failure.md, subtask 5).
func TestSearchLoop209(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	security1Program(s, "XLOOP", nil,
		"\tMOVL\tFP,12(FP)",
		"\tCLRL\t(FP)",
		"\tCLRL\t@#0",
		"\tRET")

	security1Program(s, "XFINE", nil, "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$EXIT")

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// The operator's commands are typed only once XLOOP is running, so
	// they are carried out while it searches.
	looping := func() bool { return strings.Contains(remote.Transcript(), "$ RUN XLOOP\n") }

	// (TypeWhen, because a line that Type adds waits for the machine to
	// be idle, which it isn't again until XLOOP is stopped.)
	shown := func() bool {
		text := op.Transcript()

		return strings.Contains(text, "ALICE") && strings.HasSuffix(text, "\n$ ")
	}

	op.TypeWhen(looping, "SHOW SYSTEM")
	op.TypeWhen(shown, "SHOW TIME")

	remote.Type("SET NOON", "MACRO XLOOP", "LINK XLOOP", "MACRO XFINE", "LINK XFINE", "RUN XLOOP")

	// Ctrl/Y once the operator's commands are done, with XLOOP still
	// searching; then STOP, and a sound program.
	remote.TypeWhen(func() bool { return strings.Contains(op.Transcript(), "$ SHOW TIME\n  ") }, "\x19")
	remote.Type("STOP", "RUN XFINE", "SHOW SYMBOL $STATUS", "SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	got, operator := remote.Transcript(), op.Transcript()

	// The operator saw ALICE's process computing, not waiting.
	system := security1Output(operator, "SHOW SYSTEM")
	if !strings.Contains(system, "ALICE") || !strings.Contains(operator, "$ SHOW TIME\n  ") {
		t.Errorf("the operator's session while XLOOP searched:\n%s", operator)
	}

	for _, line := range strings.Split(system, "\n") {
		if strings.Contains(line, "ALICE") && !strings.Contains(line, " COM ") && !strings.Contains(line, " CUR ") {
			t.Errorf("ALICE's process while XLOOP searched, want it computable:\n%s", line)
		}
	}

	_, after, found := strings.Cut(got, "$ RUN XLOOP\n")
	if !found || !strings.Contains(after, "Interrupt") || !strings.Contains(after, "$ STOP\n") {
		t.Errorf("XLOOP wasn't interrupted and stopped:\n%s", got)
	}

	if !strings.Contains(after, "$ RUN XFINE\n$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X00000001\"") ||
		!strings.Contains(after, "logged out at") {
		t.Errorf("ALICE's session after XLOOP:\n%s", after)
	}

	for _, bad := range []string{"HALT", "BUGCHECK", "PROCFAIL"} {
		if strings.Contains(got, bad) || strings.Contains(operator, bad) || strings.Contains(s.Out.String(), bad) {
			t.Errorf("%q is shown:\n%s\n%s\n%s", bad, got, operator, s.Out.String())
		}
	}
}

// TestControlYDeaf209: a program can't make itself deaf to Ctrl/Y. DCL
// interrupts an image with an AST of its own, which on VMS is a
// supervisor-mode one: an image that disables its ASTs ($SETAST), or
// whose AST routine never returns, is interrupted all the same, and its
// user stops it. govax delivered DCL's as a user-mode AST, which either
// program held back for good: the session could only be deleted by
// someone else (corevms/ast.go's "The command interpreter's AST").
//
// XDEAF disables its ASTs and loops; XASTLP loops in an AST routine;
// XDEAFS disables its ASTs and has a chain of frames that loops searched
// (TestProcessAbuseRandom209's R5201). Each is interrupted and stopped.
// XCONT disables its ASTs and sleeps half a second: interrupted and
// continued, it ends as it would have, DCL's AST gone from beneath it.
func TestControlYDeaf209(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	// Each program writes a line once it has done what makes it deaf,
	// so the Ctrl/Y is typed after that and not before.
	said := []string{"SAID:\t.ASCID\t/deaf now/"}
	deaf := []string{
		"\tPUSHL\t#0",
		"\tCALLS\t#1,G^SYS$SETAST",
		"\tPUSHAQ\tSAID",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
	}

	security1Program(s, "XDEAF", said, append(deaf[:4:4], "10$:\tBRB\t10$")...)

	security1Program(s, "XASTLP", said,
		"\tCLRQ\t-(SP)",
		"\tPUSHAL\tAST",
		"\tCALLS\t#3,G^SYS$DCLAST",
		"\tCALLS\t#0,G^SYS$HIBER",
		"\tRET",
		"\t.ENTRY\tAST,^M<>",
		"\tPUSHAQ\tSAID",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
		"10$:\tBRB\t10$")

	security1Program(s, "XDEAFS", said, append(deaf[:4:4],
		"\tMOVL\tFP,12(FP)",
		"\tCLRL\t(FP)",
		"\tCLRL\t@#0")...)

	security1Program(s, "XCONT", append(said[:1:1], "HALF:\t.LONG\t-5000000,-1"), append(deaf[:4:4],
		"\tCLRQ\t-(SP)",
		"\tPUSHAQ\tHALF",
		"\tCLRQ\t-(SP)",
		"\tCALLS\t#5,G^SYS$SCHDWK",
		"\tCALLS\t#0,G^SYS$HIBER",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT")...)

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	programs := []string{"XDEAF", "XASTLP", "XDEAFS", "XCONT"}

	remote.Type("SET NOON")

	for _, name := range programs {
		remote.Type("MACRO "+name, "LINK "+name)
	}

	for _, name := range programs {
		run := "$ RUN " + name + "\n"

		remote.Type("RUN " + name)
		remote.TypeWhen(func() bool {
			_, after, found := strings.Cut(remote.Transcript(), run)

			return found && strings.Contains(after, "deaf now")
		}, "\x19")

		if name == "XCONT" {
			remote.Type("CONTINUE", "SHOW SYMBOL $STATUS")
		} else {
			remote.Type("STOP")
		}
	}

	remote.Type("SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s", err, remote.Transcript())
	}

	got := remote.Transcript()

	for _, name := range programs {
		_, after, found := strings.Cut(got, "$ RUN "+name+"\n")
		if !found {
			t.Errorf("%s wasn't run:\n%s", name, got)

			continue
		}

		// The line, the interrupt, and DCL's prompt with the command
		// that answers it.
		answer := "$ STOP\n"
		if name == "XCONT" {
			answer = "$ CONTINUE\n$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X00000001\""
		}

		line := strings.Index(after, "deaf now")
		interrupt := strings.Index(after, "Interrupt")
		answered := strings.Index(after, answer)

		if line < 0 || interrupt < line || answered < interrupt {
			t.Errorf("%s wasn't interrupted and answered (%q):\n%s", name, answer, after)
		}
	}

	if !strings.Contains(got, "$ SHOW TIME\n  ") || !strings.Contains(got, "logged out at") {
		t.Errorf("ALICE's session didn't go on to its end:\n%s", got)
	}

	for _, bad := range []string{"HALT", "BUGCHECK", "PROCFAIL"} {
		if strings.Contains(got, bad) || strings.Contains(s.Out.String(), bad) {
			t.Errorf("%q is shown:\n%s\n%s", bad, got, s.Out.String())
		}
	}
}
