package dclshell_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// run174Repo reads one of testdata/run174's files, its line ends Unix's.
func run174Repo(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(consoletest.RepoPath(t, "testdata", "run174", name))
	if err != nil {
		t.Fatal(err)
	}

	return strings.ReplaceAll(string(data), "\r", "")
}

// run174System is a System with the probe's directory, [RUN174] on the
// system volume, as RUN174_DIR and the default, and DETINFO and TICK
// assembled and linked there, as RUN174.COM made them on VMS.
func run174System(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[RUN174]", "SET DEFAULT SYS$SYSDEVICE:[RUN174]",
		"DEFINE/SYSTEM RUN174_DIR SYS$SYSDEVICE:[RUN174]")

	for _, name := range []string{"detinfo.mar", "tick.mar"} {
		s.WriteText("[RUN174]"+strings.ToUpper(name), strings.Split(strings.TrimRight(run174Repo(t, name), "\n"), "\n")...)
	}

	// DETINFO's FAB and RAB aren't on longwords, which govax's MACRO
	// notes as VMS's does.
	for _, cmd := range []string{"MACRO/NOLIST DETINFO", "LINK/NOMAP DETINFO", "MACRO/NOLIST TICK", "LINK/NOMAP TICK"} {
		if out := s.Run(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") || strings.Contains(out, "-W-") {
			t.Fatalf("%s:\n%s", cmd, out)
		}
	}

	return s
}

// run174Wait waits, a tenth of a second at a time, for the process name
// to be gone, so that what it writes is all there: in a single-user
// system process 1 lends it the CPU after each command, but a busy host
// may end the loan before the process ends.
func run174Wait(t *testing.T, s *consoletest.System, name string) {
	t.Helper()

	listed := regexp.MustCompile(`(?m)^[0-9A-F]{8} ` + regexp.QuoteMeta(name) + ` `)

	for range 200 {
		if !listed.MatchString(s.Run("SHOW SYSTEM")) {
			return
		}

		s.Run("WAIT 0:00:00.10")
	}

	t.Fatalf("%s is still there after 20 seconds:\n%s", name, s.Run("SHOW SYSTEM"))
}

// run174Report reads a DETINFO report, name.TXT, from the system's
// [RUN174], and VMS's from testdata/run174/vax/files, and compares them
// line by line, each line keyed by its first two words ("JPI PID", "LNM
// SYS$DISK"), but for the keys masked, whose values can't be the same
// on two systems: a PID, the creator's quotas, the volume's name. A key
// in masked with a value is compared to that value instead.
func run174Report(t *testing.T, s *consoletest.System, name string, masked map[string]string) {
	t.Helper()

	run174Wait(t, s, name)

	got := strings.Split(strings.TrimRight(s.Run("TYPE "+name+".TXT"), "\n"), "\n")
	want := strings.Split(strings.TrimRight(run174Repo(t, "vax/files/"+name+".TXT"), "\n"), "\n")

	key := func(line string) string {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] == "DETINFO" {
			return line
		}

		return f[0] + " " + f[1]
	}

	values := map[string]string{}
	for _, line := range got {
		values[key(line)] = line
	}

	for _, w := range want {
		k := key(w)

		g, ok := values[k]
		if !ok {
			t.Errorf("%s: no %q line (VMS's: %q)", name, k, w)

			continue
		}

		if v, ok := masked[k]; ok {
			if v != "" && g != k+" "+v {
				t.Errorf("%s: %q, want %q", name, g, k+" "+v)
			}

			continue
		}

		if g != w {
			t.Errorf("%s: %q, VMS's %q", name, g, w)
		}
	}

	if len(got) != len(want) {
		t.Errorf("%s: %d lines, VMS's %d:\n%s", name, len(got), len(want), strings.Join(got, "\n"))
	}
}

// run174Unlike are the keys of DETINFO's report that differ between any
// two systems (run174Report): the PIDs, the current priority (VMS's was
// boosted a step by its I/O while it ran), the image's device, and the
// default device's name (VMS's DUA1:, this system's DUA0:).
var run174Unlike = map[string]string{
	"JPI PID":        "",
	"JPI OWNER":      "",
	"JPI MASTER_PID": "",
	"JPI PRI":        "",
	"JPI IMAGNAME":   "",
	"LNM SYS$DISK":   "",
}

