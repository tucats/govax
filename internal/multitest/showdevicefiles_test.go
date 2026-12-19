package multitest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestShowDeviceFiles is SHOW DEVICE/FILES (docs/planning/PHASE-193 -
// mount services.md): the files open on a volume, the index file first
// with no process, then each open with its process's name and PID, as
// VMS 7.1 listed them (testdata/mnt193's I01). A file opened twice is
// listed twice; a closed one goes from the list.
func TestShowDeviceFiles(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	s.WriteFile("DUA1:[ALICE]HELD.DAT", "a record")

	a.Type("OPEN/READ H DUA1:[ALICE]HELD.DAT", "OPEN/READ/SHARE H2 DUA1:[ALICE]HELD.DAT", `WRITE SYS$OUTPUT "OPENED"`)
	runUntil(t, s, "OPENED", a)

	pid := ""
	if m := regexp.MustCompile(`(?m)^([0-9A-F]{8}) ALICE `).FindStringSubmatch(s.Dispatch("SHOW SYSTEM/PROCESS=ALICE")); m != nil {
		pid = m[1]
	}

	got := s.Dispatch("SHOW DEVICE/FILES DUA1:")

	want := regexp.MustCompile(`^\nFiles accessed on device GOVAX\$DUA1: on \d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d\n\n` +
		`Process name      PID     File name\n` +
		` {16}00000000  \[000000\]INDEXF\.SYS;1\n` +
		`ALICE {11}` + pid + `  \[ALICE\]HELD\.DAT;1\n` +
		`ALICE {11}` + pid + `  \[ALICE\]HELD\.DAT;1\n$`)
	if pid == "" || !want.MatchString(got) {
		t.Errorf("SHOW DEVICE/FILES DUA1: with ALICE (%s) holding HELD.DAT twice:\n%s", pid, got)
	}

	a.Type("CLOSE H", "CLOSE H2", `WRITE SYS$OUTPUT "CLOSED"`)
	runUntil(t, s, "CLOSED", a)

	if got := s.Dispatch("SHOW DEVICE/FILES DUA1:"); strings.Contains(got, "HELD.DAT") {
		t.Errorf("SHOW DEVICE/FILES DUA1: after the CLOSEs:\n%s", got)
	}

	if got := s.Dispatch("SHOW DEVICE/FILES DUA7:"); !strings.Contains(got, "DEVNOTMOUNT") {
		t.Errorf("SHOW DEVICE/FILES DUA7:, an empty drive: %q, want DEVNOTMOUNT", got)
	}
}
