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

// mnt191Dir is the probe's directory.
var mnt191Dir = filepath.Join("..", "..", "testdata", "mnt191")

// mnt191System is a govax set up as the probe's VAX was
// (testdata/mnt191/README.md's "The setup"): DUA2 holding the scratch
// volume SCR191, an RD53 container attached as a drive's pack is
// loaded, DUA3 empty; TESTER, UIC [200,201] and no privileges, at home
// in SYS$SYSDEVICE:[TESTER]; the batch queue SYS$BATCH, stopped, as the
// script starts it.
func mnt191System(t *testing.T) *multitest.System {
	t.Helper()

	tester := corevms.UserAccount{Name: "TESTER", UIC: 0o200<<16 | 0o201, Privileges: privilegeMask(t, "TMPMBX", "NETMBX")}

	// A multiuser govax, as the probe's VAX was: OPA0 an operator for
	// every class, a private volume the default, a job's private volume
	// dismounted at its end. SYSTEM logs in at the console, which the
	// probe runs at (mnt191Login). The host's clock, as `govax probe`
	// runs: the script's SLEEPs and the requests' waits are the host's
	// seconds. The node is the simh VAX's, so that full device names
	// and OPCOM's lines read the same.
	s := multitest.New(t, multitest.Options{
		System: true, ConsoleDialog: true, SystemVolume: true, Budget: 20 * time.Minute,
		Accounts: []corevms.UserAccount{tester},
		Settings: map[string]string{"vax.hardware.clock": "true"},
	})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""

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
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if err := s.C.Commands().AttachStanding("DUA2", scratch, true); err != nil {
		t.Fatal(err)
	}

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		if r, ok := f.Find("TESTER"); ok {
			r.Device, r.Directory = "SYS$SYSDEVICE:", "[TESTER]"
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	s.SetPassword("SYSTEM", "SECRET191")

	res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET191"})
	if len(res.Failures) > 0 {
		t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
	}

	return s
}

// TestMNT191Oracle holds MOUNT to testdata/mnt191, VMS 7.1's answers
// (docs/planning/PHASE-191 - containers and devices.md, subtask 15), by
// running the probe itself at govax, as `govax probe` runs it through the
// govax connection, at a multiuser console set up as the VAX was
// (mnt191System), and comparing each case's output with VMS's capture:
// the drives as SHOW DEVICE and $GETDVI see them, MOUNT's labels,
// logical names, and kinds, /OVERRIDE=IDENTIFICATION, the empty drive,
// and the operator-assisted mount, its requests and REPLY's answers, from
// OPA0 and from batch jobs.
//
// What can't read the same on two systems is evened out first
// (mnt191Masks). S00 shows each system's own setup and is left out, and
// P01 isn't run: it needs a person at the VAX to load a pack, and its rule
// (the mount completes when a container is attached) is
// TestMountAssistAttach191's. mnt191Pending are the cases later subtasks
// finish, and mnt191Differences those govax answers otherwise, each
// checked to still differ.
//
// The probe takes about two and a half minutes, most of it the script's
// SLEEPs and the batch jobs' waits.
func TestMNT191Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := mnt191System(t)

	res, _ := s.RunProbeSelecting(filepath.Join(mnt191Dir, "mnt191.probe"), t.TempDir(),
		termscript.Selection{Passed: []string{"P01"}})

	if dump := os.Getenv("MNT191_DUMP"); dump != "" {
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

	want := mnt191Cases(mustReadRecord(t, filepath.Join(mnt191Dir, "vax", "mnt191.capture")))
	got := mnt191Cases(rec)

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if id == "S00" || id == "P01" {
			continue
		}

		g, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		why, pending := mnt191Pending[id]
		if !pending {
			why, pending = mnt191Differences[id]
		}

		switch {
		case pending && g == want[id]:
			t.Errorf("%s is listed as differing (%s), but matches VMS's record", id, why)
		case !pending && g != want[id]:
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g, want[id])
		}
	}
}

