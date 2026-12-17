package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// The Phase 148 probe's replay (docs/planning/PHASE-148 - volumes among
// users.md, subtask 11): testdata/vol148's VOL148.COM runs on a
// multiuser govax as it ran on VMS 7.1, and each case's answers are
// held to the VAX's log, testdata/vol148/vax/vol148.log.
//
// The run is the rehearsal's: a system with a TESTER account in group
// 200, SYS$BATCH started, the exchange volume mounted /SYSTEM on DUA1,
// and the scratch volumes' containers, labeled V148A and V148B,
// attached to DUA2 and DUA3 and not mounted, as the packs were in VMS's
// drives, so that the procedure's MOUNT DUA2: V148A mounts one by its
// label. SYSTEM, at the console, runs the procedure.
//
// What is compared is each case's answers, not its layout: the messages
// (lines starting "%" or "-", and a message's " \SEGMENT\" line), the
// STATUS lines, CALL DVI's three lines, F$SEARCH's line, SHOW
// LOGICAL/FULL's DISK$ lines, and the probe's own lines (MEDIA_NAME,
// CONTROLLER, D04 DISMOUNTS). Node names (VMS's SIMVAX, govax's GOVAX),
// PIDs, and job tables' names are normalized, and so is a DISK$ name's equivalence: VMS's is the
// device's name with the node's ("SIMVAX$DUA2:"), govax's the physical
// name ("_DUA2:"), which its file names take (a difference DEVIATIONS.md
// lists). SHOW DEVICE's tables, SHOW DEVICE/FULL (whose layout is
// govax's own), and DIRECTORY's listings aren't compared;
// vol148Differences lists the cases govax still answers otherwise, with
// why.

// vol148Differences are the cases govax answers otherwise than VMS 7.1
// did, by case id (the n-th time an id appears, from 1, after "#"), and
// why.
var vol148Differences = map[string]string{
	"M05#1": "two kinds at once is govax's %DCL-E-BADQUALIFIERCOMBO, VMS's %DCL-W-CONFLICT (DEVIATIONS.md)",
}

// vol148KeyLine matches a line the replay compares.
var vol148KeyLine = regexp.MustCompile(`^(%|-[A-Z]|STATUS |DEVICE |  PID |  VOLNAM |SEARCH |   "DISK\$|MEDIA_NAME |CONTROLLER |D04 DISMOUNTS| \\)`)

// vol148Normalize makes a line of either log comparable: the VAX's node
// name goes, PIDs are "PID", and a job table's name is LNM$JOB.
func vol148Normalize(line string) string {
	for _, r := range []struct {
		re   *regexp.Regexp
		with string
	}{
		{regexp.MustCompile(`(SIMVAX|GOVAX)\$`), ""},
		{regexp.MustCompile(`LNM\$JOB_[0-9A-F]+`), "LNM$JOB"},
		{regexp.MustCompile(`"[0-9A-F]{8}"`), `"PID"`},
		{regexp.MustCompile(`= "_(D[A-Z]A[0-9]+:)"`), `= "$1"`},
	} {
		line = r.re.ReplaceAllString(line, r.with)
	}

	return strings.TrimRight(line, " ")
}

// vol148Case is one case of a log: its id ("M01", or "J01#2" for the
// second J01) and its key lines.
type vol148Case struct {
	id    string
	lines []string
}

// vol148Cases splits a log into its cases, in order.
func vol148Cases(log string) []vol148Case {
	var cases []vol148Case

	seen := map[string]int{}

	for _, line := range strings.Split(strings.ReplaceAll(log, "\r", ""), "\n") {
		if id, ok := strings.CutPrefix(line, "#### CASE "); ok {
			id, _, _ = strings.Cut(id, ":")
			seen[id]++
			cases = append(cases, vol148Case{id: fmt.Sprintf("%s#%d", id, seen[id])})

			continue
		}

		if len(cases) > 0 && vol148KeyLine.MatchString(line) {
			c := &cases[len(cases)-1]
			c.lines = append(c.lines, vol148Normalize(line))
		}
	}

	return cases
}