// run174Pooled are the pooled quotas, the job's (and so, in a
// subprocess, the creator's, whose account isn't VMS's SYSTEM's), and
// the job's logical names, which this system's process 1 hasn't.
var run174Pooled = []string{
	"JPI BYTLM", "JPI FILLM", "JPI ENQLM", "JPI TQLM", "JPI PRCLM", "JPI PGFLQUOTA",
	"LNM SYS$LOGIN", "LNM SYS$LOGIN_DEVICE", "LNM SYS$SCRATCH",
}

// run174D27Masks are the masks for a detached process that is held to
// its creator's quotas: the pooled ones but the timer queue entries,
// which are what the creator had left, not an account's value.
func run174D27Masks() map[string]string {
	m := run174Masks(run174Pooled...)
	delete(m, "JPI TQLM")

	return m
}

// run174Masks is run174Unlike with keys more.
func run174Masks(keys ...string) map[string]string {
	m := map[string]string{}
	for k, v := range run174Unlike {
		m[k] = v
	}

	for _, k := range keys {
		m[k] = ""
	}

	return m
}

// TestRun174Subprocesses: RUN (Process) without /DETACHED or /UIC makes a
// subprocess (docs/planning/PHASE-174 - RUN process.md, subtask 4), and
// DETINFO's report from inside it is VMS 7.1's (testdata/run174's R03,
// R04, R07, P05, Q04): its creator its owner and master, MODE and
// JOBTYPE the creator's, no terminal, PRC$M_NOUAF in its flags, its
// streams the strings given as plain logical names and nothing when none
// is given, SYS$DISK in executive mode, LIB$PUT_OUTPUT succeeding either
// way; /TRUSTED's flag; /TIME_LIMIT's CPU time; and a quota above the
// creator's held to the creator's.
func TestRun174Subprocesses(t *testing.T) {
	t.Parallel()

	s := run174System(t)
	s.Quietly("SET DEFAULT DUA0:[RUN174]")

	for _, c := range []struct {
		command, name string
		masks         map[string]string
	}{
		{"RUN/PROCESS_NAME=S03 DETINFO", "S03", run174Masks(run174Pooled...)},
		{"RUN/PROCESS_NAME=S04/INPUT=NL:/OUTPUT=S04.LOG/ERROR=S04.ERR DETINFO", "S04", run174Masks(run174Pooled...)},
		{"RUN/PROCESS_NAME=D07M/MAILBOX=9999 DETINFO", "D07M", run174Masks(run174Pooled...)},
		// VMS's SUBH (R08) was alive, a second subprocess of the job.
		{"RUN/PROCESS_NAME=D20/TRUSTED DETINFO", "D20", run174Masks(append(run174Pooled, "JPI JOBPRCCNT")...)},
		{"RUN/PROCESS_NAME=S30/TIME_LIMIT=0:01:00 DETINFO", "S30", run174Masks(append(run174Pooled, "JPI JOBPRCCNT")...)},
	} {
		out := s.Run(c.command)
		if !strings.HasPrefix(out, "%RUN-S-PROC_ID, identification of created process is ") {
			t.Errorf("%s:\n%s", c.command, out)
		}

		if got := s.Run("SHOW SYMBOL $STATUS"); got != "  $STATUS == \"%X00000001\"\n" {
			t.Errorf("%s: %s", c.command, got)
		}

		run174Report(t, s, c.name, c.masks)
	}

	// S04 wrote its line to S04.LOG, and nothing to S04.ERR, which isn't
	// made (D01's, R01).
	if got := s.Run("TYPE S04.LOG"); got != "DETINFO S04 to SYS$OUTPUT\n" {
		t.Errorf("S04.LOG: %q", got)
	}

	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING S04.ERR"); !strings.Contains(got, "NOFILES") {
		t.Errorf("S04.ERR: %q", got)
	}

	// S03, given no /OUTPUT, wrote to SYS$OUTPUT. in its default
	// directory, as VMS's processes did (R02's DIRECTORY).
	if got := s.Run("TYPE SYS$OUTPUT."); got != "DETINFO S03 to SYS$OUTPUT\nDETINFO D07M to SYS$OUTPUT\nDETINFO D20 to SYS$OUTPUT\nDETINFO S30 to SYS$OUTPUT\n" {
		t.Errorf("SYS$OUTPUT.: %q", got)
	}

	// A quota above the creator's is held to it (Q04's S29): the
	// creator's own ASTLM, not 900.
	s.Run("RUN/PROCESS_NAME=S29/AST_LIMIT=900/IO_BUFFERED=900/IO_DIRECT=900 DETINFO")

	run174Wait(t, s, "S29")

	report := s.Run("TYPE S29.TXT")

	for _, item := range []string{"ASTLM", "BIOLM", "DIOLM"} {
		want := "JPI " + item + " " + strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETJPI("","`+item+`")`)) + "\n"
		if !strings.Contains(report, want) {
			t.Errorf("S29: no %q in\n%s", want, report)
		}
	}
}

// TestRun174Messages: RUN (Process)'s refusals, each before any process
// is made, as VMS 7.1 showed them (testdata/run174's R05, R07, H08):
// PARSEFAIL for an image that isn't there and for a wildcard, CREPRC
// for a name too long and for a priority above 31 (the author's rule,
// Decision 3), DCL's NOTNEG for /NODETACHED, DIRECT for a UIC of three
// parts, IVDTIME for a delta that isn't one, VALREQ for a combination
// time; and $STATUS RUN$_CREPRC with the message's bit.
func TestRun174Messages(t *testing.T) {
	t.Parallel()

	s := run174System(t)

	for _, c := range []struct{ command, want string }{
		{"RUN/DETACHED/PROCESS_NAME=D07 NOSUCH", "%RUN-F-PARSEFAIL, error parsing NOSUCH\n-RMS-E-FNF, file not found\n"},
		{"RUN/DETACHED/PROCESS_NAME=D07W DET*", "%RUN-F-PARSEFAIL, error parsing DET*\n-LIB-E-NOWILD, no wildcard permitted\n"},
		{"RUN/PROCESS_NAME=ABCDEFGHIJKLMNOP DETINFO", "%RUN-F-CREPRC, process creation failed\n-SYSTEM-F-IVLOGNAM, invalid logical name\n"},
		{"RUN/PROCESS_NAME=P32/PRIORITY=32 DETINFO", "%RUN-F-CREPRC, process creation failed\n-SYSTEM-F-BADPARAM, bad parameter value\n"},
		{"RUN/NODETACHED DETINFO", "%DCL-W-NOTNEG, qualifier or keyword not negatable - remove \"NO\" or omit\n \\NODETACHED\\\n"},
		{"RUN/DETACHED/PROCESS_NAME=D07U/UIC=[1,2,3] DETINFO", "%DCL-W-DIRECT, invalid directory syntax - check brackets and other delimiters\n \\[1,2\\\n"},
		{"RUN/DELAY=XYZ/PROCESS_NAME=H08 TICK", "%DCL-W-IVDTIME, invalid delta time - use DDDD-HH:MM:SS.CC format\n \\0 X\\\n"},
		{"RUN/SCHEDULE=+0:00:06/PROCESS_NAME=S05B TICK", "%DCL-W-VALREQ, missing qualifier or keyword value - supply all required values\n"},
	} {
		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.command, got, c.want)
		}
	}

	s.Run("RUN/PROCESS_NAME=ABCDEFGHIJKLMNOP DETINFO")

	if got := s.Run("SHOW SYMBOL $STATUS"); got != "  $STATUS == \"%X10C0801C\"\n" {
		t.Errorf("$STATUS after CREPRC: %s", got)
	}

	if got := s.Run("SHOW SYSTEM"); strings.Count(got, "\n") != 3 {
		t.Errorf("a process was made:\n%s", got)
	}
}
