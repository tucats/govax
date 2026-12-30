package multitest_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestProcessAbuseRandom209: programs that damage what is theirs to
// damage, chosen at random, in an unprivileged user's session of a
// multiuser system that must stay up (docs/planning/PHASE-209 - a
// process's failure.md, subtask 5). Each program (random209Program)
// sets some things up (condition handlers, exception vectors, an exit
// handler, an AST), writes values that make trouble over its own call
// frames, registers, and stack, and then ends in one of the ways a
// program ends: $EXIT, RET, a fault, LIB$SIGNAL or LIB$STOP, $UNWIND, a
// jump somewhere it shouldn't go, an instruction it may not execute. Its
// handlers answer at random too, and damage the condition's arrays.
//
// Whatever a program does:
//
//   - the system runs on, and so does the operator's session;
//   - the user's own session, whose command interpreter is in the same
//     process and whose call frame is on the same stack, takes the next
//     command, runs a sound program at the end, and logs out;
//   - nothing halts, and the user is shown none of govax's own text;
//   - what a program held of its process's quotas (ASTs, timer queue
//     entries, I/O requests, bytes, files, locks) is given back when it
//     has ended: the counts are where they were before the first one;
//   - no failure of govax's own is reported to the operator: a program's
//     damage to itself is answered as VMS answers it, with a condition.
//     A report here is a return someone wrote for what couldn't happen
//     that a program can reach, and is to be given VMS's answer.
//
// Some of the programs are then run as detached processes, which have no
// command interpreter to go back to: each must be gone afterwards.
//
// It runs with paging off, govax's default, where the user stack's size
// is fixed, and with paging on, where the stack grows to wherever a
// program points it.
//
// A program is its number: GOVAX_ABUSE_SEED=s starts at program s, and
// GOVAX_ABUSE_RANDOM=n runs n programs instead of random209Programs, to
// look further. GOVAX_ABUSE_KEEP=dir keeps each program's source there,
// the whole of the user's session, transcript-s.txt, and the name of the
// program now running, running.txt.
func TestProcessAbuseRandom209(t *testing.T) {
	testproc.Parallel(t)

	count, first := random209Programs, 1

	if n, err := strconv.Atoi(os.Getenv("GOVAX_ABUSE_RANDOM")); err == nil {
		count = n
	}

	if n, err := strconv.Atoi(os.Getenv("GOVAX_ABUSE_SEED")); err == nil {
		first = n
	}

	t.Run("fixed stack", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		random209Run(t, first, count, nil)
	})

	t.Run("paging", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		random209Run(t, first+count, count, map[string]string{"vax.sysgen.paging.enable": "true"})
	})
}

// random209Programs is the number of programs each of the test's two
// runs makes.
const random209Programs = 40

