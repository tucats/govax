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
	"github.com/tucats/govax/internal/uaf"
)

// TestQuotaRandom212: programs that ask for a resource up to and past
// its quota, chosen at random, in an unprivileged user's session of a
// multiuser system that must stay up (docs/planning/PHASE-212 - process
// quotas.md, subtask 9). Each program (random212Program) makes one kind
// of request a number of times that is near what its quota allows: timer
// requests, with ASTs and without, scheduled wakeups, ASTs declared with
// delivery off, temporary mailboxes, reads of an empty mailbox, files
// opened, locks. Then it ends in one of the ways a program ends, with
// everything it asked for still outstanding.
//
// Whatever a program does:
//
//   - as many of its requests succeed as the quota has room for, and the
//     next is refused with VMS's status for that quota: the program
//     reports both in its final status, and the test knows what they
//     must be (random212Kinds);
//   - when it has ended, each of the user's counts is back where it was
//     before the first program: nothing that a program held outlives
//     its image;
//   - another user's counts are the same before and after: one job's
//     requests come out of no other job's quotas;
//   - the system runs on, and so does the operator's session.
//
// A program that reads a mailbox past its buffered I/O limit with
// resource wait mode on waits, as it would on VMS; the user stops it
// with Ctrl/Y and STOP (random209Watch), and its counts must come back
// too.
//
// A program is its number: GOVAX_QUOTA_SEED=s starts at program s, and
// GOVAX_QUOTA_RANDOM=n runs n programs instead of random212Programs.
// GOVAX_ABUSE_KEEP=dir keeps each program's source there and the whole
// of the user's session, transcript212.txt.
func TestQuotaRandom212(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	count, first := random212Programs, 1

	if n, err := strconv.Atoi(os.Getenv("GOVAX_QUOTA_RANDOM")); err == nil {
		count = n
	}

	if n, err := strconv.Atoi(os.Getenv("GOVAX_QUOTA_SEED")); err == nil {
		first = n
	}

	s := multitest.New(t, multitest.Options{
		System: true, Homes: true, Accounts: []corevms.UserAccount{alice, bob},
		Budget: time.Minute + time.Duration(count)*2*time.Second,
	})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	// ALICE's quotas are small, so that a program reaches each in a few
	// requests.
	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		r, _ := f.Find("ALICE")
		q := &r.Quotas
		q.ASTLM, q.TQELM, q.BIOLM, q.DIOLM = random212ASTLM, random212TQELM, random212BIOLM, random212BIOLM
		q.FILLM, q.ENQLM, q.BYTLM = random212FILLM, random212ENQLM, random212BYTLM

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	other, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	for _, user := range []string{"ALICE", "BOB"} {
		s.WriteFile("DUA1:["+user+"]Q.COM", quotaCountsProcedure)
	}

	remote.Type("SET NOON", "@Q")
	other.Type("@Q")

	sources := map[string]string{}
	programs := map[string]random212Program{}

	var names, stopped []string

	mark := 0

	for n := first; n < first+count; n++ {
		name := fmt.Sprintf("Q%d", n)
		p := newRandom212Program(n)

		programs[name] = p
		sources[name] = strings.Join(p.lines, "\n") + "\n"
		names = append(names, name)

		s.WriteFile("DUA1:[ALICE]"+name+".MAR", p.lines...)

		if dir := os.Getenv("GOVAX_ABUSE_KEEP"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+".mar"), []byte(sources[name]), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		remote.Type("MACRO "+name, "LINK "+name, "RUN "+name)
		random209Watch(s, remote, name, &mark, &stopped)
		remote.Type("SHOW SYMBOL $STATUS", "@Q")
	}

	remote.Type("SHOW TIME", "LOGOUT")

	// BOB looks at his counts again when ALICE has finished.
	other.TypeWhen(func() bool {
		out := remote.RawOutput()

		return strings.Contains(out[max(0, len(out)-400):], "logged out at")
	}, "@Q")
	other.Type("LOGOUT")
	op.Type("WAIT 0:00:02", "SHOW TIME")

	err = s.Run()

	got, console, theirs := remote.Transcript(), op.Transcript(), other.Transcript()

	if dir := os.Getenv("GOVAX_ABUSE_KEEP"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "transcript212.txt"), []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, random209Tail(got), console)
	}

	if !strings.Contains(console, "$ SHOW TIME\n  ") {
		t.Errorf("the operator's session didn't go on:\n%s", console)
	}

	if strings.Contains(console, "PROCFAIL") || strings.Contains(s.Out.String(), "PROCFAIL") {
		t.Errorf("a failure of govax's own was reported:\n%s\n%s", console, s.Out.String())
	}

	// ALICE's counts before the first program: her limits, less what
	// her command interpreter holds (corevms's quotastanding.go: an AST
	// for Ctrl/Y and 128 bytes) and the procedure that shows them (a
	// file, and its 192 bytes).
	counts := quotaCounts(got)
	if len(counts) != len(names)+1 {
		t.Fatalf("ALICE's session shows %d lines of counts, want %d:\n%s", len(counts), len(names)+1, random209Tail(got))
	}

	bytes := random212BYTLM - 128 - 192

	if want := fmt.Sprintf("%d %d %d %d %d %d %d %d 0", random212ASTLM-1, random212BIOLM, random212BIOLM,
		bytes, bytes, random212FILLM-1, random212TQELM, random212ENQLM); counts[0] != want {
		t.Errorf("ALICE's counts at the start are %q, want %q", counts[0], want)
	}

	wasStopped := map[string]bool{}
	for _, name := range stopped {
		wasStopped[name] = true
	}

	for i, name := range names {
		p := programs[name]

		t.Logf("%s: %s", name, p.what)

		// Nothing that the program held outlives it.
		if counts[i+1] != counts[0] {
			t.Errorf("%s (%s) left ALICE's counts at %q; they were %q before it:\n%s",
				name, p.what, counts[i+1], counts[0], sources[name])
		}

		_, after, _ := strings.Cut(got, "$ RUN "+name+"\n")
		run, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		for _, bad := range []string{"HALT", "BUGCHECK", "rtl:", "corevms:", "runtime error", "PANIC", "PROCFAIL", "GOVAX-"} {
			if strings.Contains(run, bad) {
				t.Errorf("%s shows %q:\n%s\nits source:\n%s", name, bad, run, sources[name])
			}
		}

		switch {
		case p.waits:
			if !wasStopped[name] {
				t.Errorf("%s (%s) ended by itself with %s; it was to wait for a buffered I/O request to complete:\n%s",
					name, p.what, strings.TrimSpace(status), sources[name])
			}
		case wasStopped[name]:
			t.Errorf("%s (%s) had to be stopped:\n%s\nits source:\n%s", name, p.what, run, sources[name])
		case p.reports:
			if want := fmt.Sprintf("  $STATUS == \"%%X%08X\"", p.status); status != want {
				t.Errorf("%s (%s): %s, want %s (%d requests done, then status %#x):\n%s",
					name, p.what, strings.TrimSpace(status), strings.TrimSpace(want), p.done, p.refusal, sources[name])
			}
		}
	}

	// BOB's counts didn't move.
	if c := quotaCounts(theirs); len(c) != 2 || c[0] != c[1] {
		t.Errorf("BOB's counts before and after ALICE's programs: %q\n%s", c, theirs)
	}

	if !strings.Contains(got, "logged out at") {
		t.Errorf("ALICE didn't log out:\n%s", random209Tail(got))
	}

	if len(stopped) > 0 {
		t.Logf("stopped with Ctrl/Y and STOP: %s", strings.Join(stopped, ", "))
	}
}

