package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// tester is the probe's other account, TESTER, in a group of its own.
var tester = corevms.UserAccount{Name: "TESTER", UIC: 0o200<<16 | 0o201}

// TestWhat159ProcessItemsOracle replays part C of the Phase 159 probe's
// round 2 (testdata/what159/what159b.com's C01) and holds govax to VMS
// 7.1's log of it (vax/what159b.raw; docs/planning/PHASE-159 - WHAT
// utility.md, V.4, V.5, V.10): the operator, at OPA0, with a subprocess
// at DCL (W159_SUB), and TESTER's batch job running W159H with a
// subprocess of its own, run W159J, which lists what $GETJPI says of
// each process WHAT will show. Its heading and those four processes'
// lines are compared; the processes only VMS has (its servers, ACPs) and
// only govax has are passed over.
//
// What can't read the same on two systems is evened out first: the
// times and CPU times, the PIDs (each named by its process), the job's
// entry number (BATCH_n), and the disk's name.
func TestWhat159ProcessItemsOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{tester}})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	read := func(name string) []string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "what159", name))
		if err != nil {
			t.Fatal(err)
		}

		return strings.Split(strings.TrimRight(strings.ReplaceAll(string(data), "\r", ""), "\n"), "\n")
	}

	for _, cmd := range []string{
		"CREATE/DIRECTORY/PROTECTION=(S:RWED,O:RWED,G:RE,W:RE) DUA1:[W159]",
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START/JOB_LIMIT=2 W159_Q",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA1:[W159]W159J.MAR", read("w159j.mar")...)
	s.WriteFile("DUA1:[W159]W159H.MAR", read("w159h.mar")...)

	job := read("w159b.com")
	for i, line := range job {
		job[i] = strings.ReplaceAll(line, "SYS$SYSDEVICE:[W159]", "DUA1:[W159]")
	}

	s.WriteFile("DUA1:[W159]W159B.COM", job...)

	for _, cmd := range []string{
		"SET DEFAULT DUA1:[W159]",
		"MACRO/NOLIST W159J", "LINK/NOMAP W159J",
		"MACRO/NOLIST W159H", "LINK/NOMAP W159H",
		"SET SECURITY/PROTECTION=(W:RE) W159H.EXE",
	} {
		if out := s.Dispatch(cmd); out != "" {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	// W159J runs once the job runs W159H and has its subprocess.
	sys := s.C.RTL.System
	ready := func() bool {
		hibernating, sub := false, false

		for _, env := range sys.Processes() {
			name := strings.TrimSpace(env.Process.Name)
			hibernating = hibernating || strings.HasPrefix(name, "BATCH_") && strings.Contains(env.Process.ImageName, "W159H")
			sub = sub || name == "TESTER_1"
		}

		return hibernating && sub
	}

	op.Type("SET TERMINAL/WIDTH=255", "SET DEFAULT DUA1:[W159]",
		"SUBMIT/USER=TESTER/NOPRINTER/NOLOG_FILE/QUEUE=W159_Q W159B.COM",
		"SPAWN/NOWAIT/INPUT=NL:/OUTPUT=NL:/PROCESS=W159_SUB WAIT 00:04:00")
	op.TypeWhen(ready, "RUN W159J")

	deadline := time.Now().Add(time.Minute)
	if err := s.RunUntil(func() bool {
		return strings.Contains(op.Transcript(), "END status=") || time.Now().After(deadline)
	}); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	got := w159jLines(t, op.Transcript())
	want := w159jLines(t, strings.Join(read("vax/what159b.raw"), "\n"))

	for i := 0; i < max(len(got), len(want)); i++ {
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

// w159jLines are W159J's heading and the lines of the four processes the
// probe set up, from text, a log with W159J's output in it, evened out
// as TestWhat159ProcessItemsOracle says.
func w159jLines(t *testing.T, text string) []string {
	t.Helper()

	start := strings.Index(text, "W159J now=")
	if start < 0 {
		t.Fatalf("no W159J output in:\n%s", text)
	}

	end := strings.Index(text[start:], "END status=")
	if end < 0 {
		t.Fatalf("W159J's output doesn't end:\n%s", text[start:])
	}

	lines := strings.Split(text[start:start+end], "\n")

	// The PIDs, by process name; the job's number taken out.
	process := regexp.MustCompile(`^P ([0-9A-F]{8}) "([^"]*)"`)
	names := map[string]string{"00000000": "0"}

	for _, line := range lines {
		if m := process.FindStringSubmatch(line); m != nil {
			names[m[1]] = regexp.MustCompile(`^BATCH_\d+$`).ReplaceAllString(m[2], "BATCH_n")
		}
	}

	pid := regexp.MustCompile(`\b[0-9A-F]{8}\b`)
	even := strings.NewReplacer
	times := regexp.MustCompile(`(now|login)=[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`)
	cpu := regexp.MustCompile(`cpu=\d+`)
	disk := even("SIMVAX$DUA0:", "DISK:", "_DUA1:", "DISK:", "DUA1:", "DISK:")
	keep := map[string]bool{"SYSTEM": true, "W159_SUB": true, "BATCH_n": true, "TESTER_1": true}

	var (
		out   []string
		procs = map[string][]string{}
	)

	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " ")

		if strings.HasPrefix(line, "W159J now=") {
			line = pid.ReplaceAllStringFunc(line, func(p string) string {
				if n, ok := names[p]; ok {
					return n
				}

				return p
			})
			out = append(out, times.ReplaceAllString(line, "$1=TIME"))

			continue
		}

		m := process.FindStringSubmatch(line)
		if m == nil || !keep[names[m[1]]] {
			continue
		}

		line = pid.ReplaceAllStringFunc(line, func(p string) string {
			if n, ok := names[p]; ok {
				return n
			}

			return p
		})
		line = regexp.MustCompile(`"BATCH_\d+"`).ReplaceAllString(line, `"BATCH_n"`)
		line = cpu.ReplaceAllString(times.ReplaceAllString(line, "$1=TIME"), "cpu=n")
		procs[names[m[1]]] = []string{line}

		if i+1 < len(lines) {
			procs[names[m[1]]] = append(procs[names[m[1]]], disk.Replace(strings.TrimRight(lines[i+1], " ")))
			i++
		}
	}

	// The processes in one order, whatever order their PIDs put them in.
	for _, name := range []string{"SYSTEM", "W159_SUB", "BATCH_n", "TESTER_1"} {
		if procs[name] == nil {
			out = append(out, "(no "+name+")")
		}

		out = append(out, procs[name]...)
	}

	return out
}