// random209Run makes count programs, numbered from first, and runs them
// at a system with settings.
func random209Run(t *testing.T, first, count int, settings map[string]string) {
	t.Helper()

	s := multitest.New(t, multitest.Options{
		System: true, Homes: true, Accounts: []corevms.UserAccount{alice}, Settings: settings,
		// A program that the user has to stop costs random209Patience.
		Budget: time.Minute + time.Duration(count)*time.Second,
	})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// The user's quota counts, before the first program and after each
	// (quotaCountsProcedure).
	s.WriteFile("DUA1:[ALICE]Q.COM", quotaCountsProcedure)
	remote.Type("SET NOON", "@Q")

	sources := map[string]string{}

	// stopped are the programs that ran until the user stopped them
	// (random209Watch).
	var names, detached, stopped []string

	// mark is how much the terminal had written when the last program
	// ended, which the watch of the next reads from.
	mark := 0

	for n := first; n < first+count; n++ {
		name := fmt.Sprintf("R%d", n)
		lines := random209Program(n)

		sources[name] = strings.Join(lines, "\n") + "\n"
		names = append(names, name)

		s.WriteFile("DUA1:[ALICE]"+name+".MAR", lines...)

		if dir := os.Getenv("GOVAX_ABUSE_KEEP"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+".mar"), []byte(sources[name]), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		remote.Type("MACRO "+name, "LINK "+name, "RUN "+name)
		random209Watch(s, remote, name, &mark, &stopped)
		remote.Type("SHOW SYMBOL $STATUS", "@Q")

		// Every fourth one runs again with no command interpreter.
		if n%4 == 0 {
			detached = append(detached, name)
		}
	}

	for _, name := range detached {
		remote.Type("RUN/DETACHED/INPUT=NL:/OUTPUT=NL:/PROCESS_NAME=D209" + name + " DUA1:[ALICE]" + name)
	}

	// A sound program at the end: the session's process is whole.
	security1Program(s, "XFINE", nil, "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$EXIT")
	remote.Type("WAIT 0:00:01", "SHOW SYSTEM", "MACRO XFINE", "LINK XFINE", "RUN XFINE", "SHOW SYMBOL $STATUS",
		"SHOW TIME", "LOGOUT")
	op.Type("WAIT 0:00:02", "SHOW TIME")

	err = s.Run()

	if dir := os.Getenv("GOVAX_ABUSE_KEEP"); dir != "" {
		name := filepath.Join(dir, fmt.Sprintf("transcript-%d.txt", first))
		if err := os.WriteFile(name, []byte(remote.Transcript()), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, random209Tail(remote.Transcript()), op.Transcript())
	}

	got, console := remote.Transcript(), op.Transcript()

	if !strings.Contains(console, "$ SHOW TIME\n  ") {
		t.Errorf("the operator's session didn't go on:\n%s", console)
	}

	// Each program ran, and DCL took the next command after it.
	for _, name := range names {
		_, after, ran := strings.Cut(got, "$ RUN "+name+"\n")
		run, rest, done := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		if !ran || !done || !strings.Contains(status, "$STATUS == ") {
			t.Errorf("%s didn't run to DCL's next prompt:\n%s", name, sources[name])

			continue
		}

		// What a program writes is VMS's own messages for its
		// conditions, never govax's text; and nothing halts.
		// (%GOVAX-E-NOTIMPL, for a jump into a service govax hasn't,
		// is a message of govax's for users, and may appear.)
		for _, bad := range []string{"HALT", "BUGCHECK", "rtl:", "corevms:", "runtime error", "PANIC", "PROCFAIL", "GOVAX-I-CAUSE"} {
			if strings.Contains(run, bad) {
				t.Errorf("%s shows %q:\n%s\nits source:\n%s", name, bad, run, sources[name])
			}
		}

		if strings.Contains(status, "000002A4") {
			t.Errorf("%s ended with SS$_BUGCHECK:\n%s\nits source:\n%s", name, run, sources[name])
		}
	}

	if len(stopped) > 0 {
		t.Logf("stopped with Ctrl/Y and STOP: %s", strings.Join(stopped, ", "))
	}

	// Nothing that a program held of its process's quotas outlives it,
	// however it ended: the counts after each are the counts before the
	// first (docs/planning/PHASE-212 - process quotas.md, subtask 9).
	if counts := quotaCounts(got); len(counts) != len(names)+1 {
		t.Errorf("the session shows %d lines of quota counts, want %d", len(counts), len(names)+1)
	} else {
		for i, name := range names {
			if counts[i+1] != counts[0] {
				t.Errorf("%s left the quota counts at %q; they were %q before it:\n%s",
					name, counts[i+1], counts[0], sources[name])
			}
		}
	}

	// No failure of govax's own was reported, here or from the detached
	// processes.
	if strings.Contains(console, "PROCFAIL") || strings.Contains(s.Out.String(), "PROCFAIL") {
		t.Errorf("a failure of govax's own was reported:\n%s\n%s", console, s.Out.String())
	}

	// The detached processes are gone, and the session is sound.
	_, after, _ := strings.Cut(got, "$ SHOW SYSTEM\n")
	system, rest, _ := strings.Cut(after, "$ MACRO XFINE\n")

	if strings.Contains(system, "D209") {
		t.Errorf("a detached process is still there:\n%s", system)
	}

	if !strings.Contains(rest, "$ RUN XFINE\n$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X00000001\"") {
		t.Errorf("a sound program doesn't run afterwards:\n%s", rest)
	}

	if !strings.Contains(rest, "logged out at") {
		t.Errorf("ALICE didn't log out:\n%s", rest)
	}
}

