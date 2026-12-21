package multitest_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// dev192Dir is the probe's directory.
var dev192Dir = filepath.Join("..", "..", "testdata", "dev192")

// dev192System is a govax set up as the probe's VAX was
// (testdata/dev192/README.md's "The setup"): DUA2 holding the scratch
// volume SCR191, DUA3 empty, TTA1 and TTA2 terminal units no one is
// logged in at (two of the multiuser system's idle units), the line printer LPA0, the tapes MUA0 and MTA0 with no
// tape in them; TESTER, UIC [200,201] and no privileges, at home in
// SYS$SYSDEVICE:[TESTER]; the batch queue SYS$BATCH, stopped, as SETUP
// starts it. SYSTEM logs in at the console, an operator for every
// class, SECURITY among them.
func dev192System(t *testing.T) *multitest.System {
	t.Helper()

	tester := corevms.UserAccount{Name: "TESTER", UIC: 0o200<<16 | 0o201, Privileges: privilegeMask(t, "TMPMBX", "NETMBX")}

	s := multitest.New(t, multitest.Options{
		System: true, ConsoleDialog: true, SystemVolume: true, Budget: 30 * time.Minute,
		Accounts: []corevms.UserAccount{tester},
		Settings: map[string]string{"vax.hardware.clock": "true"},
	})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""
	s.VAXSylogin()

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	scratch := filepath.Join(t.TempDir(), "scr191.dsk")

	for _, cmd := range []string{
		`INITIALIZE/CONTAINER "` + scratch + `" /DEVICE=RD53 SCR191`,
		"CREATE/DIRECTORY SYS$SYSDEVICE:[TESTER]",
		"SET SECURITY/OWNER=[200,201] SYS$SYSDEVICE:[000000]TESTER.DIR",
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH SYS$BATCH",
		"DEFINE/DEVICE MUA0/DEVCLASS=TAPE",
		"DEFINE/DEVICE MTA0/DEVCLASS=TAPE",
		// The VAX's LP11 printed upper case only; govax's printers
		// start lower case.
		"SET PRINTER/UPPERCASE LPA0:",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if err := s.C.Commands().AttachStanding("DUA2", scratch, true, false); err != nil {
		t.Fatal(err)
	}

	// The VAX's rights database names group 200 PROT93: TESTER is
	// [PROT93,TESTER] in its alarms and its job's #JOB line.
	if st := s.C.RTL.AddIdentifier("PROT93", 0o200<<16|0xFFFF, 0); st != 1 {
		t.Fatalf("AddIdentifier PROT93: %#x", st)
	}

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		if r, ok := f.Find("TESTER"); ok {
			r.Device, r.Directory = "SYS$SYSDEVICE:", "[TESTER]"
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	s.SetPassword("SYSTEM", "SECRET192")

	res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET192"})
	if len(res.Failures) > 0 {
		t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
	}

	return s
}

// TestDEV192Oracle holds device security to testdata/dev192, VMS 7.1's
// answers (docs/planning/PHASE-192 - device security.md, subtask 12),
// by running the probe itself at govax, at a multiuser console set up
// as the VAX was (dev192System), and comparing each case's output with
// VMS's capture: the templates and profiles, what $ASSIGN, $ALLOC,
// ALLOCATE, and $QIO ask of them, a template changed, SET PROTECTION
// /DEVICE, and SET AUDIT's alarms.
//
// What can't read the same on two systems is evened out first
// (dev192Masks). S00 shows each system's own setup and is left out, and
// G01 isn't run: it boots the VAX again, and its rule is
// TestSecurityObjectsAcrossBoot's and TestAuditSettingsAcrossBoot's.
// dev192Differences are the cases govax answers otherwise, each checked
// to still differ.
func TestDEV192Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := dev192System(t)

	res, _ := s.RunProbeSelecting(filepath.Join(dev192Dir, "dev192.probe"), t.TempDir(),
		termscript.Selection{Passed: []string{"G01"}})

	if dump := os.Getenv("DEV192_DUMP"); dump != "" {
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

	want := dev192Cases(mustReadRecord(t, filepath.Join(dev192Dir, "vax", "dev192.capture")))
	got := dev192Cases(rec)

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if id == "S00" || id == "G01" {
			continue
		}

		g, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		why, differs := dev192Differences[id]

		switch {
		case differs && g == want[id]:
			t.Errorf("%s is listed as differing (%s), but matches VMS's record", id, why)
		case !differs && g != want[id]:
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g, want[id])
		}
	}
}

