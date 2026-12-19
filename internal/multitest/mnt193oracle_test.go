package multitest_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// The probes' directories.
var (
	mnt193Dir  = filepath.Join("..", "..", "testdata", "mnt193")
	mnt193bDir = filepath.Join("..", "..", "testdata", "mnt193b")
)

// TestMNT193Oracle holds the $MOUNT and $DISMOU services, and the MOUNT
// and DISMOUNT images that call them, to testdata/mnt193, VMS 7.1's
// answers (docs/planning/PHASE-193 - mount services.md, subtask 11), by
// running the probe itself at govax, at a multiuser console set up as
// the VAX was (mnt191System, the probes' setup), and comparing each
// case's output with VMS's capture: the statuses a program's calls get
// back and the messages the services write, the item list's errors and
// the order of the checks, TESTER's privileges, the logical names, the
// operator-assisted mount from a program, $DISMOU's flags, a volume with
// files open, and the MOUNT alarm.
//
// What can't read the same on two systems is evened out first
// (mnt193Masks, after mnt191's). S00 shows each system's own setup and
// is left out. mnt193Differences are the cases govax answers otherwise,
// each checked to still differ.
func TestMNT193Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runMNT193Oracle(t, mnt193Dir, "mnt193", mnt193Differences)
}

// TestMNT193bOracle is TestMNT193Oracle for the second probe,
// testdata/mnt193b: the MOUNT and DISMOUNT facilities' messages, the
// unnamed item codes, TMPMBX, a volume marked for dismount, and a
// private mount's options without VOLPRO.
func TestMNT193bOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runMNT193Oracle(t, mnt193bDir, "mnt193b", mnt193bDifferences)
}

// runMNT193Oracle runs the probe NAME.probe in dir at govax and compares
// its cases with VMS's capture, vax/NAME.capture. With MNT193_DUMP
// naming a file, govax's capture is written there, for TestMNT193Diff.
func runMNT193Oracle(t *testing.T, dir, name string, differences map[string]string) {
	t.Helper()

	s := mnt191System(t)

	// The VAX's rights database names group 200 PROT93: TESTER is
	// [PROT93,TESTER] in its job's #JOB lines and the volumes' owners.
	if st := s.C.RTL.AddIdentifier("PROT93", 0o200<<16|0xFFFF, 0); st != 1 {
		t.Fatalf("AddIdentifier PROT93: %#x", st)
	}

	res, _ := s.RunProbeSelecting(filepath.Join(dir, name+".probe"), t.TempDir(), termscript.Selection{})

	if dump := os.Getenv("MNT193_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	want := mnt193Cases(mustReadRecord(t, filepath.Join(dir, "vax", name+".capture")))
	got := mnt193Cases(rec)

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if id == "S00" {
			continue
		}

		g, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		why, differs := differences[id]

		switch {
		case differs && g == want[id]:
			t.Errorf("%s is listed as differing (%s), but matches VMS's record", id, why)
		case !differs && g != want[id]:
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g, want[id])
		}
	}
}

// mnt193Differences are mnt193's cases govax answers otherwise than VMS
// 7.1, and why.
var mnt193Differences = map[string]string{
	"A01": "the LINK map's line for each shareable image, which on VMS names its ident, file, link date, and linker (govax's LINK takes a " +
		"shareable image's description from vmsdef's table, not the image), and SEARCH's matches in bold at a terminal",
	"C11": "MNT$M_FOREIGN: VMS 7.1 mounts a disk foreign, govax refuses it with ILLOPT (Answer 3; DEVIATIONS.md)",
	"G08": "the probe's G08 was corrected after this run, where TESTER couldn't run MN193.EXE from [MNT193]; mnt193b's G08 is the corrected one",
	"I04": "DISMOUNT's USERFILES with an image installed and no file open: VMS 7.1 counted 65535, govax shows none (dismountRefusal)",
}

// mnt193bDifferences are mnt193b's.
var mnt193bDifferences = map[string]string{
	"V01": "SET VOLUME/PROTECTION, which govax hasn't (DEVIATIONS.md's Phase 148 entry; it writes the volume's home block)",
}