// random209Patience is how long a program may run before the user stops
// it. The programs that end do so in milliseconds.
const random209Patience = 10 * time.Second

// random209Watch adds to l's script, after the RUN of program name, what
// a user does about a program that doesn't end: Ctrl/Y, and STOP. A
// program can make one that never ends out of what is its own: a chain
// of call frames that loops back on itself has VMS's search for a
// condition handler, and govax's, go round it for ever (corevms's
// searchSlice). That is a busy process, not a stopped system: the others
// run on, and the user interrupts it as any other. So is a program that
// waits for something that never comes (a jump into the system service
// vector may land in $HIBER), which the watch sees when no process has
// anything to do (random209Idle). A program stopped either way is added
// to stopped.
//
// The two steps type nothing for a program that ended by itself, which
// is every one of the test's own; a search across more programs
// (GOVAX_ABUSE_RANDOM) finds the others. mark is the caller's, shared by
// the watches of one session.
func random209Watch(s *multitest.System, l *multitest.Line, name string, mark *int, stopped *[]string) {
	var (
		started     time.Time
		interrupted bool
	)

	// atPrompt reports whether DCL has prompted since the RUN was
	// echoed: the image is over, or interrupted. It is asked often, so
	// it reads only what the terminal has written since the
	// program before this one ended (mark), not the whole session.
	clean := strings.NewReplacer("\r", "", "\x00", "")

	atPrompt := func() bool {
		text := clean.Replace(l.RawOutput()[*mark:])
		at := strings.LastIndex(text, "RUN "+name+"\n")

		return at >= 0 && strings.HasSuffix(text[at:], "\n$ ")
	}

	l.KeysWhen(func() bool {
		if started.IsZero() {
			started = time.Now()

			// The program now running, for whoever is looking for the
			// one that a long search stopped at.
			if dir := os.Getenv("GOVAX_ABUSE_KEEP"); dir != "" {
				_ = os.WriteFile(filepath.Join(dir, "running.txt"), []byte(name+"\n"), 0o600)
			}
		}

		return atPrompt() || time.Since(started) > random209Patience || random209Idle(s)
	}, func() string {
		if atPrompt() {
			return ""
		}

		interrupted = true
		*stopped = append(*stopped, name)

		return "\x19"
	})

	l.KeysWhen(func() bool { return !interrupted || atPrompt() }, func() string {
		*mark = len(l.RawOutput())

		if !interrupted {
			return ""
		}

		return "STOP\r"
	})
}

// random209Idle reports whether the system has nothing to do and nothing
// to wait for: no process is current or computable, and no timer is due.
// With a program running at the user's terminal, that is a program that
// waits for ever.
func random209Idle(s *multitest.System) bool {
	sched := s.C.RTL.Scheduler()
	_, current := sched.Current()

	return !current && len(sched.Computable()) == 0 && !s.C.RTL.System.TimerPending()
}

// random209Tail is the last part of a transcript, enough to see where a
// run stopped.
func random209Tail(text string) string {
	const keep = 3000
	if len(text) > keep {
		return "...\n" + text[len(text)-keep:]
	}

	return text
}

// random209Limit is the number of calls a generated program's condition
// handler takes before it ends the image: what makes every program end,
// whatever its handler answers (a handler that says "continue" to a
// fault is called for the same fault again).
const random209Limit = 6