// mnt191Pending are the cases later subtasks of Phase 191 finish, and
// why they differ until then.
var mnt191Pending = map[string]string{
	"O01": "subtask 17: a drive's protection refuses TESTER's mounts (NOPRIV); subtask 16: INITIALIZE's NOVOLPRO",
	"O02": "subtask 17: SET and SHOW SECURITY/CLASS=DEVICE; subtask 16: INITIALIZE's NOVOLPRO",
	"Q02": "subtask 16: INITIALIZE of the empty drive, INIT's MEDOFL",
	"Q03": "subtask 16: INITIALIZE of the attached container",
}

// mnt191Differences are the cases govax answers otherwise than VMS 7.1,
// and why (DEVIATIONS.md's Phase 191 entry).
var mnt191Differences = map[string]string{
	"H07": "VMS's OPCOM showed the request once more during the first SYNCHRONIZE, as it didn't in H02 on the same timeline; govax repeats a request only when MOUNT asks again (unconfirmed when VMS repeats one)",
}

// mnt191Masks even out what can't read the same on two systems, in
// order:
var mnt191Masks = []struct {
	re   *regexp.Regexp
	with string
}{
	// OPCOM's times, a batch job's entry, a request's number (in OPCOM's
	// lines and the REPLY typed with it).
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`), "DATE TIME"},
	{regexp.MustCompile(`\d\d:\d\d:\d\d\.\d\d`), "TIME"},
	{regexp.MustCompile(`entry \d+\)`), "entry n)"},
	{regexp.MustCompile(`(?i)(request) \d+`), "$1 n"},
	{regexp.MustCompile(`(/ABORT|/TO|/PENDING)=\d+`), "$1=n"},
	// A job's logical name table, named for its job's address in
	// memory, and the quota VMS shows of it, which govax's has not.
	{regexp.MustCompile(`LNM\$JOB_[0-9A-F]{8}`), "LNM$$JOB_x"},
	{regexp.MustCompile(`  \[Quota=\(\d+,\d+\)\]`), ""},
	// A volume's logical names: VMS's equivalence is the device's full
	// name, "SIMVAX$DUA2:", govax's "_DUA2:", since RMS takes no node in
	// a device's name (DEVIATIONS.md's Phase 191 entry); and the table's
	// name wrapped to a line of its own where VMS's longer line passed 80
	// columns.
	{regexp.MustCompile(`= "(?:SIMVAX\$|_)([A-Z]{3}\d+:)" \[concealed`), `= "_$1" [concealed`},
	{regexp.MustCompile(`(\(LNM\$[A-Z0-9_$x]+)\r\n\)`), "$1)"},
	// The system's own volumes' names (DISK$* in D01 and D02): VMS's
	// system disk and govax's, and govax's scratch RAM disk.
	{regexp.MustCompile(`  "DISK\$\w+" \[exec\] = "_(?:DUA0|DUA1|MDA0):" \[concealed,terminal\]\r\n`), ""},
	// A batch job's accounting, but for its mounted volumes: the I/O,
	// memory, and times are each system's own.
	{regexp.MustCompile(`(Buffered I/O count|Direct I/O count|Peak working set size|Peak page file size|Page faults):\s+\d+`), "$1: n"},
	{regexp.MustCompile(`  Charged CPU time:[^\r]*(\r\n[0-9.]+)?`), "  Charged CPU time: t"},
	// A prompt a broadcast came to before a command was typed at it:
	// where it falls is the two systems' timing (a batch job's mount
	// request reaches OPA0 before SUBMIT's prompt at govax, after it at
	// VMS, which writes the prompt again).
	{regexp.MustCompile(`\x00\$ \r\n`), ""},
	// A SYNCHRONIZE of a job already ended and gone: govax keeps an end
	// until a SYNCHRONIZE has it, Phase 98's model of the VAX's timing,
	// where VMS's jobs here were gone (DEVIATIONS.md's Phase 191 entry).
	{regexp.MustCompile(`%JBC-E-NOSUCHENT, no such entry\r\n`), ""},
	// govax's line naming /CONTAINER under a label that can't be one
	// (B05, B06; docs/planning/PHASE-191 - containers and devices.md,
	// Decision 13).
	{regexp.MustCompile(`-GOVAX-I-REASON, a container file is named by /CONTAINER: [^\r]*\r\n device\r\n`), ""},
	// Carriage returns, last: VMS writes some commands' lines as CR LF CR
	// (SHOW DEVICE's) and a broadcast without a CR before it, govax
	// otherwise. The output's carriage control is the terminal driver's
	// business, held to other probes; here the text is compared.
	{regexp.MustCompile(`\r`), ""},
	// OPCOM's word that a stopped job's request was canceled: VMS's job
	// took its stop before the stopper's next prompt, govax's once the
	// prompt has lent it the CPU (H02, H07). Each is put before the
	// SYNCHRONIZE typed after the STOP.
	{regexp.MustCompile(`(\x00\$ SYNCHRONIZE/ENTRY='\$ENTRY'\n)(\a%{11}  OPCOM  DATE TIME  %{11}\nRequest n was canceled\n\n)`), "$2$1"},
}

// mnt191Cases is each case's output, by case id, with mnt191Masks
// applied.
func mnt191Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range mnt191Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}

// TestMNT191Diff compares a govax capture of the probe, the file
// MNT191_GOT names (TestMNT191Oracle writes one to the file MNT191_DUMP
// names), with VMS's, case by case: for working on the oracle without
// running the probe again. With MNT191_OUT naming a directory, each
// differing case's two texts are written there, ID.govax and ID.vms, for
// diff. Skipped without MNT191_GOT.
func TestMNT191Diff(t *testing.T) {
	path := os.Getenv("MNT191_GOT")
	if path == "" {
		t.Skip("MNT191_GOT names no capture")
	}

	want := mnt191Cases(mustReadRecord(t, filepath.Join(mnt191Dir, "vax", "mnt191.capture")))
	got := mnt191Cases(mustReadRecord(t, path))

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if g, ok := got[id]; !ok {
			t.Errorf("%s: not run", id)
		} else if g != want[id] {
			t.Errorf("%s differs", id)

			if dir := os.Getenv("MNT191_OUT"); dir != "" {
				clean := func(s string) []byte {
					return []byte(strings.NewReplacer("\r\n", "\n", "\r", "<CR>", "\x00", "<NUL>").Replace(s))
				}
				_ = os.WriteFile(filepath.Join(dir, id+".govax"), clean(g), 0o644)
				_ = os.WriteFile(filepath.Join(dir, id+".vms"), clean(want[id]), 0o644)
			}
		}
	}
}

// TestMNT191P01 is the probe's P01 at govax (subtask 15): a batch job's
// MOUNT of SCR191B waits for the operator, who puts the pack in the drive
// (at the VAX, simh's attach; here SYSMAN's CONTAINER ATTACH, typed at
// OPA0), and the mount completes by itself: the operator is told the
// request was satisfied, and the job's log, from its first command to
// its EXIT, reads as VMS 7.1's did, MOUNTED and RQSTDON, the volume
// mounted on DUA3, and its accounting's one mounted volume.
func TestMNT191P01(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := mnt191System(t)
	con := s.Console()

	scratch := filepath.Join(t.TempDir(), "scr191b.dsk")
	if out := s.Dispatch(`INITIALIZE/CONTAINER "` + scratch + `" /DEVICE=RD53 SCR191B`); out != "" {
		t.Fatalf("INITIALIZE/CONTAINER: %s", out)
	}

	src, err := os.ReadFile(filepath.Join(mnt191Dir, "MNT191J.COM"))
	if err != nil {
		t.Fatal(err)
	}

	s.WriteFile("DUA0:[TESTER]MNT191J.COM", strings.Split(strings.TrimRight(string(src), "\n"), "\n")...)

	// step types line at the console and runs the system until its
	// output since then holds want.
	step := func(line, want string) string {
		t.Helper()

		before := len(con.Text())
		con.Type(line + "\r")

		if err := con.RunUntil(func() bool { return strings.Contains(con.Text()[before:], want) }); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, con.Text()[before:])
		}

		return con.Text()[before:]
	}

	step("START/QUEUE SYS$BATCH", "$ ")
	step("SUBMIT/NOPRINTER/LOG_FILE=SYS$SYSDEVICE:[TESTER]P01.LOG/PARAMETERS=P01 SYS$SYSDEVICE:[TESTER]MNT191J",
		"Please mount volume SCR191B in device _SIMVAX$DUA3:\np01 comment")
	step(`MCR SYSMAN CONTAINER ATTACH DUA3 "`+scratch+`"`, "was satisfied.")
	step("SYNCHRONIZE/ENTRY='$ENTRY'", "$ ")
	out := step("TYPE SYS$SYSDEVICE:[TESTER]P01.LOG", "Mounted volumes:")

	// The log from its first command to its EXIT, and its accounting's
	// mounted volumes, evened out as the oracle's cases are.
	logPart := func(text string) string {
		start, end := strings.Index(text, "$ S = 1"), strings.Index(text, "$ EXIT")
		if start < 0 || end < start {
			t.Fatalf("no log in:\n%s", text)
		}

		mounted := regexp.MustCompile(`Mounted volumes:\s+\d+`).FindString(text)

		text = text[start:end] + mounted
		for _, m := range mnt191Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		return text
	}

	var vms string

	for _, c := range mustReadRecord(t, filepath.Join(mnt191Dir, "vax", "mnt191.capture")).Cases {
		if c.ID == "P01" {
			for _, p := range c.Pieces {
				vms += string(p.Output)
			}
		}
	}

	if got, want := logPart(out), logPart(strings.ReplaceAll(vms, "\x00", "")); got != want {
		t.Errorf("P01's log:\ngot  %q\nwant %q", got, want)
	}
}

// TestMNT191StopJob: STOP/QUEUE/ENTRY of a batch job whose MOUNT waits
// for an operator ends the mount as a forced exit ends MOUNT's image on
// VMS: the job's log says JOBABORT and OPRQSTCAN, $STATUS is JOBABORT's,
// and the procedure (SET NOON) goes on to its EXIT, the job ending with
// its own status, as VMS 7.1's did (testdata/mnt191's H02 and H07).
func TestMNT191StopJob(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := mnt191System(t)
	con := s.Console()

	src, err := os.ReadFile(filepath.Join(mnt191Dir, "MNT191J.COM"))
	if err != nil {
		t.Fatal(err)
	}

	s.WriteFile("DUA0:[TESTER]MNT191J.COM", strings.Split(strings.TrimRight(string(src), "\n"), "\n")...)

	step := func(line, want string) string {
		t.Helper()

		before := len(con.Text())
		con.Type(line + "\r")

		if err := con.RunUntil(func() bool { return strings.Contains(con.Text()[before:], want) }); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, con.Text()[before:])
		}

		return con.Text()[before:]
	}

	step("START/QUEUE SYS$BATCH", "$ ")
	step("SUBMIT/NOPRINTER/LOG_FILE=SYS$SYSDEVICE:[TESTER]H07.LOG/PARAMETERS=H07 SYS$SYSDEVICE:[TESTER]MNT191J",
		"Please mount volume SCR191 in device _SIMVAX$DUA3:")
	step("STOP/QUEUE/ENTRY='$ENTRY' SYS$BATCH", "was canceled")

	if out := step("SYNCHRONIZE/ENTRY='$ENTRY'", "$ "); strings.Contains(out, "JOBABORT") {
		t.Errorf("the job ended with JOBABORT, not its own status:\n%s", out)
	}

	out := step("TYPE SYS$SYSDEVICE:[TESTER]H07.LOG", "$ EXIT")
	out += step("", "$ ")

	if strings.Contains(out, "job terminated") {
		t.Errorf("the stopped job's log has a logout report:\n%s", out)
	}

	for _, want := range []string{
		"%MOUNT-I-OPRQST, Please mount volume SCR191 in device _SIMVAX$DUA3:\n" +
			"%JBC-F-JOBABORT, job aborted during execution\n" +
			"%MOUNT-I-OPRQSTCAN, operator request canceled\n" +
			"$ S = $STATUS\n",
		"#STATUS %X00048084\n",
		"$ EXIT",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the job's log lacks %q:\n%s", want, out)
		}
	}
}
