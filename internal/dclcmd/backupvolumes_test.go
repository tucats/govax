package dclcmd_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sysvol"
)

// typedSteps is a terminal's input typed a line at a time, each line's
// step run first, when the command begins to read it: a reel loaded out
// of band while BACKUP waits at its prompt.
type typedSteps struct {
	lines []string
	steps []func()
	rest  string
}

func (r *typedSteps) Read(p []byte) (int, error) {
	if r.rest == "" {
		if len(r.lines) == 0 {
			return 0, io.EOF
		}

		if r.steps[0] != nil {
			r.steps[0]()
		}

		r.rest = r.lines[0]
		r.lines, r.steps = r.lines[1:], r.steps[1:]
	}

	n := copy(p, r.rest)
	r.rest = r.rest[n:]

	return n, nil
}

// blankReelFile is an empty reel's file in a test's directory.
func blankReelFile(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestBackupAcrossReels: a save set longer than its reel goes on on the
// next, asked for at the terminal, as VMS 7.1's BACKUP wrote MV.BCK
// across two reels (testdata/bck201's M01; docs/planning/PHASE-201 -
// BACKUP on tape.md, subtask 6): COPIED for the first file before
// RESUME, VOLINV, READYWRITE, and the prompt; the next reel asked about,
// begun anew as MV0002, DENSITY's warning, and the command's status
// DENSITY's. Then the save set is listed from its second reel alone
// (NOT1STVOL, "volume 2", no files), and from its first across both
// (READYREAD), and restored across both, the files the same.
func TestBackupAcrossReels(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[T201V]")

	big1, big2 := make([]byte, 200*512), make([]byte, 200*512)
	for i := range big1 {
		big1[i], big2[i] = byte(i*7+i/512), byte(i*13+i/512+1)
	}

	s.WriteFile("[T201V]BIG1.DAT", big1, sysvol.Binary)
	s.WriteFile("[T201V]BIG2.DAT", big2, sysvol.Binary)
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[T201V]")

	mounts := s.Console.RTL.Mounts
	reels := []string{blankReelFile(t, "mv1.tap"), blankReelFile(t, "mv2.tap")}

	load := func(i int) {
		if _, err := mounts.Attach("MUA0", rms.AttachOptions{Name: reels[i], Path: reels[i], Tape: true,
			Kind: rms.AttachStanding, Capacity: 200000}); err != nil {
			t.Fatal(err)
		}
	}

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	run := func(line string, input *typedSteps, want, wantStatus string) {
		t.Helper()

		if input != nil {
			s.Console.In = input
		}

		if got := s.Run(line); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", line, got, want)
		}

		s.Console.In = nil

		if st := status(); st != wantStatus {
			t.Errorf("%s: $STATUS %s, want %s", line, st, wantStatus)
		}
	}

	mounted := func(label string) string {
		return "%MOUNT-I-MOUNTED, " + label + " mounted on _GOVAX$MUA0:\n"
	}

	asked := func(volume string) string {
		return "%BACKUP-W-MOUNTERR, volume " + volume + " on _GOVAX$MUA0 was not mounted because \n" +
			labelMismatch + "\n" + askOverwrite + "\nBACKUP> "
	}

	overwritten := func(label string) string {
		return "%BACKUP-I-LBLOVRWRITE, volume label NON-ANSI     overwritten, new label is " + label + " \n\n"
	}

	ready := func(how string) string {
		return "%BACKUP-I-RESUME, resuming operation on volume 2\n" +
			"%MOUNT-F-VOLINV, volume is not software enabled\n" +
			"%BACKUP-I-" + map[string]string{"writing": "READYWRITE", "reading": "READYREAD"}[how] +
			", mount volume 2 on _GOVAX$MUA0: for " + how + "\n" +
			`Enter "YES" when ready: `
	}

	load(0)
	run("BACKUP/NOASSIST/LOG BIG1.DAT,BIG2.DAT MUA0:MV.BCK/REWIND/LABEL=MV0001",
		&typedSteps{lines: []string{"OVERWRITE\n", "YES\n", "OVERWRITE\n"}, steps: []func(){nil, func() { load(1) }, nil}},
		mounted("MV0001")+asked("1")+overwritten("MV0001")+mounted("MV0001")+
			"%BACKUP-S-COPIED, copied SYS$SYSDEVICE:[T201V]BIG1.DAT;1\n"+
			ready("writing")+mounted("MV0002")+asked("2")+overwritten("MV0002")+
			"%BACKUP-W-DENSITY, MUA0:[]MV.BCK; does not support specified density - default used\n"+
			mounted("MV0002")+
			"%BACKUP-S-COPIED, copied SYS$SYSDEVICE:[T201V]BIG2.DAT;1\n", "10A38280")

	first, second := allReelLabels(t, reels[0]), allReelLabels(t, reels[1])
	if len(first) != 5 || !strings.HasPrefix(first[0], "VOL1MV0001 ") || !strings.HasPrefix(first[3], "EOV1MV.BCK ") {
		t.Errorf("the first reel's labels: %q", first)
	}

	if len(second) != 5 || !strings.HasPrefix(second[0], "VOL1MV0002 ") || !strings.HasPrefix(second[1], "HDR1MV.BCK           MV000100020001") ||
		!strings.HasPrefix(second[3], "EOF1MV.BCK ") {
		t.Errorf("the second reel's labels: %q", second)
	}

	// The second reel alone, still mounted: NOT1STVOL, the summary of
	// volume 2, no files, no Total line (M02).
	out := s.Run("BACKUP/LIST/NOASSIST MUA0:MV.BCK/REWIND")
	inOrder(t, out, "Listing of save set(s)\n\n%BACKUP-W-NOT1STVOL, MUA0:[000000]MV.BCK; is not the start of a save set\n\n"+
		"Save set:          MV.BCK, volume 2\n", "Buffer count:      39\n\n\nEnd of save set")

	if strings.Contains(out, "Total of") {
		t.Errorf("the second reel's listing has a total:\n%s", out)
	}

	if st := status(); st != "10A383F8" {
		t.Errorf("the second reel's listing: $STATUS %s, want 10A383F8", st)
	}

	// From the first reel across both: the files the first holds, then
	// the next asked for, and its summary after a blank line.
	again := func(line string) string {
		t.Helper()

		s.Quietly("DISMOUNT MUA0:")
		load(0)
		s.Console.In = &typedSteps{lines: []string{"YES\n"}, steps: []func(){func() { load(1) }}}

		defer func() { s.Console.In = nil }()

		return s.Run(line)
	}

	out = again("BACKUP/LIST/NOASSIST MUA0:MV.BCK/REWIND")
	inOrder(t, out, "Listing of save set(s)\n\n"+mounted("MV0001")+"Save set:          MV.BCK\n", "Buffer count:      39\n\n",
		"[T201V]BIG1.DAT;1 ", "[T201V]BIG2.DAT;1 ", "\n"+ready("reading")+mounted("MV0002")+"\nSave set:          MV.BCK, volume 2\n",
		"Buffer count:      39\n\n\nTotal of 2 files, 400 blocks\nEnd of save set")

	if st := status(); st != "10000001" {
		t.Errorf("the listing across both: $STATUS %s, want 10000001", st)
	}

	// Restored across both: BIG1.DAT made before the second reel is asked
	// for (M03), and both files the same as the saved ones.
	s.Quietly("CREATE/DIRECTORY [.R]")

	out = again("BACKUP/NOASSIST/LOG MUA0:MV.BCK/REWIND [.R]")
	if want := mounted("MV0001") + "%BACKUP-S-CREATED, created SYS$SYSDEVICE:[T201V.R]BIG1.DAT;1\n" + ready("reading") +
		mounted("MV0002") + "%BACKUP-S-CREATED, created SYS$SYSDEVICE:[T201V.R]BIG2.DAT;1\n"; out != want {
		t.Errorf("the restore:\n%s\nwant\n%s", out, want)
	}

	if st := status(); st != "10000001" {
		t.Errorf("the restore: $STATUS %s, want 10000001", st)
	}

	for _, name := range []string{"BIG1.DAT", "BIG2.DAT"} {
		if out := s.Run("DIFFERENCES [.R]" + name + " " + name); !strings.Contains(out, "Number of difference sections found: 0") {
			t.Errorf("%s restored differs:\n%s", name, out)
		}
	}

	// Compared across both.
	out = again("BACKUP/NOASSIST/COMPARE/LOG MUA0:MV.BCK/REWIND []")
	inOrder(t, out, "%BACKUP-S-COMPARED, compared SYS$SYSDEVICE:[T201V]BIG1.DAT;1\n"+ready("reading"),
		"%BACKUP-S-COMPARED, compared SYS$SYSDEVICE:[T201V]BIG2.DAT;1\n")
}

// inOrder checks that out holds each of pieces, in order.
func inOrder(t *testing.T, out string, pieces ...string) {
	t.Helper()

	rest := out

	for _, p := range pieces {
		i := strings.Index(rest, p)
		if i < 0 {
			t.Errorf("no %q in order in:\n%s", p, out)

			return
		}

		rest = rest[i+len(p):]
	}
}