// vol148Run runs the probe on a multiuser govax and returns its log, the
// system, and SYSTEM's console session, still logged in.
func vol148Run(t *testing.T) (string, *multitest.System, *multitest.Line) {
	t.Helper()

	probe, err := filepath.Abs(filepath.Join("..", "..", "testdata", "vol148"))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(t.TempDir())

	tester := corevms.UserAccount{Name: "TESTER", UIC: 0o200<<16 | 0o201}
	// The probe mounts container files from its remote sessions, so the
	// host is open to them (docs/planning/PHASE-186 - host lockdown.md).
	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{tester}, Budget: 4 * time.Minute,
		Settings: map[string]string{corevms.MultiuserHostSetting: "true"}})

	queues, err := filepath.Abs("qman.json")
	if err != nil {
		t.Fatal(err)
	}

	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	// The volumes, as exchange.cmd makes them.
	setup := []string{
		`INITIALIZE/CONTAINER "exchange.dsk" /DEVICE=RD53 VOL148`,
		`MOUNT/CONTAINER="exchange.dsk"/WRITE DUA5`,
		`CREATE/DIRECTORY DUA5:[VOL148LOG]`,
	}

	for _, name := range []string{"VOL148", "VOL148B", "VOL148S"} {
		setup = append(setup, fmt.Sprintf(`COPY "%s"/HOST DUA5:[000000]%s.COM`,
			filepath.Join(probe, strings.ToLower(name)+".com"), name))
	}

	setup = append(setup, "DISMOUNT DUA5")

	for _, label := range []string{"V148A", "V148B"} {
		setup = append(setup,
			`INITIALIZE/CONTAINER "`+strings.ToLower(label)+`.dsk" /DEVICE=RD53 `+label,
			`MOUNT/WRITE DUA5 /CONTAINER="`+strings.ToLower(label)+`.dsk"`,
			`COPY "`+filepath.Join(probe, "v148.txt")+`"/HOST DUA5:[000000]V148.TXT`,
			"SET SECURITY/PROTECTION=(W:RE) DUA5:[000000]V148.TXT",
			"SET SECURITY/PROTECTION=(W:RE) DUA5:[000000]000000.DIR",
			"DISMOUNT DUA5")
	}

	setup = append(setup, "START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START SYS$BATCH",
		`MOUNT/CONTAINER="exchange.dsk"/SYSTEM DUA1:`)

	for _, cmd := range setup {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	for drive, file := range map[string]string{"DUA2": "v148a.dsk", "DUA3": "v148b.dsk"} {
		if _, err := s.C.Mounts.Attach(drive, rms.AttachOptions{Name: file, Path: file, Kind: rms.AttachStanding}); err != nil {
			t.Fatalf("attach %s to %s: %v", file, drive, err)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(`@DUA1:[000000]VOL148 "" DUA2: DUA3:`)

	if err := s.RunUntil(func() bool { return strings.Contains(op.Transcript(), "VOL148 finished") }); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	return s.Dispatch("TYPE DUA1:[VOL148LOG]VOL148.LOG"), s, op
}

// TestVol148Oracle holds govax to VMS 7.1's answers to the Phase 148
// probe, case by case.
func TestVol148Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	vax, err := os.ReadFile(filepath.Join("..", "..", "testdata", "vol148", "vax", "vol148.log"))
	if err != nil {
		t.Fatal(err)
	}

	got, s, op := vol148Run(t)

	if out := os.Getenv("VOL148_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(got+"\n==== TRANSCRIPT\n"+op.Transcript()), 0o600)
	}

	want, have := vol148Cases(string(vax)), vol148Cases(got)
	if len(have) != len(want) {
		t.Errorf("govax's log has %d cases, VMS's %d", len(have), len(want))
	}

	for i := range min(len(want), len(have)) {
		w, h := want[i], have[i]
		if w.id != h.id {
			t.Fatalf("case %d is %s in govax's log, %s in VMS's", i+1, h.id, w.id)
		}

		if _, known := vol148Differences[w.id]; known {
			continue
		}

		if strings.Join(w.lines, "\n") != strings.Join(h.lines, "\n") {
			t.Errorf("case %s:\nVMS 7.1:\n\t%s\ngovax:\n\t%s", w.id,
				strings.Join(w.lines, "\n\t"), strings.Join(h.lines, "\n\t"))
		}
	}

	vol148Terminal(t, s)
}

// vol148Terminal is the probe's step 6, which the author typed at the
// VAX's console after the run (testdata/vol148/vax/terminal.log): SYSTEM
// mounts the scratch volumes, one privately and one /SHARE, and logs
// out. VMS 7.1's LOGOUT dismounted both and deallocated the private
// one's device: the next login's DISMOUNTs and DEALLOCATE found nothing
// to do. govax's console LOGOUT shuts the system down, so SYSTEM logs in
// at a line of its own here, and the operator's commands stand in for
// the next login's.
func vol148Terminal(t *testing.T, s *multitest.System) {
	t.Helper()

	l, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	l.Type("MOUNT/NOASSIST DUA2: V148A", "MOUNT/NOASSIST/SHARE DUA3: V148B", "SHOW LOGICAL DISK$*", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, l.Transcript())
	}

	if got := l.Transcript(); !strings.Contains(got, `"DISK$V148A" = "_DUA2:"`) || !strings.Contains(got, `"DISK$V148B" = "_DUA3:"`) {
		t.Errorf("the terminal's mounts:\n%s", got)
	}

	for _, device := range []string{"DUA2", "DUA3"} {
		if _, mounted := s.C.RTL.Mounts.Ownership(device); mounted {
			t.Errorf("%s is still mounted after LOGOUT:\n%s", device, l.Transcript())
		}

		if pid := allocatedTo(t, s, device); pid != 0 {
			t.Errorf("%s is still allocated after LOGOUT, to %08X", device, pid)
		}
	}

	for cmd, want := range map[string]string{
		"DISMOUNT DUA2:":   "%SYSTEM-F-DEVNOTMOUNT, device is not mounted",
		"DISMOUNT DUA3:":   "%SYSTEM-F-DEVNOTMOUNT, device is not mounted",
		"DEALLOCATE DUA2:": "%SYSTEM-W-DEVNOTALLOC, device not allocated",
	} {
		if out := s.Dispatch(cmd); !strings.Contains(out, want) {
			t.Errorf("%s: %q, want %q", cmd, out, want)
		}
	}
}