// random209Nasty are the values the programs store where an address or a
// count belongs. None is an address in a program's own code, so that no
// stored return address or handler makes a loop of the program's own
// instructions: with the handler's limit, that is what makes every
// program end. They are: nothing, small numbers that are addresses in
// page 0, the report's 7F7F7F7F, addresses at the top of P1 (the
// system service vector's start, SYS$SRCHANDLER, the user stack's top
// and a longword below it), system space, all ones, the address the
// console's call of an image returns to, the largest P1 address, and a
// large count.
var random209Nasty = []string{
	"0", "1", "4", "^X200", "^X7F7F7F7F", "^X7FFEDE00", "^X7FFEE118", "^X7FE00000", "^X7FDFFFFC",
	"^X80000000", "^X80000010", "^XFFFFFFFF", "^XFFFFDEAF", "^X7FFFFFFF", "^X00FFFFFF",
}

// random209Program is program n's MACRO source: its lines. The same n
// always gives the same program.
func random209Program(n int) []string {
	r := rand.New(rand.NewPCG(uint64(n), 209))
	g := &random209Gen{r: r}

	lines := []string{
		fmt.Sprintf("\t.TITLE\tR%d", n),
		"\t.PSECT\tDATA,NOEXE,WRT,LONG",
		"COUNT:\t.LONG\t0",
		"XST:\t.LONG\t0",
		"EXH:\t.LONG\t0",
		"\t.ADDRESS XH",
		"\t.LONG\t1",
		"\t.ADDRESS XST",
		"CELL:\t.LONG\t" + g.value() + "," + g.value() + "," + g.value() + "," + g.value(),
		"RANGE:\t.LONG\t0,0",
		"\t.BLKL\t64", // room, when a program points its stack here
		"ROOM:\t.LONG\t0",
		"\t.PSECT\tCODE,EXE,NOWRT,LONG",
		"\t.ENTRY\tSTART,^M<R2,R3,R4,R5>",
	}

	// The main routine sets up, perhaps calls MID (which sets up,
	// damages, and ends), then damages and ends itself.
	lines = append(lines, g.some(g.setup, 0, 3)...)

	nested := r.IntN(3) > 0
	if nested {
		lines = append(lines, "\tCALLS\t#0,MID")
	}

	lines = append(lines, g.some(g.damage, 0, 4)...)
	lines = append(lines, g.ending()...)

	// If the ending came back (a condition a handler continued, a
	// service that returned), the image exits.
	lines = append(lines, "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$EXIT", "\tRET")

	lines = append(lines, "\t.ENTRY\tMID,^M<R2,R3>")
	lines = append(lines, g.some(g.setup, 0, 2)...)
	lines = append(lines, g.some(g.damage, 1, 4)...)
	lines = append(lines, g.ending()...)
	lines = append(lines, "\tRET")

	// The condition handler: after random209Limit calls it ends the
	// image; until then it does one thing and gives one answer.
	lines = append(lines,
		"\t.ENTRY\tH,^M<R2,R3>",
		"\tINCL\tCOUNT",
		fmt.Sprintf("\tCMPL\tCOUNT,#%d", random209Limit),
		"\tBLSS\t10$",
		"\tPUSHL\t#3",
		"\tCALLS\t#1,G^SYS$EXIT",
		"10$:")
	lines = append(lines, g.handler()...)
	lines = append(lines, "\tRET")

	// The exit handler, the AST routine, and a routine that calls
	// itself until the stack is used up.
	lines = append(lines, "\t.ENTRY\tXH,^M<R2>")
	if r.IntN(3) == 0 {
		lines = append(lines, g.ending()...)
	}

	lines = append(lines, "\tRET",
		"\t.ENTRY\tAST,^M<R2>")
	if r.IntN(3) == 0 {
		lines = append(lines, g.some(g.damage, 1, 2)...)
	}

	lines = append(lines, "\tRET",
		"\t.ENTRY\tREC,^M<R2,R3,R4,R5,R6,R7,R8,R9,R10,R11>",
		"\tCALLS\t#0,REC",
		"\tRET",
		"\t.END\tSTART")

	return lines
}