// mnt193Masks even out what can't read the same on two systems, after
// mnt191Masks (carriage returns gone), in order:
var mnt193Masks = []struct {
	re   *regexp.Regexp
	with string
}{
	// MNT193D.COM's PID line: VMS's PIDs have a letter in them, and so
	// are strings to F$TYPE; govax's are all digits, and so integers,
	// whose F$FAO is the PID's value in hexadecimal. The owner's PID in
	// SHOW DEVICE/FULL and SHOW PROCESS, and an alarm's.
	{regexp.MustCompile(`#  PID = (%X)?[0-9A-F]{8}`), "#  PID = PID....."},
	{regexp.MustCompile(`(Owner process ID +|Process ID: +)0{0,7}[1-9A-F][0-9A-F]{0,7}`), "${1}PID....."},
	{regexp.MustCompile(`PID:( +)[0-9A-F]{8}`), "PID:${1}PID....."},
	// An alarm's system id, the cluster's SCSSYSTEMID (wrapped on VMS),
	// which govax has as 0.
	{regexp.MustCompile(`system id: \d+(\n\d+)?`), "system id: n"},
	// An alarm's image, by each system's name for its system directory.
	{regexp.MustCompile(`Image name:( +)\S+`), "Image name:${1}IMAGE"},
	// MNT193D.COM's VOLUMES, F$GETJPI's count of the volumes the process
	// has mounted since it logged in: SYSTEM's and the batch jobs' in one
	// case, and C11's FOREIGN mount, which govax refuses
	// (mnt193Differences), counted on VMS.
	{regexp.MustCompile(`#  VOLUMES = \d+`), "#  VOLUMES = n"},
	// The volume's operations, the batch jobs' names and the processes'
	// numbers in them, and each system's system disk and probes' disk.
	{regexp.MustCompile(`Operations completed +\d+`), "Operations completed n"},
	{regexp.MustCompile(`BATCH_\d+`), "BATCH_n"},
	{regexp.MustCompile(`(?m)^(BATCH_n +)[0-9A-F]{8}  \[`), "${1}PID.....  ["},
	{regexp.MustCompile(`DISK\$OPENVMS071:`), "DUA0:"},
	{regexp.MustCompile(`DISK\$PROBES:`), "DUA1:"},
	// SHOW SYSTEM's title and a process's counts (G03).
	{regexp.MustCompile(`(?m)^.* on node SIMVAX +DATE TIME +Uptime .*$`), "SHOW SYSTEM's title"},
	{regexp.MustCompile(`(?m)^[0-9A-F]{8}( BATCH_n +\S+ +\d+) .*?(  [BS])?$`), "PID.....$1 counts$2"},
	// A batch job's accounting: its mounted volumes too.
	{regexp.MustCompile(`(Mounted volumes|Volumes mounted):\s+\d+`), "$1: n"},
	// VMS's system rights, which govax hasn't (G08).
	{regexp.MustCompile(` \nSystem rights:\n SYS\$NODE_SIMVAX +\n`), ""},
	// MSG193.COM's next command, which the record sometimes joins to the
	// last line of the one before it (M01 on VMS, M02 at govax).
	{regexp.MustCompile(`(?m)(\S)@MSG193 \d+ \d+ \d+$`), "$1"},
	// INSTALL's screen setup, which govax's INSTALL doesn't write: the
	// G1 character set and the keypad's modes (I04).
	{regexp.MustCompile("\x1b\\)0|\x1b=|\x1b>"), ""},
}

// mnt193Cases is each case's output, by case id, with mnt191Masks and
// mnt193Masks applied.
func mnt193Cases(rec *termscript.Record) map[string]string {
	cases := mnt191Cases(rec)

	for id, text := range cases {
		for _, m := range mnt193Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[id] = text
	}

	return cases
}

// TestMNT193Diff compares a govax capture of a probe, the file
// MNT193_GOT names (the oracles write one to the file MNT193_DUMP
// names), with VMS's, MNT193_PROBE naming which (mnt193, the default, or
// mnt193b), case by case. With MNT193_OUT naming a directory, each
// differing case's two texts are written there, ID.govax and ID.vms, for
// diff. Skipped without MNT193_GOT.
func TestMNT193Diff(t *testing.T) {
	path := os.Getenv("MNT193_GOT")
	if path == "" {
		t.Skip("MNT193_GOT names no capture")
	}

	dir, name := mnt193Dir, "mnt193"
	if os.Getenv("MNT193_PROBE") == "mnt193b" {
		dir, name = mnt193bDir, "mnt193b"
	}

	want := mnt193Cases(mustReadRecord(t, filepath.Join(dir, "vax", name+".capture")))
	got := mnt193Cases(mustReadRecord(t, path))

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if g, ok := got[id]; !ok {
			t.Errorf("%s: not run", id)
		} else if g != want[id] {
			t.Errorf("%s differs", id)

			if out := os.Getenv("MNT193_OUT"); out != "" {
				clean := func(s string) []byte {
					return []byte(strings.NewReplacer("\r\n", "\n", "\r", "<CR>", "\x00", "<NUL>").Replace(s))
				}
				_ = os.WriteFile(filepath.Join(out, id+".govax"), clean(g), 0o644)
				_ = os.WriteFile(filepath.Join(out, id+".vms"), clean(want[id]), 0o644)
			}
		}
	}
}