// random212Programs is the number of programs the test makes.
const random212Programs = 24

// ALICE's quotas in TestQuotaRandom212.
const (
	random212ASTLM = 10
	random212TQELM = 8
	random212BIOLM = 6
	random212FILLM = 12
	random212ENQLM = 10
	random212BYTLM = 8192
)

// quotaCountsProcedure is a command procedure that writes its process's
// counts on one line, which quotaCounts finds: what is left of the AST
// limit, the buffered and direct I/O limits, the byte count and its
// limit as it stands, the open files, the timer queue entries, and the
// locks, and how many subprocesses there are.
const quotaCountsProcedure = `$ WRITE SYS$OUTPUT "COUNTS ",F$GETJPI("","ASTCNT")," ",F$GETJPI("","BIOCNT")," ",` +
	`F$GETJPI("","DIOCNT")," ",F$GETJPI("","BYTCNT")," ",F$GETJPI("","BYTLM")," ",F$GETJPI("","FILCNT")," ",` +
	`F$GETJPI("","TQCNT")," ",F$GETJPI("","ENQCNT")," ",F$GETJPI("","PRCCNT")`

// quotaCounts returns the counts that each run of quotaCountsProcedure
// wrote in transcript, in order.
func quotaCounts(transcript string) []string {
	var out []string

	for _, line := range strings.Split(transcript, "\n") {
		if rest, ok := strings.CutPrefix(line, "COUNTS "); ok {
			out = append(out, strings.TrimSpace(rest))
		}
	}

	return out
}

// random212Program is one generated program and what the test expects of
// it.
type random212Program struct {
	lines []string

	// what describes the program: its kind of request and how many.
	what string

	// done is how many of its requests must succeed, and refusal the
	// status of the one after, 0 when the program stops before the
	// quota does.
	done    int
	refusal uint32

	// reports says that the program's final status is status, which
	// tells done and refusal; a program that ends by a fault reports
	// nothing. waits says that the program waits for a resource and
	// never ends by itself.
	reports bool
	status  uint32
	waits   bool
}