// random209Gen makes the pieces of one program.
type random209Gen struct {
	r *rand.Rand
}

// value is a value to store where an address or a count belongs, as a
// MACRO expression.
func (g *random209Gen) value() string {
	return random209Nasty[g.r.IntN(len(random209Nasty))]
}

// pick is one of choices.
func (g *random209Gen) pick(choices ...string) string {
	return choices[g.r.IntN(len(choices))]
}

// some is between low and high pieces from make, one after another.
func (g *random209Gen) some(make func() []string, low, high int) []string {
	var lines []string

	for range low + g.r.IntN(high-low+1) {
		lines = append(lines, make()...)
	}

	return lines
}

// offset is a longword's offset in or just past a call frame: the
// frame's five longwords (handler, mask and PSW, saved AP, FP, and PC),
// the registers saved after them, and what is above.
func (g *random209Gen) offset() int {
	return 4 * g.r.IntN(20)
}

// handlerAddress is a condition handler to establish: H, most often, or
// a value that is no routine.
func (g *random209Gen) handlerAddress() string {
	if g.r.IntN(3) > 0 {
		return "PUSHAB\tH"
	}

	return "PUSHL\t#" + g.value()
}

// setup is one thing a program arranges before it does damage.
func (g *random209Gen) setup() []string {
	switch g.r.IntN(7) {
	case 0, 1: // a condition handler for this frame
		return []string{"\tMOVAB\tH,(FP)"}

	case 2: // an exit handler
		return []string{"\tPUSHAB\tEXH", "\tCALLS\t#1,G^SYS$DCLEXH"}

	case 3: // an exception vector: $SETEXV vector, addres, prvhnd, acmode
		return []string{
			"\tPUSHL\t#3",
			"\tCLRL\t-(SP)",
			"\t" + g.handlerAddress(),
			fmt.Sprintf("\tPUSHL\t#%d", g.r.IntN(3)),
			"\tCALLS\t#4,G^SYS$SETEXV",
		}

	case 4: // an AST at once: $DCLAST astadr, astprm, acmode
		routine := "PUSHAB\tAST"
		if g.r.IntN(2) == 0 {
			routine = "PUSHL\t#" + g.value()
		}

		return []string{"\tPUSHL\t#3", "\tPUSHL\t#" + g.value(), "\t" + routine, "\tCALLS\t#3,G^SYS$DCLAST"}

	case 5: // LIB$ESTABLISH
		return []string{"\t" + g.handlerAddress(), "\tCALLS\t#1,G^LIB$ESTABLISH"}

	default: // ASTs off, or on
		return []string{fmt.Sprintf("\tPUSHL\t#%d", g.r.IntN(2)), "\tCALLS\t#1,G^SYS$SETAST"}
	}
}

