package multitest_test

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestWhat runs WHAT (docs/planning/PHASE-159 - WHAT utility.md, D.12) on
// a multiuser govax booted from its system volume, WHAT turned on as
// SYS$EXAMPLES:WHAT.TXT says: SYLOGIN.COM's line uncommented, so that each
// login and batch job has the verb, and SYSTARTUP_VMS.COM's INSTALL line
// run by the operator. On the system: the operator at OPA0; ALICE at a
// terminal, with a subprocess running a program; ZED at another, in
// CREATE, a command govax does in Go, which WHAT shows by the image VMS
// would run (the pseudo-image name); and TESTER's batch job, at DCL.
//
//   - Before WHAT is installed, ALICE, with no privileges, sees only her
//     own processes: one user.
//   - The operator, after the install, sees every user's process, under
//     each qualifier and in each order: by PID, by user, the last of
//     /BY_PID and /BY_USER winning; /BATCH the job alone, /INTERACTIVE
//     everything else.
//   - ALICE, WHAT now installed with WORLD, sees every user's too, her
//     own line marked.
//
// The times are evened out; the PIDs and terminals are the processes'
// own, and the lines' order is worked from the PIDs and user names.
func TestWhat(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true,
		Accounts: []corevms.UserAccount{
			{Name: "ALICE", UIC: 0o301<<16 | 1},
			{Name: "ZED", UIC: 0o300<<16 | 2},
			tester,
		},
	})
	sys := s.C.RTL.System
	sys.HostName = "BabyGrand"

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	sys.SetQueueFile(queues)

	// SYLOGIN.COM as govax supplies it, its WHAT lines uncommented, as a
	// new version; SLEEPER, a program that hibernates for good; and
	// TESTER's job, which waits at DCL.
	s.WriteFile("SYS$MANAGER:SYLOGIN.COM", uncommented(t, "sylogin.com", "WHAT", true)...)
	s.WriteFile("DUA1:[000000]SLEEPER.MAR", "\t.ENTRY\tSTART,0", "\t$HIBER_S", "\tRET", "\t.END\tSTART")
	s.WriteFile("DUA1:[000000]JOB.COM", "$ WAIT 00:10:00")

	for _, cmd := range []string{
		"SET DEFAULT DUA1:[000000]",
		"MACRO/NOLIST SLEEPER", "LINK/NOMAP SLEEPER",
		"SET SECURITY/PROTECTION=(W:RE) SLEEPER.EXE",
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START/JOB_LIMIT=2 WHAT_Q",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") || strings.Contains(out, "-W-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	alice, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	zed, err := s.Login("ZED")
	if err != nil {
		t.Fatal(err)
	}

	// The processes, by name, as the scheduler has them.
	process := func(match func(name string) bool) *corevms.Environment {
		for _, env := range sys.Processes() {
			if match(strings.TrimSpace(env.Process.Name)) {
				return env
			}
		}

		return nil
	}
	named := func(name string) *corevms.Environment {
		return process(func(n string) bool { return n == name })
	}
	batch := func() *corevms.Environment {
		return process(func(n string) bool { return strings.HasPrefix(n, "BATCH_") })
	}

	// Ready: ALICE's subprocess runs SLEEPER, ZED is in CREATE, and the
	// batch job has started.
	sleeping := func() bool {
		env := named("ALICE_1")
		return env != nil && strings.Contains(env.Process.ImageName, "SLEEPER")
	}
	ready := func() bool {
		env := named("ZED")
		return sleeping() && env != nil && strings.Contains(env.Process.ImageName, "CREATE") && batch() != nil
	}
	said := func(l *multitest.Line, text string) func() bool {
		return func() bool { return strings.Contains(l.Transcript(), "\n"+text) }
	}

	install := uncommented(t, "systartup_vms.com", "WHAT", false)

	zed.Type("CREATE NOTES.TXT")
	alice.Type("SPAWN/NOWAIT/INPUT=NL:/OUTPUT=NL: RUN DUA1:[000000]SLEEPER")
	alice.TypeWhen(sleeping, "WHAT")
	alice.Type(`WRITE SYS$OUTPUT "ALICE 1"`)
	op.Type("SUBMIT/USER=TESTER/NOPRINTER/NOLOG_FILE/QUEUE=WHAT_Q DUA1:[000000]JOB.COM")
	op.TypeWhen(said(alice, "ALICE 1"), install[0])
	op.TypeWhen(ready, "WHAT")
	op.Type("WHAT/BY_USER", "WHAT/BY_USER/BY_PID", "WHAT/BY_PID/BY_USER", "WHAT/BY_P/INTER/BY_U",
		"WHAT/BATCH", "WHAT/INTERACTIVE", "WHAT/ALL/BY_USER", `WRITE SYS$OUTPUT "OP DONE"`)
	alice.TypeWhen(said(op, "OP DONE"), "WHAT")
	alice.Type(`WRITE SYS$OUTPUT "ALICE 2"`)

	deadline := time.Now().Add(2 * time.Minute)
	if err := s.RunUntil(func() bool {
		return said(alice, "ALICE 2")() || time.Now().After(deadline)
	}); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if !said(alice, "ALICE 2")() {
		t.Fatalf("the script didn't finish:\nOPA0:\n%s\nALICE:\n%s\nZED:\n%s", op.Transcript(), alice.Transcript(), zed.Transcript())
	}

	// Each process's line, as WHAT shows it, the times evened out.
	type row struct {
		env         *corevms.Environment
		term, image string
	}

	line := func(r row, mine bool) string {
		mark := " "
		if mine {
			mark = "*"
		}

		return fmt.Sprintf("%08X %-6s%s%-15s%-16s%11s%14s\n", r.env.Process.PID, r.term, mark,
			strings.TrimSpace(r.env.Process.Username), r.image, "HH:MM:SS.FF", "D HH:MM:SS")
	}
	terminal := func(env *corevms.Environment) string {
		return strings.TrimSuffix(strings.TrimPrefix(env.Process.Terminal, "_"), ":")
	}

	opEnv, aliceEnv, zedEnv := named("SYSTEM"), named("ALICE"), named("ZED")
	if opEnv == nil || aliceEnv == nil || zedEnv == nil || batch() == nil {
		t.Fatal("a process is missing")
	}

	var (
		opRow    = row{opEnv, "OPA0", "WHAT"}
		aliceRow = row{aliceEnv, terminal(aliceEnv), "(DCL)"}
		subRow   = row{named("ALICE_1"), terminal(aliceEnv), "SLEEPER"}
		zedRow   = row{zedEnv, terminal(zedEnv), "CREATE"}
		jobRow   = row{batch(), "BATCH", "(DCL)"}
	)

	heading := func(users int) string {
		plural := "s"
		if users == 1 {
			plural = ""
		}

		return fmt.Sprintf("WHAT on BabyGrand at DD-MMM-YYYY HH:MM:SS, showing %d user%s\n", users, plural) + columnNames
	}

	// lines are WHAT's lines for rows, the process running WHAT marked
	// (mine): by PID, or by user and then PID.
	lines := func(mine *corevms.Environment, byUser bool, rows ...row) string {
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i].env.Process, rows[j].env.Process
			if byUser && a.Username != b.Username {
				return a.Username < b.Username
			}

			return a.PID < b.PID
		})

		var text strings.Builder
		for _, r := range rows {
			text.WriteString(line(r, r.env == mine))
		}

		return text.String()
	}

	everyone := []row{opRow, aliceRow, subRow, zedRow, jobRow}
	interactive := []row{opRow, aliceRow, subRow, zedRow}
	byPID := heading(4) + lines(opEnv, false, everyone...)
	byUser := heading(4) + lines(opEnv, true, everyone...)

	// ALICE's own WHAT: her process running it, the operator's at DCL.
	aliceRunning := row{aliceEnv, aliceRow.term, "WHAT"}
	opAtDCL := row{opEnv, "OPA0", "(DCL)"}

	want := []struct{ who, command, out string }{
		{"ALICE", "WHAT", heading(1) + lines(aliceEnv, false, aliceRunning, subRow)},
		{"OPA0", "WHAT", byPID},
		{"OPA0", "WHAT/BY_USER", byUser},
		{"OPA0", "WHAT/BY_USER/BY_PID", byPID},
		{"OPA0", "WHAT/BY_PID/BY_USER", byUser},
		{"OPA0", "WHAT/BY_P/INTER/BY_U", heading(3) + lines(opEnv, true, interactive...)},
		{"OPA0", "WHAT/BATCH", heading(1) + lines(opEnv, false, jobRow)},
		{"OPA0", "WHAT/INTERACTIVE", heading(3) + lines(opEnv, false, interactive...)},
		{"OPA0", "WHAT/ALL/BY_USER", byUser},
		{"ALICE", "WHAT", heading(4) + lines(aliceEnv, false, opAtDCL, aliceRunning, subRow, zedRow, jobRow)},
	}

	got := map[string][]commandOutput{"OPA0": commandOutputs(op.Transcript()), "ALICE": commandOutputs(alice.Transcript())}
	next := map[string]int{}

	for _, w := range want {
		var g commandOutput

		for next[w.who] < len(got[w.who]) {
			g = got[w.who][next[w.who]]
			next[w.who]++

			if strings.HasPrefix(g.command, "WHAT") {
				break
			}
		}

		if g.command != w.command {
			t.Errorf("%s: the next WHAT is %q, want %q", w.who, g.command, w.command)

			continue
		}

		if out := maskWhat(g.out); out != w.out {
			t.Errorf("%s: %s:\n%s\nwant:\n%s", w.who, w.command, out, w.out)
		}
	}
}