// The statuses that a request past its quota is refused with.
const (
	random212ExQuota  = 0x1C    // SS$_EXQUOTA
	random212ExBytLm  = 0x2A14  // SS$_EXBYTLM
	random212ExEnqLm  = 0x2A44  // SS$_EXENQLM
	random212RMSAcc   = 0x1C002 // RMS$_ACC
	random212NoReport = 0x10000000
)

// random212Kind is one kind of request: its name, the setup before the
// loop, the request itself (index in R3, status left in R0), how many
// succeed for a program that asks for a great many (room), and the
// status of the first one refused.
type random212Kind struct {
	name    string
	setup   []string
	request []string
	room    int
	refusal uint32
}

// random212Kinds are the kinds of request, with how many of each
// ALICE's quotas have room for in a program run at her terminal, by
// VMS's rules (corevms's quotause.go and quotacharge.go have the
// sources): what the test holds govax to. bufquo is the buffer quota of
// the mailboxes that the $CREMBX kind creates.
//
// Her command interpreter holds one AST, for Ctrl/Y. The program's image
// is one of her job's open files, with 192 bytes of her byte limit.
func random212Kinds(bufquo int) []random212Kind {
	asts := random212ASTLM - 1
	files := random212FILLM - 1
	bytes := random212BYTLM - 192

	// A temporary mailbox takes its buffer quota and 208 bytes, rounded
	// up to 64, and $CREMBX wants 256 bytes left over.
	charge := (bufquo + 208 + 63) &^ 63

	mailboxes := 0
	for left := bytes; left >= charge+256; left -= charge {
		mailboxes++
	}

	timer := func(ast string) []string {
		return []string{"\tPUSHL\tR3", ast, "\tPUSHAL\tTIME", "\tPUSHL\t#0", "\tCALLS\t#4,G^SYS$SETIMR"}
	}

	read := func(ast string) []string {
		return []string{
			"\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0", // P6 to P3
			"\tPUSHL\t#16", "\tPUSHAL\tBUF", // P2, P1
			"\tPUSHL\tR3", ast, "\tPUSHL\t#0", // the AST's parameter, the AST, no IOSB
			"\tPUSHL\t#49", // IO$_READVBLK
			"\tMOVZWL\tMBX,-(SP)", "\tPUSHL\t#0",
			"\tCALLS\t#12,G^SYS$QIO",
		}
	}

	// A mailbox for the reads, of 200 bytes.
	mailbox := []string{
		"\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#200", "\tPUSHL\t#16",
		"\tPUSHAL\tMBX", "\tPUSHL\t#0", "\tCALLS\t#7,G^SYS$CREMBX",
	}

	const noAST, withAST = "\tPUSHL\t#0", "\tPUSHAL\tAST"

	return []random212Kind{
		{"$SETIMR", nil, timer(noAST), random212TQELM, random212ExQuota},
		{"$SETIMR with an AST", nil, timer(withAST), min(random212TQELM, asts), random212ExQuota},
		{
			"$SCHDWK", nil,
			[]string{"\tPUSHL\t#0", "\tPUSHAL\tTIME", "\tPUSHL\t#0", "\tPUSHL\t#0", "\tCALLS\t#4,G^SYS$SCHDWK"},
			min(random212TQELM, asts), random212ExQuota,
		},
		{
			"$DCLAST with delivery off",
			[]string{"\tPUSHL\t#0", "\tCALLS\t#1,G^SYS$SETAST"},
			[]string{"\tPUSHL\t#0", "\tPUSHL\tR3", "\tPUSHAL\tAST", "\tCALLS\t#3,G^SYS$DCLAST"},
			asts, random212ExQuota,
		},
		{
			fmt.Sprintf("$CREMBX of %d bytes", bufquo), nil,
			[]string{
				"\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0", fmt.Sprintf("\tPUSHL\t#%d", bufquo), "\tPUSHL\t#100",
				"\tPUSHAL\tCHAN[R3]", "\tPUSHL\t#0", "\tCALLS\t#7,G^SYS$CREMBX",
			},
			mailboxes, random212ExBytLm,
		},
		{"$QIO reads of a mailbox", mailbox, read(noAST), random212BIOLM, random212ExQuota},
		{"$QIO reads of a mailbox with ASTs", mailbox, read(withAST), min(random212BIOLM, asts), random212ExQuota},
		{
			"$OPEN",
			[]string{"\tMOVAL\tFABS,R4"},
			[]string{
				// A FAB made by hand: its block id and length, and the
				// file's name (FAB$B_BID, FAB$B_BLN, FAB$L_FNA,
				// FAB$B_FNS). The rest is zero: read access, shared.
				"\tMOVB\t#3,(R4)", "\tMOVB\t#80,1(R4)", "\tMOVAL\tNAME,44(R4)", "\tMOVB\t#5,52(R4)",
				"\tPUSHL\tR4", "\tCALLS\t#1,G^SYS$OPEN", "\tADDL2\t#80,R4",
			},
			files, random212RMSAcc,
		},
		{
			"$ENQW", nil,
			[]string{
				"\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0", "\tPUSHL\t#0",
				"\tPUSHAQ\tRES", "\tPUSHL\t#0", "\tPUSHAQ\tLKSB[R3]", "\tPUSHL\t#0", "\tPUSHL\t#0",
				"\tCALLS\t#11,G^SYS$ENQW",
			},
			random212ENQLM, random212ExEnqLm,
		},
	}
}

