package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// The security review of tapes, Survey 3 (docs/SECURITY.md, Appendix D;
// docs/planning/PHASE-203 - tapes milestone.md, subtask 7): what a user
// at a remote terminal can do with the tape drives, their reels, and a
// stacker, with the host locked (vax.multiuser.host false, the default).

// tapeSecDir makes a host directory for reels, short so that no command
// wraps at the terminal's 80 columns, with blank reels for names.
func tapeSecDir(t *testing.T, names ...string) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "t203")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// TestTapeSecurity203StepAfterLogout: a series that an operator started
// from the container list goes on after the operator logs out. Another
// user's DISMOUNT steps the drive to the next reel the list names, the
// list read again, with nothing of the operator's process left to use,
// and a name the list doesn't have ends the series, the drive empty.
func TestTapeSecurity203StepAfterLogout(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t)})
	dir := tapeSecDir(t, "week_01.tap", "week_02.tap", "week_03.tap")
	s.C.HostRoot = dir

	writeList(t, dir, `{"Week_01": {"path": "week_01.tap", "class": "tape"},`+
		` "Week_02": {"path": "week_02.tap", "class": "tape"}}`)

	carol := secLogin(t, s, "CAROL", "OPER")
	carol.Type("MCR SYSMAN CONTAINER ATTACH/STEP MUA0 WEEK_01", "LOGOUT")
	secRun(t, s, carol)

	if out := after(carol.Transcript(), "MCR SYSMAN CONTAINER ATTACH/STEP MUA0 WEEK_01"); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Fatalf("CAROL's attach: %q", out)
	}

	// CAROL's process is gone; the console's DISMOUNT unloads the reel.
	for _, cmd := range []string{"MOUNT/FOREIGN MUA0:", "DISMOUNT MUA0:"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if got := attachedTo(s, "MUA0"); got != filepath.Join(dir, "week_02.tap") {
		t.Fatalf("after the first step MUA0 holds %q, want week_02.tap", got)
	}

	// WEEK_03 isn't listed, though its file is there: the series ends.
	for _, cmd := range []string{"MOUNT/FOREIGN MUA0:", "DISMOUNT MUA0:"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if got := attachedTo(s, "MUA0"); got != "" {
		t.Errorf("a name the list hasn't was stepped to: MUA0 holds %q", got)
	}
}

// TestTapeSecurity203HostLocked: with the host locked and no container
// list, a remote operator can't start a series by host path, with /STEP
// or /CREATE, nor make a reel with /CREATE, whatever its privileges; no
// file is made.
func TestTapeSecurity203HostLocked(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t)})
	dir := tapeSecDir(t, "set_01.tap")

	commands := []string{
		`MCR SYSMAN CONTAINER ATTACH/STEP MUA0 "` + dir + `/set_01.tap"`,
		`MCR SYSMAN CONTAINER ATTACH/STEP/CREATE MUA1 "` + dir + `/new_01.tap"`,
		`MCR SYSMAN CONTAINER ATTACH/CREATE MUA2 "` + dir + `/new.tap"`,
	}

	carol := secLogin(t, s, "CAROL", "OPER", "SYSPRV")
	carol.Type(commands...)
	secRun(t, s, carol)

	for _, cmd := range commands {
		if out := after(carol.Transcript(), cmd); !strings.Contains(out, "-E-") && !strings.Contains(out, "-F-") {
			t.Errorf("CAROL's %s wasn't refused: %q", cmd, out)
		}
	}

	for _, drive := range []string{"MUA0", "MUA1", "MUA2"} {
		if got := attachedTo(s, drive); got != "" {
			t.Errorf("%s holds %q", drive, got)
		}
	}

	for _, name := range []string{"new_01.tap", "new.tap"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s was made", name)
		}
	}
}

// TestTapeSecurity203Private: a labeled tape is mounted for one process.
// ALICE, without privilege, can't mount a drive by the TAPE template's
// protection (S:RWPL,O:RWPL,G:R,W), nor reach the files on CAROL's tape
// while CAROL has it mounted, even with the drive opened to the world.
func TestTapeSecurity203Private(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t)})
	dir := tapeSecDir(t, "a.tap", "b.tap")

	for drive, name := range map[string]string{"MUA0": "a.tap", "MUA1": "b.tap"} {
		path := filepath.Join(dir, name)
		if _, err := s.C.RTL.Mounts.Attach(drive, rms.AttachOptions{Name: path, Path: path, Tape: true, Kind: rms.AttachStanding}); err != nil {
			t.Fatal(err)
		}
	}

	a := secLogin(t, s, "ALICE")
	a.Type("MOUNT/FOREIGN MUA0:")
	secRun(t, s, a)

	if out := after(a.Transcript(), "MOUNT/FOREIGN MUA0:"); !strings.Contains(out, "NOPRIV") {
		t.Errorf("ALICE's mount of a closed drive: %q", out)
	}

	openDrives(t, s, "MUA1")

	carol := secLogin(t, s, "CAROL", "OPER")
	carol.Type("INITIALIZE MUA1: PRIV1", "MOUNT MUA1: PRIV1",
		"OPEN/WRITE F SECRET.TXT", `WRITE F "CAROL'S"`, "CLOSE F", "COPY SECRET.TXT MUA1:")
	secRun(t, s, carol)

	if out := after(carol.Transcript(), "MOUNT MUA1: PRIV1"); !strings.Contains(out, "PRIV1 mounted") ||
		strings.Contains(after(carol.Transcript(), "COPY SECRET.TXT MUA1:"), "%COPY-") {
		t.Fatalf("CAROL's mount: %q\n%s", out, carol.Transcript())
	}

	// Each of ALICE's tries, and what refuses it: RMS doesn't find
	// another job's private tape (RMS$_DNR, as for a private disk), and
	// the commands that need the drive itself find it mounted or
	// allocated. Before Survey 3, DIRECTORY listed the tape and TYPE
	// typed CAROL's file (S3-3).
	tries := []struct{ cmd, want string }{
		{"DIRECTORY MUA1:", "-RMS-E-DNR"},
		{"TYPE MUA1:SECRET.TXT", "-SYSTEM-W-DEVALLOC"},
		{"COPY MUA1:SECRET.TXT []", "-SYSTEM-W-DEVALLOC"},
		{"COPY SYS$LOGIN:LOGIN.COM MUA1:", "-SYSTEM-W-DEVALLOC"},
		{"OPEN/READ F MUA1:SECRET.TXT", "-RMS-E-DNR"},
		{`WRITE SYS$OUTPUT "<", F$SEARCH("MUA1:*.*"), ">"`, "<>"},
		{`WRITE SYS$OUTPUT "<", F$FILE_ATTRIBUTES("MUA1:SECRET.TXT","RFM"), ">"`, "-SYSTEM-W-DEVALLOC"},
		{"BACKUP MUA1:SECRET.TXT []", "DEVMOUNT"},
		{"INITIALIZE MUA1: PRIV2", "DEVMOUNT"},
		{"SET MAGTAPE MUA1:/REWIND", "DEVNOTFOR"},
		{"MOUNT MUA1: PRIV1", "DEVALLOC"},
		{"MOUNT/FOREIGN MUA1:", "DEVALLOC"},
	}

	for _, try := range tries {
		a.Type(try.cmd)
	}

	secRun(t, s, a)

	for _, try := range tries {
		out := after(a.Transcript(), try.cmd)
		if !strings.Contains(out, try.want) || strings.Contains(out, "CAROL'S") {
			t.Errorf("ALICE's %s on CAROL's tape: %q, want %s", try.cmd, out, try.want)
		}
	}
}