// columnNames is WHAT's second heading line.
const columnNames = "PID      Term   User           Executing          CPU Time      Duration\n"

// The times WHAT shows, which move from run to run: the heading's date
// and time, and each line's CPU time and duration.
var (
	whatHeadingTime = regexp.MustCompile(` at [ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d, `)
	whatLineTimes   = regexp.MustCompile(`(?m)\d\d+:\d\d:\d\d\.\d\d +\d+ \d\d:\d\d:\d\d$`)
)

// maskWhat is WHAT's output with its times evened out, as TestWhat's
// lines have them: "HH:MM:SS.FF" in its 11 columns, "D HH:MM:SS" in its
// 14.
func maskWhat(out string) string {
	out = whatHeadingTime.ReplaceAllString(out, " at DD-MMM-YYYY HH:MM:SS, ")

	return whatLineTimes.ReplaceAllString(out, fmt.Sprintf("%11s%14s", "HH:MM:SS.FF", "D HH:MM:SS"))
}

// commandOutput is a command typed at a line and what it wrote.
type commandOutput struct {
	command, out string
}

// commandOutputs splits a line's transcript at its prompts: each command
// typed after "$ " and the lines it wrote, up to the next prompt.
func commandOutputs(transcript string) []commandOutput {
	var list []commandOutput

	for _, text := range strings.Split(strings.ReplaceAll(transcript, "\r", ""), "\n$ ")[1:] {
		// The split took the newline that ended the output's last line.
		command, out, _ := strings.Cut(text, "\n")
		if out != "" {
			out += "\n"
		}

		list = append(list, commandOutput{command: strings.TrimSpace(command), out: out})
	}

	return list
}