// damage is one thing a program writes over that is its own.
func (g *random209Gen) damage() []string {
	switch g.r.IntN(12) {
	case 0, 1, 2: // a longword of this frame or above it
		return []string{fmt.Sprintf("\tMOVL\t#%s,%d(FP)", g.value(), g.offset())}

	case 3: // a longword on the stack
		return []string{fmt.Sprintf("\tMOVL\t#%s,%d(SP)", g.value(), g.offset())}

	case 4: // a run of them
		return []string{
			fmt.Sprintf("\tMOVL\t#%d,R0", 1+g.r.IntN(48)),
			fmt.Sprintf("\tMOVAL\t%d(%s),R1", g.offset(), g.pick("FP", "SP")),
			"1$:\tMOVL\t#" + g.value() + ",(R1)+",
			"\tSOBGTR\tR0,1$",
		}

	case 5: // the frame pointer or the argument pointer
		return []string{"\tMOVL\t#" + g.value() + "," + g.pick("FP", "AP")}

	case 6: // the stack pointer: anywhere, or in the program's own data
		return []string{"\tMOVL\t#" + g.value() + ",SP"}

	case 7:
		return []string{"\tMOVAL\tROOM,SP"}

	case 8: // the stack pointer at a page's start, or just above one
		return []string{"\tBICL2\t#^X1FF,SP", fmt.Sprintf("\tADDL2\t#%d,SP", 4*g.r.IntN(16))}

	case 9: // a page of the stack made no-access or read-only: $SETPRT
		return []string{
			"\tBICL3\t#^X1FF," + g.pick("SP", "FP") + ",RANGE",
			fmt.Sprintf("\tSUBL2\t#%d,RANGE", 512*g.r.IntN(3)),
			"\tADDL3\t#511,RANGE,RANGE+4",
			"\tCLRL\t-(SP)",
			"\tPUSHL\t#" + g.pick("0", "^XF", "1"),
			"\tCLRQ\t-(SP)",
			"\tPUSHAL\tRANGE",
			"\tCALLS\t#5,G^SYS$SETPRT",
		}

	case 10: // a page of the stack deleted: $DELTVA
		return []string{
			"\tBICL3\t#^X1FF," + g.pick("SP", "FP") + ",RANGE",
			fmt.Sprintf("\tSUBL2\t#%d,RANGE", 512*g.r.IntN(3)),
			"\tADDL3\t#511,RANGE,RANGE+4",
			"\tCLRQ\t-(SP)",
			"\tPUSHAL\tRANGE",
			"\tCALLS\t#3,G^SYS$DELTVA",
		}

	default: // the stack's size: $ADJSTK acmode, adjust, newadr
		return []string{
			"\tPUSHAL\tRANGE",
			"\tPUSHL\t#" + g.pick("-512", "512", "-65536", "^X7FFF", "-32768"),
			"\tPUSHL\t#3",
			"\tCALLS\t#3,G^SYS$ADJSTK",
		}
	}
}

// ending is one way a program ends, or tries to.
func (g *random209Gen) ending() []string {
	cond := g.pick("^X2C", "^X870", "1", "0", "^XC", "^X10000004", "^XFFFFFFFF", "^X8364")

	switch g.r.IntN(20) {
	case 0, 1:
		return []string{"\tPUSHL\t#" + g.pick("1", "0", "^X2C", "^X10000004"), "\tCALLS\t#1,G^SYS$EXIT"}

	case 2:
		return []string{"\tRET"}

	case 3, 4:
		return []string{"\tCLRL\tR1", "\tDIVL3\tR1,#1,R0"}

	case 5, 6:
		return []string{"\t" + g.pick("CLRL", "TSTL") + "\t@#" + g.value()}

	case 7, 8:
		return []string{"\tPUSHL\t#" + cond, "\tCALLS\t#1,G^LIB$SIGNAL"}

	case 9:
		return []string{"\tPUSHL\t#" + cond, "\tCALLS\t#1,G^LIB$STOP"}

	case 10:
		return []string{"\tJMP\t" + g.pick("G^SYS$SRCHANDLER", "G^LIB$SIGNAL+2", "G^LIB$STOP+2", "G^SYS$EXIT+2", "G^SYS$UNWIND+2")}

	case 11:
		return []string{"\tJMP\t@#" + g.value()}

	case 12: // an instruction user mode may not execute, or that traps
		return []string{"\t" + g.pick("HALT", "BPT", "REI", "LDPCTX", "SVPCTX", ".BYTE\t^XFF,^XFF", ".BYTE\t^XFD,^XFF")}

	case 13:
		return []string{fmt.Sprintf("\t%s\t#%d", g.pick("CHMU", "CHMS", "CHME", "CHMK"), g.r.IntN(300))}

	case 14: // XFC, govax's door into Go, with any selector
		return []string{fmt.Sprintf("\t.BYTE\t^XFC,%d", g.r.IntN(256))}

	case 15: // a call of something that is no routine
		return []string{fmt.Sprintf("\tCALLS\t#%d,@#%s", g.r.IntN(4), g.value())}

	case 16: // a call with an argument list that is none
		return []string{"\tCALLG\t@#" + g.value() + "," + g.pick("G^LIB$SIGNAL", "G^LIB$STOP", "G^SYS$EXIT", "G^SYS$UNWIND")}

	case 17: // $UNWIND outside a handler, or to a depth that isn't there
		return []string{"\tCLRL\t-(SP)", "\t" + g.pick("CLRL\t-(SP)", "PUSHAL\tCELL"), "\tCALLS\t#2,G^SYS$UNWIND"}

	case 18: // the stack used up
		return []string{"\tCALLS\t#0,REC"}

	default: // LIB$SIG_TO_RET and LIB$MATCH_COND with arguments that are none
		return []string{
			"\tPUSHL\t#" + g.value(),
			"\tPUSHL\t#" + g.value(),
			"\tCALLS\t#2," + g.pick("G^LIB$SIG_TO_RET", "G^LIB$MATCH_COND", "G^LIB$SIG_TO_STOP", "G^LIB$REVERT"),
		}
	}
}

