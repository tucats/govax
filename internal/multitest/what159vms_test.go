package multitest_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/what"
)

// TestWhat159OnVMSOracle replays round 3 of the Phase 159 probe
// (testdata/what159/what159c.com; docs/planning/PHASE-159 - WHAT
// utility.md, subtask 6) and holds govax to VMS 7.1's log of it
// (vax/what159c.raw): WHAT run by SYSTEM at OPA0 with two subprocesses,
// one at DCL and one running W159CH, and TESTER's batch job running
// W159CH with a subprocess of its own. Every line from the procedure's
// PROCESSES label to its PUT_BACK label is compared: the commands as
// SET VERIFY echoes them, SUBMIT's and SPAWN's messages, SHOW QUEUE/FULL,
// WHAT not installed (B01, B02) and installed (C01 to C11) with its
// statuses, INSTALL LIST/FULL of both entries, and DCL's three refusals.
//
// The procedure is put on DUA1 as the exchange volume had it, with
// WHAT.EXE and PLIGRTL.EXE copied there from the system volume and then
// taken off it, as the procedure expects to find neither. On VMS the
// images govax built failed (WHAT's CLI$ routines are govax's, XFC and
// all), and the procedure built both there from MACRO; on govax the
// images govax built run, so the procedure goes straight from A01 to the
// part compared.
//
// What can't read the same on two systems is evened out first: the
// times, WHAT's CPU times and durations, the PIDs (each named by the
// process its line shows), the day of the month, and the system volume's
// name and directories in INSTALL LIST's headings. The job's file is
// compared with its device evened out, but only a physical device's name
// is evened out, so a concealed one still shows.
func TestWhat159OnVMSOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, SystemVolume: true, Accounts: []corevms.UserAccount{tester}})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	probe := func(name string) []byte {
		t.Helper()

		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "what159", name))
		if err != nil {
			t.Fatal(err)
		}

		return data
	}
	lines := func(data []byte) []string {
		return strings.Split(strings.TrimRight(strings.ReplaceAll(string(data), "\r", ""), "\n"), "\n")
	}

	// DUA1:[000000] as the exchange volume had it (exchangec.cmd), but
	// for [MAR], which only the fallback reads.
	exchange := filepath.Join(t.TempDir(), "exchange.dsk")
	for _, cmd := range []string{
		`INITIALIZE/CONTAINER "` + exchange + `" /DEVICE=RD53 WHAT159C`,
		`MOUNT/WRITE DUA1 /CONTAINER="` + exchange + `"`,
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	for name, file := range map[string]string{
		"WHAT159C.COM": "what159c.com",
		"W159CB.COM":   "w159cb.com",
		"W159CH.MAR":   "w159ch.mar",
		"W159C.OPT":    "w159c.opt",
	} {
		s.WriteFile("DUA1:[000000]"+name, lines(probe(file))...)
	}

	cld, err := fs.ReadFile(what.Files, what.CommandFile)
	if err != nil {
		t.Fatal(err)
	}

	s.WriteFile("DUA1:[000000]WHAT.CLD", lines(cld)...)

	for _, cmd := range []string{
		"COPY SYS$SYSTEM:WHAT.EXE DUA1:[000000]WHAT.EXE",
		"COPY SYS$SHARE:PLIGRTL.EXE DUA1:[000000]PLIGRTL.EXE",
		"START/QUEUE/MANAGER",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") || strings.Contains(out, "-W-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	// The procedure does nothing if either image is already where it puts
	// them; STARTUP.COM installed PLIGRTL, which has to go first.
	_ = s.Dispatch("INSTALL REMOVE SYS$SHARE:PLIGRTL.EXE")

	if out := s.Dispatch("DELETE SYS$SYSTEM:WHAT.EXE;*,SYS$SHARE:PLIGRTL.EXE;*"); strings.Contains(out, "-E-") {
		t.Fatalf("DELETE: %s", out)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("SET TERMINAL/WIDTH=132", "@DUA1:[000000]WHAT159C")

	deadline := time.Now().Add(3 * time.Minute)
	if err := s.RunUntil(func() bool {
		return strings.Contains(op.Transcript(), "\nW159CDONE") || time.Now().After(deadline)
	}); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	transcript := op.Transcript()
	if !strings.Contains(transcript, "#### images built by govax") {
		t.Errorf("the procedure didn't run govax's images:\n%s", transcript)
	}

	got := round3Lines(t, transcript)
	want := round3Lines(t, string(probe("vax/what159c.raw")))

	for i := range max(len(got), len(want)) {
		var g, w string
		if i < len(got) {
			g = got[i]
		}

		if i < len(want) {
			w = want[i]
		}

		if g != w {
			t.Errorf("line %d:\n\tgot  %q\n\twant %q", i+1, g, w)
		}
	}
}

// round3Lines are the lines of text, a log of round 3's procedure, from
// its PROCESSES label to its PUT_BACK label, evened out as
// TestWhat159OnVMSOracle says.
func round3Lines(t *testing.T, text string) []string {
	t.Helper()

	text = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`).ReplaceAllString(strings.ReplaceAll(text, "\r", ""), "")

	start := strings.Index(text, "\n$ PROCESSES:\n")
	end := strings.Index(text, "\n$ PUT_BACK:\n")

	if start < 0 || end < start {
		t.Fatalf("no PROCESSES to PUT_BACK in:\n%s", text)
	}

	// A WHAT line: the PID, then the terminal, user, and image, then the
	// CPU time and the duration. Its process is named by what it shows.
	row := regexp.MustCompile(`^([0-9A-F]{8}) (\S+)( +\*? *)(\S+)( +)(\S+)( +)\d\d:\d\d:\d\d\.\d\d +\d+ \d\d:\d\d:\d\d$`)
	roles := map[string]string{
		"OPA0 SYSTEM WHAT":    "LOGIN",
		"OPA0 SYSTEM (DCL)":   "SUB",
		"OPA0 SYSTEM W159CH":  "IMG",
		"BATCH TESTER W159CH": "JOB",
		"BATCH TESTER (DCL)":  "JOB_SUB",
	}

	evens := []struct {
		pattern *regexp.Regexp
		with    string
	}{
		{regexp.MustCompile(`^(WHAT on \S+ at )[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d,`), "${1}TIME,"},
		{regexp.MustCompile(`(Submitted )[ \d]\d(-[A-Z]{3}-\d{4}) \d\d:\d\d:\d\d\.\d\d`), "${1}DD${2} TIME"},
		{regexp.MustCompile(`_SIMVAX\$[A-Z]{3}\d+:`), "_SIMVAX$$DISK:"},
		{regexp.MustCompile(`^DISK\$\w+:<[^>]*>\.EXE$`), "DISK$$VOLUME:<DIRECTORY>.EXE"},
	}

	var out []string

	for _, line := range strings.Split(text[start+1:end], "\n") {
		line = strings.TrimRight(line, " ")

		if m := row.FindStringSubmatch(line); m != nil {
			role, ok := roles[m[2]+" "+m[4]+" "+m[6]]
			if !ok {
				role = "OTHER"
			}

			out = append(out, role+" "+m[2]+m[3]+m[4]+m[5]+m[6]+" CPU DURATION")

			continue
		}

		for _, e := range evens {
			line = e.pattern.ReplaceAllString(line, e.with)
		}

		out = append(out, line)
	}

	return out
}