// dev192Differences are the cases govax answers otherwise than VMS 7.1,
// and why.
var dev192Differences = map[string]string{
	"B02": "the printer with its queue started: VMS's print symbiont is a process with channels to LPA0:, its owner " +
		"(Owner process ID, Reference count 2); govax's symbiont is no process, and LPA0: has no owner",
}

// dev192Masks even out what can't read the same on two systems, in
// order.
var dev192Masks = []struct {
	re   *regexp.Regexp
	with string
}{
	// OPCOM's times, a batch job's entry.
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`), "DATE TIME"},
	{regexp.MustCompile(`\d\d:\d\d:\d\d\.\d\d`), "TIME"},
	{regexp.MustCompile(`entry \d+\)`), "entry n)"},
	// The alarms of VMS's SET AUDIT image's own mailboxes and its
	// channels to them: govax's SET AUDIT is no image and has none.
	{regexp.MustCompile(`\x07?%{11}  OPCOM  DATE TIME  %{11}\r?\n(?:[^\r\n]+\r?\n)*?Image name:\s+\S*SETAUDIT\.EXE\r?\n(?:[^\r\n]+\r?\n)*\r?\n`), ""},
	// An alarm's system id, VMS's SCSSYSTEMID (1074, its line wrapped at
	// 80 columns) and govax's 0; its PID; and its image, each system's
	// own files.
	{regexp.MustCompile(`system id: \d+(\r\n\d+)?`), "system id: n"},
	{regexp.MustCompile(`PID:( +)[0-9A-F]{8}`), "PID:${1}PID....."},
	{regexp.MustCompile(`Image name:( +)\S+`), "Image name:${1}IMAGE"},
	// A mailbox's unit, each system's next.
	{regexp.MustCompile(`MBA\d+:`), "MBAn:"},
	// The system volume's label and owner, each system's own.
	{regexp.MustCompile(`(?:OPENVMS071|GOVAXSYS) object of class VOLUME(\r?\n)     Owner: \S+`), "SYSVOL object of class VOLUME${1}     Owner: OWNER"},
	// The system disk's volume name, which VMS's SYS$SYSDEVICE gives.
	{regexp.MustCompile(`DISK\$OPENVMS071:`), "DUA0:"},
	// SYSTEM's rights from the VAX's DECnet: its identifier NET$MANAGE
	// and the system right SYS$NODE_SIMVAX, neither govax's.
	{regexp.MustCompile(` NET\$MANAGE +\r?\n \r?\nSystem rights:\r?\n SYS\$NODE_SIMVAX +\r?\n`), ""},
	// A SYNCHRONIZE of a job already ended and gone (VMS's), as
	// mnt191's oracle evens it out.
	{regexp.MustCompile(`%JBC-E-NOSUCHENT, no such entry\r\n`), ""},
	// A command's first letter echoed before an alarm broke into the
	// read, and so redisplayed after it (VMS's), or typed after it
	// (govax's): when the script typed is the two systems' own timing.
	{regexp.MustCompile(`\x00\$ S(\r?\n\x07?%{11}  OPCOM)`), "\x00$$ ${1}"},
	// An owner's PID in $GETDVI's items, each system's own; an empty one
	// (no owner) stays. DEV192S writes one all of whose digits are
	// decimal as F$TYPE's INTEGER, in hexadecimal: govax's 00000302 as
	// %X0000012E.
	{regexp.MustCompile(`#  PID = (%X)?[0-9A-F]{8}`), "#  PID = PID....."},
	// An owner's PID in SHOW DEVICE/FULL and SHOW PROCESS, each
	// system's own; none (00000000) stays.
	{regexp.MustCompile(`(Owner process ID +|Process ID: +)0{0,7}[1-9A-F][0-9A-F]{0,7}`), "${1}PID....."},
	// A device's operations, each system's own I/O.
	{regexp.MustCompile(`Operations completed +\d+`), "Operations completed n"},
	// A batch job's accounting: the I/O, memory, and times are each
	// system's own.
	{regexp.MustCompile(`(Buffered I/O count|Direct I/O count|Peak working set size|Peak page file size|Page faults|Volumes mounted|Mounted volumes):\s+\d+`), "$1: n"},
	{regexp.MustCompile(`  Charged CPU time:[^\r]*(\r\n[0-9.]+)?`), "  Charged CPU time: t"},
	// Carriage returns, last, as mnt191's oracle evens them out.
	{regexp.MustCompile(`\r`), ""},
}