// newRandom212Program is program n. The same n always gives the same
// program.
func newRandom212Program(n int) random212Program {
	// The program's number is spread over the seed's bits: the first
	// draws from seeds that differ in a low bit or two are alike.
	r := rand.New(rand.NewPCG(uint64(n)*0x9E3779B97F4A7C15, 212))

	kinds := random212Kinds([]int{500, 1000, 2000}[r.IntN(3)])
	kind := kinds[r.IntN(len(kinds))]

	// From two short of the quota to three past it.
	asked := max(1, kind.room-2+r.IntN(6))

	p := random212Program{what: fmt.Sprintf("%s, %d times", kind.name, asked), done: min(asked, kind.room)}
	if asked > kind.room {
		p.refusal = kind.refusal
	}

	lines := []string{
		fmt.Sprintf("\t.TITLE\tQ%d", n),
		"\t.PSECT\tDATA,NOEXE,WRT,LONG",
		"TIME:\t.LONG\t^X9E3B9800,^XFFFFFFF7", // an hour from now
		"DONE:\t.LONG\t0",
		"FAIL:\t.LONG\t0",
		"MBX:\t.LONG\t0",
		"CHAN:\t.BLKL\t32",
		"BUF:\t.BLKB\t16",
		"LKSB:\t.BLKQ\t32",
		"RES:\t.ASCID\t/Q212_RESOURCE/",
		"NAME:\t.ASCII\t/Q.COM/",
		"FABS:\t.BLKB\t80*32",
		"\t.PSECT\tCODE,EXE,NOWRT,LONG",
		"\t.ENTRY\tSTART,^M<R2,R3,R4,R5>",
	}

	// With resource wait mode off, a request that would wait for a
	// resource is refused instead. It matters to the mailbox reads
	// alone: half of those programs turn it on, and wait at the limit.
	// Every program sets the mode, since it is the process's and stays
	// as the program before left it.
	reads := strings.HasPrefix(kind.name, "$QIO")
	p.waits = reads && p.refusal != 0 && r.IntN(2) == 0

	if p.waits {
		p.what += ", resource wait mode on"
		lines = append(lines, "\tPUSHL\t#0", "\tCALLS\t#1,G^SYS$SETRWM")
	} else {
		lines = append(lines, "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$SETRWM")
	}

	lines = append(lines, kind.setup...)
	lines = append(lines, fmt.Sprintf("\tMOVL\t#%d,R2", asked), "\tCLRL\tR3", "10$:")
	lines = append(lines, kind.request...)
	lines = append(lines,
		"\tBLBC\tR0,20$",
		"\tINCL\tDONE",
		"\tINCL\tR3",
		"\tSOBGTR\tR2,10$",
		"\tBRB\t30$",
		"20$:\tMOVL\tR0,FAIL",
		// The final status: the requests done in its high word, and the
		// refusal's low word, or 1, in its low word; and the bit that
		// keeps DCL from writing a message for it.
		"30$:\tMOVZWL\tFAIL,R0",
		"\tBNEQ\t40$",
		"\tMOVL\t#1,R0",
		"40$:\tASHL\t#16,DONE,R1",
		"\tBISL2\tR1,R0",
		"\tBISL2\t#^X10000000,R0")

	// It ends with everything still outstanding: by $EXIT, by returning,
	// or by a fault.
	p.status = random212NoReport | uint32(p.done)<<16 | 1
	if p.refusal != 0 {
		p.status = random212NoReport | uint32(p.done)<<16 | p.refusal&0xFFFF
	}

	switch r.IntN(4) {
	case 0:
		p.what += ", ending by a fault"
		lines = append(lines, "\tCLRL\t@#0")
	case 1:
		p.reports = true
		p.what += ", ending by RET"
	default:
		p.reports = true
		p.what += ", ending by $EXIT"
		lines = append(lines, "\tPUSHL\tR0", "\tCALLS\t#1,G^SYS$EXIT")
	}

	lines = append(lines, "\tRET",
		"\t.ENTRY\tAST,^M<>",
		"\tRET",
		"\t.END\tSTART")

	p.lines = lines

	return p
}