// uncommented is the block of lines between "$!  -- name: begin --" and
// "$!  -- name: end --" in one of govax's site procedures (file, in
// internal/bootdata), with the "$! " that comments each taken off: the
// lines a manager uncomments. whole asks for the whole procedure, the
// block uncommented in place, instead of the block alone.
func uncommented(t *testing.T, file, name string, whole bool) []string {
	t.Helper()

	text, err := fs.ReadFile(bootdata.FS, file)
	if err != nil {
		t.Fatal(err)
	}

	begin, end := "$!  -- "+name+": begin --\n", "$!  -- "+name+": end --\n"

	before, rest, ok := strings.Cut(string(text), begin)
	block, after, found := strings.Cut(rest, end)

	if !ok || !found {
		t.Fatalf("%s has no %s block", file, name)
	}

	var lines []string

	for _, line := range strings.Split(strings.TrimSuffix(block, "\n"), "\n") {
		rest, ok := strings.CutPrefix(line, "$! ")
		if !ok {
			t.Fatalf("%s: a line of the %s block not commented as its comment says: %q", file, name, line)
		}

		lines = append(lines, rest)
	}

	if !whole {
		return lines
	}

	all := strings.Split(strings.TrimSuffix(before, "\n"), "\n")
	all = append(all, lines...)

	return append(all, strings.Split(strings.TrimSuffix(after, "\n"), "\n")...)
}