// handler is what the condition handler does with a call, after its
// count: its arguments are the signal array's address, at 4(AP), and the
// mechanism array's, at 8(AP). Its answer is the R0 it leaves.
func (g *random209Gen) handler() []string {
	answer := "\t" + g.pick("CLRL\tR0", "MOVL\t#1,R0", "MOVL\t#^X918,R0", "MOVL\t#"+g.value()+",R0")

	switch g.r.IntN(12) {
	case 0, 1: // an answer, and no more
		return []string{answer}

	case 2: // $UNWIND to the establisher's caller, or to a depth
		return []string{"\tCLRL\t-(SP)", "\t" + g.pick("CLRL\t-(SP)", "PUSHAL\tCELL"), "\tCALLS\t#2,G^SYS$UNWIND", answer}

	case 3: // the signal array's count, or its condition
		return []string{"\tMOVL\t4(AP),R2", fmt.Sprintf("\tMOVL\t#%s,%d(R2)", g.value(), 4*g.r.IntN(3)), answer}

	case 4: // the mechanism array: its count, frame, depth, R0, R1
		return []string{"\tMOVL\t8(AP),R2", fmt.Sprintf("\tMOVL\t#%s,%d(R2)", g.value(), 4*g.r.IntN(5)), answer}

	case 5: // the argument list itself
		return []string{fmt.Sprintf("\tMOVL\t#%s,%d(AP)", g.value(), 4*g.r.IntN(3)), answer}

	case 6: // the arrays' page made no-access
		return []string{
			"\tBICL3\t#^X1FF,4(AP),RANGE",
			"\tADDL3\t#511,RANGE,RANGE+4",
			"\tCLRQ\t-(SP)",
			"\tCLRQ\t-(SP)",
			"\tPUSHAL\tRANGE",
			"\tCALLS\t#5,G^SYS$SETPRT",
			answer,
		}

	case 7: // a condition of its own
		return append(g.ending(), answer)

	case 8: // LIB$SIG_TO_RET, as a handler calls it
		return []string{"\tPUSHL\t8(AP)", "\tPUSHL\t4(AP)", "\tCALLS\t#2," + g.pick("G^LIB$SIG_TO_RET", "G^LIB$SIG_TO_STOP"), answer}

	case 9: // its own frame, then its return
		return []string{fmt.Sprintf("\tMOVL\t#%s,%d(FP)", g.value(), 4*g.r.IntN(5)), answer}

	case 10: // the establisher's frame
		return []string{"\tMOVL\t8(AP),R2", "\tMOVL\t4(R2),R3", fmt.Sprintf("\tMOVL\t#%s,%d(R3)", g.value(), 4*g.r.IntN(5)), answer}

	default: // the stack pointer, then its return
		return []string{"\tMOVL\t#" + g.value() + ",SP", answer}
	}
}
