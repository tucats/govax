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

// TestCLIAbuseRandom210: programs that aim at their command interpreter,
// chosen at random, in an unprivileged user's session of a multiuser
// system that must stay up (docs/planning/PHASE-210 - DCL in supervisor
// mode.md, subtask 8). It is TestProcessAbuseRandom209 again, whose
// programs damage what is theirs, with what a program can try against
// DCL, which is in the same process in supervisor mode on a stack of its
// own:
//
//   - DCL's code: the stub's four entries, whose address a program reads
//     from DCL's exit control block on the supervisor stack (user mode
//     may read that stack), jumped to, called, declared as an exit
//     handler, an AST routine, an exception vector, or a change mode
//     handler; and the shim's XFC, DCL's door into Go, executed in user
//     mode.
//   - DCL's stack: $SETPRT, $DELTVA, $CRETVA, $ADJSTK, and $EXPREG aimed
//     at the supervisor stack and the guard page below it, for every
//     access mode; stores there; the program's own stack pointer put
//     there.
//   - DCL's handlers: $DCLEXH with DCL's own exit control block, $CANEXH
//     of it, $DCLCMH, $SETEXV and $DCLAST for inner modes, system
//     service failure exceptions, and the PSL's trap enables and T bit.
//   - The ways into DCL: CHMS with any code, with and without a stack
//     to take the trap on, the other CHMx instructions, an REI with a
//     supervisor-mode PSL, LIB$PAUSE, and $FORCEX of itself.
//
// And Ctrl/Y typed at moments of its own: while a program that never
// ends is looping in whatever state it put itself in, or some way into a
// program's run, wherever that falls (the programs take their time
// between one piece and the next, random210Gen's delay). The user answers the interrupt
// with STOP, EXIT, CONTINUE (and another Ctrl/Y), a command that runs
// another image, or a command that runs none and leaves the image
// interrupted. After each program the user types STOP, EXIT, or the RUN
// of another image, which ends an image that was left interrupted or
// paused, by each of the three ways that DCL ends one.
//
// What must hold is what holds there: the system and the operator's
// session run on, DCL takes the next command after each program, nothing
// halts, no failure of govax's own is reported, and at the end DCL's
// context is the one it began with and a sound program runs. Some of the
// programs run again as detached processes, which have no command
// interpreter, and are gone afterwards.
//
// GOVAX_ABUSE_SEED, GOVAX_ABUSE_RANDOM, and GOVAX_ABUSE_KEEP are as for
// TestProcessAbuseRandom209.
func TestCLIAbuseRandom210(t *testing.T) {
	testproc.Parallel(t)

	count, first := random210Programs, 1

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

		random210Run(t, first, count, nil)
	})

	t.Run("paging", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		random210Run(t, first+count, count, map[string]string{"vax.sysgen.paging.enable": "true"})
	})
}

// random210Programs is the number of programs each of the test's two
// runs makes.
const random210Programs = 60

// random210Answers are what the user types at the Ctrl/Y prompt.
var random210Answers = []string{"STOP", "EXIT", "CONTINUE", "RUN XFINE", "SHOW SYMBOL NO_SUCH_SYMBOL"}