// dev192CaseMasks even out one case's output, after dev192Masks.
var dev192CaseMasks = map[string][]struct {
	re   *regexp.Regexp
	with string
}{
	// The program's line after a mailbox write, which VMS 7.1 wrote
	// between the write's two alarms (WRITE, then LOGICAL) and govax
	// after both: VMS's AUDIT$SERVER sends an alarm when it gets to it,
	// govax's as the access is granted.
	"H03": {{regexp.MustCompile(`#MW R0=%X00000001 IOSB=%X0001 N=14\n`), ""}},
}

// dev192Focus keeps, of a case's output, only the lines its pattern
// matches. A02 shows each device's profile, its $GETDVI items, and SHOW
// DEVICE/FULL, as SYSTEM sees them: the profiles and the items that
// speak of security and ownership are compared, the rest being each
// system's hardware (the simh VAX's RD54 system disk, its tapes' TU81
// and TE16, the console's I/O counts and channels, the disks' MSCP
// characteristics in DEVCHAR2), which govax doesn't model.
var dev192Focus = map[string]*regexp.Regexp{
	"A02": regexp.MustCompile(`^(#DEV |#NODEV |\S+ object of class |     Owner: |     Protection: |     Access Control List|` +
		`#  (FULLDEVNAM|DEVCLASS|SHR|SPL|ALL|MNT|OWNUIC|PID|VPROT) = )`),
}

// dev192Cases is each case's output, by case id, with dev192Masks,
// dev192CaseMasks, and dev192Focus applied.
func dev192Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range dev192Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		for _, m := range dev192CaseMasks[c.ID] {
			text = m.re.ReplaceAllString(text, m.with)
		}

		if focus, ok := dev192Focus[c.ID]; ok {
			var kept []string

			for line := range strings.Lines(text) {
				if focus.MatchString(line) {
					kept = append(kept, line)
				}
			}

			text = strings.Join(kept, "")
		}

		cases[c.ID] = text
	}

	return cases
}

// TestDEV192Diff compares a govax capture of the probe, the file
// DEV192_GOT names (TestDEV192Oracle writes one to the file DEV192_DUMP
// names), with VMS's, case by case: for working on the oracle without
// running the probe again. With DEV192_OUT naming a directory, each
// differing case's two texts are written there, ID.govax and ID.vms, for
// diff. Skipped without DEV192_GOT.
func TestDEV192Diff(t *testing.T) {
	path := os.Getenv("DEV192_GOT")
	if path == "" {
		t.Skip("DEV192_GOT names no capture")
	}

	want := dev192Cases(mustReadRecord(t, filepath.Join(dev192Dir, "vax", "dev192.capture")))
	got := dev192Cases(mustReadRecord(t, path))

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if g, ok := got[id]; !ok {
			t.Errorf("%s: not run", id)
		} else if g != want[id] {
			t.Errorf("%s differs", id)

			if dir := os.Getenv("DEV192_OUT"); dir != "" {
				clean := func(s string) []byte {
					return []byte(strings.NewReplacer("\r\n", "\n", "\r", "<CR>", "\x00", "<NUL>").Replace(s))
				}
				_ = os.WriteFile(filepath.Join(dir, id+".govax"), clean(g), 0o644)
				_ = os.WriteFile(filepath.Join(dir, id+".vms"), clean(want[id]), 0o644)
			}
		}
	}
}