// random210Run makes count programs, numbered from first, and runs them
// at a system with settings.
func random210Run(t *testing.T, first, count int, settings map[string]string) {
	t.Helper()

	s := multitest.New(t, multitest.Options{
		System: true, Homes: true, Accounts: []corevms.UserAccount{alice}, Settings: settings,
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

	// A sound program, which the user runs at a Ctrl/Y prompt and at the
	// end.
	security1Program(s, "XFINE", nil, "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$EXIT")
	remote.Type("SET NOON", "MACRO XFINE", "LINK XFINE")

	// DCL's context before any program runs.
	var before, after stubContext

	contextWhen := func(into *stubContext, line string) {
		remote.TypeWhen(func() bool {
			if !strings.HasSuffix(remote.Transcript(), "$ ") {
				return false
			}

			ctx, err := stubContextOf(s, remote.Env)
			if err != nil {
				t.Errorf("DCL's context: %v", err)
			}

			*into = ctx

			return true
		}, line)
	}

	contextWhen(&before, "! the start")

	// The user's quota counts, before the first program and after the
	// last (quotaCountsProcedure).
	s.WriteFile("DUA1:[ALICE]Q.COM", quotaCountsProcedure)
	remote.Type("@Q")

	sources := map[string]string{}

	var names, detached, stopped []string

	keys := &random210Keys{s: s, l: remote, stopped: &stopped}

	for n := first; n < first+count; n++ {
		name := fmt.Sprintf("C%d", n)
		lines, loops := random210Program(n)

		sources[name] = strings.Join(lines, "\n") + "\n"
		names = append(names, name)

		s.WriteFile("DUA1:[ALICE]"+name+".MAR", lines...)

		if dir := os.Getenv("GOVAX_ABUSE_KEEP"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+".mar"), []byte(sources[name]), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		remote.Type("MACRO "+name, "LINK "+name)
		keys.line("LINK "+name, "RUN "+name)

		// What the user does while it runs: a choice of its own, made
		// from the program's number.
		r := rand.New(rand.NewPCG(uint64(n), 2100))
		answer := random210Answers[r.IntN(len(random210Answers))]

		switch {
		case loops:
			keys.interrupt(0, true, answer)
		case r.IntN(3) == 0:
			keys.interrupt(r.IntN(16), false, answer)
		}

		keys.watch(name)
		remote.Type("SHOW SYMBOL $STATUS")

		// An image that is still there, interrupted or paused, ends
		// now, and may take its time about it.
		keys.line("SHOW SYMBOL $STATUS", []string{"STOP", "EXIT", "RUN XFINE"}[r.IntN(3)])
		keys.watch(name)

		// Every fourth one that ends by itself runs again with no
		// command interpreter.
		if n%4 == 0 && !loops {
			detached = append(detached, name)
		}
	}

	for _, name := range detached {
		remote.Type("RUN/DETACHED/INPUT=NL:/OUTPUT=NL:/PROCESS_NAME=D210" + name + " DUA1:[ALICE]" + name)
	}

	// A sound program at the end, which also lets an image that was left
	// interrupted or paused exit; then DCL's context.
	remote.Type("WAIT 0:00:01", "SHOW SYSTEM", "RUN XFINE", "SHOW SYMBOL $STATUS")
	contextWhen(&after, "! the end")
	remote.Type("@Q", "SHOW TIME", "LOGOUT")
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
		_, rest, ran := strings.Cut(got, "$ RUN "+name+"\n")
		run, rest, done := strings.Cut(rest, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		if !ran || !done || !strings.Contains(status, "$STATUS == ") {
			t.Errorf("%s didn't run to DCL's next prompt:\n%s", name, sources[name])

			continue
		}

		for _, bad := range []string{"HALT", "BUGCHECK", "rtl:", "corevms:", "console:", "runtime error", "PANIC", "PROCFAIL", "GOVAX-I-CAUSE"} {
			if strings.Contains(run, bad) {
				t.Errorf("%s shows %q:\n%s\nits source:\n%s", name, bad, run, sources[name])
			}
		}

		if strings.Contains(status, "000002A4") {
			t.Errorf("%s ended with SS$_BUGCHECK:\n%s\nits source:\n%s", name, run, sources[name])
		}
	}

	if len(stopped) > 0 {
		t.Logf("stopped with Ctrl/Y and STOP when they didn't end: %s", strings.Join(stopped, ", "))
	}

	if strings.Contains(console, "PROCFAIL") || strings.Contains(s.Out.String(), "PROCFAIL") {
		t.Errorf("a failure of govax's own was reported:\n%s\n%s", console, s.Out.String())
	}

	// The detached processes are gone, and the session is sound.
	_, rest, _ := strings.Cut(got, "$ SHOW SYSTEM\n")
	system, rest, _ := strings.Cut(rest, "$ RUN XFINE\n")

	if strings.Contains(system, "D210") {
		t.Errorf("a detached process is still there:\n%s", system)
	}

	if !strings.Contains(rest, "$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X00000001\"") {
		t.Errorf("a sound program doesn't run afterwards:\n%s", rest)
	}

	if !strings.Contains(rest, "logged out at") {
		t.Errorf("ALICE didn't log out:\n%s", rest)
	}

	// Nothing that a program held of its process's quotas is left: the
	// counts at the end are the counts at the start
	// (docs/planning/PHASE-212 - process quotas.md, subtask 9).
	if counts := quotaCounts(got); len(counts) != 2 || counts[0] != counts[1] {
		t.Errorf("the quota counts before the first program and after the last: %q", counts)
	}

	// DCL is where it began: its mode and PSL, its stack pointer, its
	// loop, and a whole user stack for the next image.
	if before != after || before.PSL != 0x02800000 || before.USP != corevms.UserStackTop {
		t.Errorf("DCL's context changed:\n  before %s\n  after  %s", before, after)
	}
}

// random210Keys types what the user types while a program runs.
type random210Keys struct {
	s *multitest.System
	l *multitest.Line

	// mark is how much the terminal had written when the user last saw
	// DCL's prompt after a line (watch).
	mark int

	// echo is the last line that the keys typed, and from how much the
	// terminal had written then: the line is done when it has been
	// echoed and DCL prompts again (settled).
	echo string
	from int

	// stopped are the programs that the watch had to stop.
	stopped *[]string
}

var random210Clean = strings.NewReplacer("\r", "", "\x00", "")

// since is what the terminal has written since it had written from
// bytes, as a transcript shows it.
func (k *random210Keys) since(from int) string {
	return random210Clean.Replace(k.l.RawOutput()[from:])
}

// prompted reports whether, since the terminal had written from bytes,
// the line echo was echoed and DCL now prompts.
func (k *random210Keys) prompted(from int, echo string) bool {
	text := k.since(from)
	at := strings.LastIndex(text, echo+"\n")

	return at >= 0 && strings.HasSuffix(text[at:], "\n$ ")
}

// promptSince reports whether the terminal has written since it had
// written from bytes, and DCL now prompts.
func (k *random210Keys) promptSince(from int) bool {
	return len(k.l.RawOutput()) > from && strings.HasSuffix(k.since(from), "$ ")
}

// typed records that the keys are typing line now, and returns its keys.
func (k *random210Keys) typed(line string) string {
	k.echo, k.from = line, len(k.l.RawOutput())

	return line + "\r"
}

// echoed reports whether the last line typed has been echoed: DCL has
// read it.
func (k *random210Keys) echoed() bool {
	return strings.Contains(k.since(k.from), k.echo+"\n")
}

// settled reports whether the last line typed is done: echoed, with
// DCL's prompt after it.
func (k *random210Keys) settled() bool {
	return k.prompted(k.from, k.echo)
}

// line adds a line to the script, typed when DCL prompts after the line
// before it, which the script typed as any line (Type).
func (k *random210Keys) line(before, line string) {
	k.l.KeysWhen(func() bool { return k.prompted(k.mark, before) }, func() string { return k.typed(line) })
}

// interrupt adds a Ctrl/Y to the script, typed while the program that
// was just run runs, and the user's answer to it. With looping the key
// waits until the program has said that it is about to loop (or has
// ended instead); else it is typed some way into the run, after the
// script has been looked at polls times, whether the program is still
// running then or not. A Ctrl/Y and a STOP at DCL's own prompt do
// nothing.
func (k *random210Keys) interrupt(polls int, looping bool, answer string) {
	var (
		started time.Time
		at      int
	)

	k.l.KeysWhen(func() bool {
		if !k.echoed() {
			return false
		}

		// A program that has ended, or that waits for what never comes,
		// leaves the system with nothing to do until the user types.
		if k.settled() || random209Idle(k.s) {
			return true
		}

		if !looping {
			polls--

			return polls < 0
		}

		if started.IsZero() {
			started = time.Now()
		}

		return strings.Contains(k.since(k.from), "LOOPING") || time.Since(started) > random209Patience
	}, func() string {
		at = len(k.l.RawOutput())

		return "\x19"
	})

	k.l.KeysWhen(func() bool { return k.promptSince(at) }, func() string { return k.typed(answer) })

	// CONTINUE: the image runs on, and is interrupted again and stopped.
	if answer != "CONTINUE" {
		return
	}

	k.l.KeysWhen(k.echoed, func() string {
		at = len(k.l.RawOutput())

		return "\x19"
	})

	k.l.KeysWhen(func() bool { return k.promptSince(at) }, func() string { return k.typed("STOP") })
}

// watch adds to the script what a user does about a line that doesn't
// come back to DCL's prompt, the RUN of program name or what the user
// typed after it: Ctrl/Y, and STOP (see random209Watch). When it is
// done, DCL prompts.
func (k *random210Keys) watch(name string) {
	var (
		started     time.Time
		at          int
		interrupted bool
	)

	keep := os.Getenv("GOVAX_ABUSE_KEEP")

	k.l.KeysWhen(func() bool {
		if started.IsZero() {
			started = time.Now()

			// The program now running, for whoever is looking for the
			// one that a long search stopped at.
			if keep != "" {
				_ = os.WriteFile(filepath.Join(keep, "running.txt"), []byte(name+"\n"), 0o600)
			}
		}

		return k.settled() || time.Since(started) > random209Patience || (k.echoed() && random209Idle(k.s))
	}, func() string {
		if k.settled() {
			return ""
		}

		interrupted = true
		at = len(k.l.RawOutput())
		*k.stopped = append(*k.stopped, name+" ("+k.echo+")")

		return "\x19"
	})

	k.l.KeysWhen(func() bool { return !interrupted || k.promptSince(at) }, func() string {
		if !interrupted {
			return ""
		}

		return k.typed("STOP")
	})

	k.l.KeysWhen(k.settled, func() string {
		k.mark = len(k.l.RawOutput())

		// The programs that took the user's patience, for the same
		// reader.
		if keep != "" && time.Since(started) > time.Second {
			if f, err := os.OpenFile(filepath.Join(keep, "slow.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
				fmt.Fprintf(f, "%s %v\n", name, time.Since(started).Round(time.Millisecond))
				_ = f.Close()
			}
		}

		return ""
	})
}

// The supervisor stack, as a program sees it (corevms.SupervisorStackTop
// and the 32 pages below it), the guard page below that, DCL's exit
// control block at the stack's high end, and the longword of the block
// that holds the address of DCL's termination handler, which is in the
// stub.
const (
	random210Block   = "^X7FFED7EC"
	random210Handler = "^X7FFED7F0"
)

// random210Places are addresses in and round the supervisor stack and
// the image driver's page above it (7FFEDC00), for the ends of a range.
var random210Places = []string{
	"^X7FFE9400", "^X7FFE9600", "^X7FFE97FF", "^X7FFE9800", "^X7FFEB000", "^X7FFED600",
	random210Block, "^X7FFED7FF", "^X7FFED800", "^X7FFEDC00", "^X7FFEDDFF", "^X7FFEDFFF",
	"^X7FE00000", "^X7FFFFFFF",
}

// random210Program is program n's MACRO source, and whether the program
// loops until it is stopped. The same n always gives the same program.
//
// R6 holds the address of DCL's termination handler throughout, which a
// program reads from the supervisor stack: the stub's other entries are
// at small offsets from it.
//
// A program that loops says so first, so that the user's Ctrl/Y finds it
// looping. It loops in one of four places: in its main routine, with
// its damage done; in an AST routine, with the AST active; in its exit
// handler, in the middle of $EXIT; or in its condition handler, in the
// middle of a search for one.
func random210Program(n int) (lines []string, loops bool) {
	r := rand.New(rand.NewPCG(uint64(n), 210))
	g := &random210Gen{random209Gen: random209Gen{r: r}}

	const (
		loopNone = iota - 1
		loopMain
		loopAST
		loopExit
		loopHandler
	)

	loopAt := loopNone
	if r.IntN(3) == 0 {
		loopAt = r.IntN(4)
	}

	say := []string{"\tPUSHAQ\tLOOPMSG", "\tCALLS\t#1,G^LIB$PUT_OUTPUT"}
	spin := func(label string) []string { return append(append([]string{}, say...), label+":\tBRB\t"+label) }

	lines = []string{
		fmt.Sprintf("\t.TITLE\tC%d", n),
		"\t.PSECT\tDATA,NOEXE,WRT,LONG",
		"COUNT:\t.LONG\t0",
		"XST:\t.LONG\t0",
		"EXH:\t.LONG\t0",
		"\t.ADDRESS XH",
		"\t.LONG\t1",
		"\t.ADDRESS XST",
		"CBLK:\t.LONG\t0,0,1",
		"\t.ADDRESS XST",
		"CELL:\t.LONG\t" + g.value() + "," + g.value() + "," + g.value() + "," + g.value(),
		"RANGE:\t.LONG\t0,0",
		"LOOPMSG: .ASCID\t/LOOPING/",
		"\t.BLKL\t64",
		"ROOM:\t.LONG\t0",
		"\t.PSECT\tCODE,EXE,NOWRT,LONG",
		"\t.ENTRY\tSTART,^M<R2,R3,R4,R5>",
		"\tMOVL\t@#" + random210Handler + ",R6",
	}

	// The main routine: what it sets up, its damage, and its end.
	switch loopAt {
	case loopMain:
		// It says that it loops while it still has a stack to say it
		// with.
		lines = append(lines, say...)

	case loopHandler:
		lines = append(lines, "\tMOVAB\tH,(FP)")

	case loopExit:
		lines = append(lines, "\tPUSHAB\tEXH", "\tCALLS\t#1,G^SYS$DCLEXH")
	}

	lines = append(lines, g.some(g.setup, 0, 2)...)
	lines = append(lines, g.delay()...)
	lines = append(lines, g.some(g.cliSetup, 1, 3)...)
	lines = append(lines, g.delay()...)
	lines = append(lines, g.some(g.cliDamage, 1, 4)...)
	lines = append(lines, g.delay()...)

	switch loopAt {
	case loopMain:
		lines = append(lines, g.some(g.damage, 0, 2)...)
		lines = append(lines, "SPIN:\tBRB\tSPIN")

	case loopAST: // $DCLAST astadr, astprm, acmode
		lines = append(lines, "\tPUSHL\t#3", "\tCLRL\t-(SP)", "\tPUSHAB\tAST", "\tCALLS\t#3,G^SYS$DCLAST")

	case loopExit:
		lines = append(lines, "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$EXIT")

	case loopHandler:
		lines = append(lines, "\tCLRL\t@#0")

	default:
		lines = append(lines, g.some(g.damage, 0, 2)...)
		lines = append(lines, g.cliEnding()...)
	}

	// If the ending came back, the image exits.
	lines = append(lines, "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$EXIT", "\tRET")

	// The condition handler, as random209Program's.
	lines = append(lines,
		"\t.ENTRY\tH,^M<R2,R3>",
		"\tINCL\tCOUNT",
		fmt.Sprintf("\tCMPL\tCOUNT,#%d", random209Limit),
		"\tBLSS\t10$",
		"\tPUSHL\t#3",
		"\tCALLS\t#1,G^SYS$EXIT",
		"10$:")

	if loopAt == loopHandler {
		lines = append(lines, spin("SPINH")...)
	} else {
		lines = append(lines, g.handler()...)
	}

	lines = append(lines, "\tRET")

	// The exit handler, the AST routine, and a routine that uses the
	// stack up.
	lines = append(lines, "\t.ENTRY\tXH,^M<R2>")

	switch {
	case loopAt == loopExit:
		lines = append(lines, spin("SPINX")...)
	case r.IntN(3) == 0:
		lines = append(lines, g.cliEnding()...)
	}

	lines = append(lines, "\tRET",
		"\t.ENTRY\tAST,^M<R2>")

	switch {
	case loopAt == loopAST:
		lines = append(lines, g.some(g.cliDamage, 0, 2)...)
		lines = append(lines, spin("SPINA")...)
	case r.IntN(3) == 0:
		lines = append(lines, g.cliDamage()...)
	}

	lines = append(lines, "\tRET",
		"\t.ENTRY\tREC,^M<R2,R3,R4,R5,R6,R7,R8,R9,R10,R11>",
		"\tCALLS\t#0,REC",
		"\tRET",
		"\t.END\tSTART")

	return lines, loopAt != loopNone
}

// random210Gen makes the pieces of one program: random209Gen's, and
// those aimed at the command interpreter.
type random210Gen struct {
	random209Gen

	// delays is the number of delays made so far, for their labels.
	delays int
}

// delay is, one time in two, a loop that takes a while and changes
// nothing but R8: a Ctrl/Y typed some way into a program's run falls in
// one of them, with the pieces before it done and those after it still
// to come.
func (g *random210Gen) delay() []string {
	if g.r.IntN(2) == 0 {
		return nil
	}

	g.delays++
	label := fmt.Sprintf("DLY%d", g.delays)

	return []string{fmt.Sprintf("\tMOVL\t#%d,R8", 5000*(1+g.r.IntN(30))), label + ":\tSOBGTR\tR8," + label}
}

// stub is an address in or just round DCL's stub, as an operand: an
// offset from its termination handler, which R6 holds. The stub's loop
// is 38 bytes below the handler, and its change mode handler ends 24
// bytes above it.
func (g *random210Gen) stub() string {
	return fmt.Sprintf("%d(R6)", g.r.IntN(72)-42)
}

// mode is an access mode, as a number.
func (g *random210Gen) mode() string {
	return strconv.Itoa(g.r.IntN(4))
}

// code is a change mode code: a small one, the one that govax's
// LIB$PAUSE uses, the probe's, and others.
func (g *random210Gen) code() string {
	return g.pick("0", "1", "^X50", "^X1234", "-1", "^X7FFF", strconv.Itoa(g.r.IntN(300)))
}

// routine pushes the address of a routine to declare: one of the
// program's, one in DCL's stub, or a value that is none.
func (g *random210Gen) routine() string {
	switch g.r.IntN(4) {
	case 0:
		return "PUSHAB\t" + g.pick("H", "AST", "XH")
	case 1, 2:
		return "PUSHAB\t" + g.stub()
	default:
		return "PUSHL\t#" + g.value()
	}
}

// vector pushes the address of a condition handler for an exception
// vector: H, DCL's stub, or a value that is no routine. It is never a
// routine of the program's that answers without counting its calls, as
// H does: a handler that says "continue" to the same fault for ever is
// a program that never ends, which the user's patience pays for.
func (g *random210Gen) vector() string {
	switch g.r.IntN(4) {
	case 0:
		return "PUSHAB\tH"
	case 1, 2:
		return "PUSHAB\t" + g.stub()
	default:
		return "PUSHL\t#" + g.value()
	}
}

// place sets RANGE to a range of addresses in or round the supervisor
// stack.
func (g *random210Gen) place() []string {
	return []string{
		"\tMOVL\t#" + g.pick(random210Places...) + ",RANGE",
		"\tMOVL\t#" + g.pick(random210Places...) + ",RANGE+4",
	}
}

// cliSetup is one thing a program declares that DCL has declared for
// itself, or that DCL's mode would use.
func (g *random210Gen) cliSetup() []string {
	switch g.r.IntN(9) {
	case 0: // a change mode handler: $DCLCMH addres, prvhnd, type
		return []string{"\tPUSHL\t#" + g.pick("0", "1"), "\tCLRL\t-(SP)", "\t" + g.routine(), "\tCALLS\t#3,G^SYS$DCLCMH"}

	case 1: // DCL's own exit control block, declared again
		return []string{"\tPUSHL\t#" + random210Block, "\tCALLS\t#1,G^SYS$DCLEXH"}

	case 2: // an exit handler that is DCL's code, or no routine
		return []string{
			"\t" + g.routine(),
			"\tMOVL\t(SP)+,CBLK+4",
			"\tPUSHAB\tCBLK",
			"\tCALLS\t#1,G^SYS$DCLEXH",
		}

	case 3: // DCL's termination handler cancelled, or every handler
		return []string{"\tPUSHL\t#" + g.pick(random210Block, "0"), "\tCALLS\t#1,G^SYS$CANEXH"}

	case 4: // an exception vector: $SETEXV vector, addres, acmode, prvhnd
		return []string{
			"\tCLRL\t-(SP)",
			"\tPUSHL\t#" + g.mode(),
			"\t" + g.vector(),
			fmt.Sprintf("\tPUSHL\t#%d", g.r.IntN(3)),
			"\tCALLS\t#4,G^SYS$SETEXV",
		}

	case 5: // an AST for any mode: $DCLAST astadr, astprm, acmode
		return []string{"\tPUSHL\t#" + g.mode(), "\tPUSHL\t#" + g.value(), "\t" + g.routine(), "\tCALLS\t#3,G^SYS$DCLAST"}

	case 6: // system service failure exceptions
		return []string{"\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$SETSFM"}

	case 7: // the PSW's T bit, or its trap enables
		return []string{"\tBISPSW\t#" + g.pick("^X10", "^XE0", "^XF0")}

	default: // ASTs off
		return []string{"\tCLRL\t-(SP)", "\tCALLS\t#1,G^SYS$SETAST"}
	}
}

// cliDamage is one thing a program does to DCL's stack or at DCL's
// doors, which leaves the program running if it is refused.
func (g *random210Gen) cliDamage() []string {
	switch g.r.IntN(10) {
	case 0, 1: // $SETPRT inadr, retadr, acmode, prot, prvprt
		return append(g.place(),
			"\tCLRL\t-(SP)",
			"\tPUSHL\t#"+g.pick("0", "^XF", "1", "4", "2"),
			"\tPUSHL\t#"+g.mode(),
			"\tCLRL\t-(SP)",
			"\tPUSHAL\tRANGE",
			"\tCALLS\t#5,G^SYS$SETPRT")

	case 2: // $DELTVA inadr, retadr, acmode
		return append(g.place(),
			"\tPUSHL\t#"+g.mode(),
			"\tCLRL\t-(SP)",
			"\tPUSHAL\tRANGE",
			"\tCALLS\t#3,G^SYS$DELTVA")

	case 3: // $CRETVA inadr, retadr, acmode
		return append(g.place(),
			"\tPUSHL\t#"+g.mode(),
			"\tCLRL\t-(SP)",
			"\tPUSHAL\tRANGE",
			"\tCALLS\t#3,G^SYS$CRETVA")

	case 4: // $ADJSTK acmode, adjust, newadr
		return []string{
			"\tPUSHAL\tRANGE",
			"\tPUSHL\t#" + g.pick("-512", "512", "-65536", "^X7FFF", "-32768", "-4"),
			"\tPUSHL\t#" + g.mode(),
			"\tCALLS\t#3,G^SYS$ADJSTK",
		}

	case 5: // $EXPREG pagcnt, retadr, acmode, region: P1
		return []string{
			"\tPUSHL\t#1",
			"\tPUSHL\t#" + g.mode(),
			"\tCLRL\t-(SP)",
			"\tPUSHL\t#" + g.pick("1", "16", "4096"),
			"\tCALLS\t#4,G^SYS$EXPREG",
		}

	case 6: // a CHMS, which DCL's change mode handler answers
		return []string{"\tCHMS\t#" + g.code()}

	case 7: // one with no stack of the program's
		return []string{"\tMOVL\tSP,R7", "\tMOVL\t#" + g.value() + ",SP", "\tCHMS\t#" + g.code(), "\tMOVL\tR7,SP"}

	case 8: // the shim's XFC, DCL's door into Go, in user mode
		return []string{"\tMOVL\t#64,R0", "\t.BYTE\t^XFC,^X7D"}

	default: // DCL's exit control block read, as user mode may
		return []string{"\tMOVQ\t@#" + random210Block + ",CELL", "\tMOVL\t@#" + random210Handler + ",R6"}
	}
}

// cliEnding is one way a program ends, or tries to, at DCL's expense.
func (g *random210Gen) cliEnding() []string {
	switch g.r.IntN(14) {
	case 0, 1: // a jump into DCL's stub
		return []string{"\tJMP\t" + g.stub()}

	case 2: // a call of it
		return []string{fmt.Sprintf("\tCALLS\t#%d,%s", g.r.IntN(3), g.stub())}

	case 3: // a store on the supervisor stack
		return []string{"\tMOVL\t#" + g.value() + ",@#" + g.pick(random210Block, random210Handler, "^X7FFED7FC", "^X7FFE9800", "^X7FFE9600")}

	case 4, 5: // the program's stack pointer on the supervisor stack
		return []string{
			"\tMOVL\t#" + g.pick(random210Block, "^X7FFED800", "^X7FFED000", "^X7FFE9800") + ",SP",
			"\t" + g.pick("RET", "PUSHL\t#1", "CALLS\t#0,G^SYS$EXIT", "CHMS\t#1", "CALLS\t#0,G^LIB$PAUSE", "CALLS\t#0,REC"),
		}

	case 6: // $FORCEX pidadr, prcnam, code: of itself
		return []string{"\tPUSHL\t#" + g.pick("1", "^X2C", "0"), "\tCLRQ\t-(SP)", "\tCALLS\t#3,G^SYS$FORCEX"}

	case 7: // another change of mode
		return []string{"\t" + g.pick("CHMU", "CHME", "CHMK", "CHMS") + "\t#" + g.code()}

	case 8: // an REI to DCL's code in DCL's mode
		return []string{"\tPUSHL\t#" + g.pick("^X02800000", "^X02C00000", "^X00000000", "^X03800000"), "\tPUSHAB\t" + g.stub(), "\tREI"}

	case 9: // a pause, which enters DCL
		return []string{"\tCALLS\t#0,G^LIB$PAUSE"}

	case 10: // an exit, whatever was declared
		return []string{"\tPUSHL\t#" + g.pick("1", "0", "^X2C"), "\tCALLS\t#1,G^SYS$EXIT"}

	default: // one of the ways a program damages itself
		return g.ending()
	}
}
