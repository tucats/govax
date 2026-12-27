package sysman_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/hostlock"
)

// runLines runs each DCL line in s, and returns their output.
func runLines(s *consoletest.System, lines ...string) string {
	var out strings.Builder

	for _, line := range lines {
		out.WriteString(s.Run(line))
	}

	return out.String()
}

// TestContainerStepRefused: /STEP of a disk drive is STEPDISK, and of a
// reel whose name has no number NOSERIES; neither attaches anything.
func TestContainerStepRefused(t *testing.T) {
	t.Parallel()

	s, one, _ := containerSystem(t)
	node := nodeName(s)
	plain := filepath.Join(s.Console.HostRoot, "plain.tap")

	got := withoutOPCOM(session(t, s,
		fmt.Sprintf(`CONTAINER ATTACH/STEP DUA2: "%s"`, one),
		fmt.Sprintf(`CONTAINER ATTACH/STEP/CREATE MUA0: "%s"`, plain),
	))

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	want := noderr + "-SYSMAN-E-STEPDISK, _" + node + "$DUA2: is not a tape drive - omit /STEP\n" +
		noderr + `-SYSMAN-E-NOSERIES, container "` + plain + `" has no number to step to the next reel` + "\n"

	if got != want {
		t.Errorf("session:\n%s\nwant:\n%s", got, want)
	}

	if _, ok := s.Console.Mounts.Tape("MUA0"); ok {
		t.Error("NOSERIES left a reel in MUA0")
	}

	if _, err := os.Stat(plain); err == nil {
		t.Error("NOSERIES made the reel's file")
	}
}

// TestContainerStepDismount: a series of two reels stepped by DISMOUNT,
// which unloads each: the second loaded by the stacker (SHOW's
// "stepping", the operators told), then, with no third file and no
// /CREATE, the drive left empty and the operators told the series ended.
func TestContainerStepDismount(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	node := nodeName(s)
	root := s.Console.HostRoot

	for _, name := range []string{"week_01.tap", "week_02.tap"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	out := session(t, s,
		fmt.Sprintf(`CONTAINER ATTACH/STEP MUA0: "%s"`, filepath.Join(root, "week_01.tap")),
		"CONTAINER SHOW MUA0",
	)

	if !strings.Contains(out, "not mounted, static, stepping") {
		t.Errorf("SHOW:\n%s", out)
	}

	out = runLines(s, "INITIALIZE MUA0: WEEK1", "MOUNT MUA0: WEEK1", "DISMOUNT MUA0:")

	loaded := `Container "week_02.tap" loaded in _` + node + `$MUA0: by its stacker`
	if !strings.Contains(out, loaded) {
		t.Errorf("first DISMOUNT:\n%s\nwant %q", out, loaded)
	}

	tape, ok := s.Console.Mounts.Tape("MUA0")
	if !ok || tape.End() != 0 {
		t.Fatalf("after the first DISMOUNT, MUA0 holds %v, %v; want week_02.tap, blank", tape, ok)
	}

	if a, _ := s.Console.Mounts.AttachmentOf("MUA0"); !strings.HasSuffix(a.Path, "week_02.tap") || !a.Stacked || !a.Stepping {
		t.Errorf("MUA0's attachment: %+v", a)
	}

	out = runLines(s, "INITIALIZE MUA0: WEEK2", "MOUNT MUA0: WEEK2", "DISMOUNT MUA0:")

	ended := `The stacker of _` + node + `$MUA0: has no reel after "week_02.tap"`
	if !strings.Contains(out, ended) {
		t.Errorf("second DISMOUNT:\n%s\nwant %q", out, ended)
	}

	if _, ok := s.Console.Mounts.Tape("MUA0"); ok {
		t.Error("MUA0 isn't empty at the series' end")
	}

	if _, err := os.Stat(filepath.Join(root, "week_03.tap")); err == nil {
		t.Error("the stacker made week_03.tap without /CREATE")
	}
}

// TestContainerStepVolumeSet: a file copied to a tape past its reel's
// end goes on on the next reel, which the stacker made, blank, and
// which is initialized with the next volume's label, no operator asked,
// in a single-user system, where no operator could answer. The file is
// then copied back across both reels, the stacker loading the second
// for reading.
func TestContainerStepVolumeSet(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	root := s.Console.HostRoot
	first := filepath.Join(root, "set_01.tap")
	big, text := bigTextFile(t, root)

	session(t, s, fmt.Sprintf(`CONTAINER ATTACH/STEP/CREATE/CAPACITY=1 MUA0: "%s"`, first))

	out := runLines(s, "INITIALIZE MUA0: SET1", "MOUNT MUA0: SET1",
		fmt.Sprintf(`COPY "%s" MUA0:BIG.TXT`, big), `WRITE SYS$OUTPUT "COPY: ", $STATUS`,
		"DISMOUNT MUA0:")

	if !strings.Contains(out, "COPY: %X00000001") && !strings.Contains(out, "COPY: %X10000001") {
		t.Fatalf("COPY across reels:\n%s", out)
	}

	if strings.Contains(out, "Request ") {
		t.Errorf("the operators were asked for a volume:\n%s", out)
	}

	if info, err := os.Stat(filepath.Join(root, "set_02.tap")); err != nil || info.Size() == 0 {
		t.Fatalf("set_02.tap: %v, %v\n%s", info, err, out)
	}

	// The DISMOUNT unloaded the second reel, and the stacker made a
	// third, which is detached before the set is read back.
	session(t, s, "CONTAINER DETACH MUA0:", fmt.Sprintf(`CONTAINER ATTACH/STEP MUA0: "%s"`, first))

	back := filepath.Join(root, "back.txt")
	out = runLines(s, "MOUNT MUA0: SET1", fmt.Sprintf(`COPY MUA0:BIG.TXT "%s"`, back),
		`WRITE SYS$OUTPUT "BACK: ", $STATUS`, "DISMOUNT MUA0:")

	if strings.Contains(out, "Request ") {
		t.Errorf("the operators were asked for a volume reading:\n%s", out)
	}

	if got, _ := os.ReadFile(back); !bytes.Equal(got, text.Bytes()) {
		t.Errorf("the file copied back is %d bytes, want %d:\n%s", len(got), text.Len(), out)
	}
}

// bigTextFile writes big.txt in root, 15,000 lines of 80 characters:
// 1.2 million bytes, more than a reel of /CAPACITY=1 holds. It returns
// the file's path and its text.
func bigTextFile(t *testing.T, root string) (string, *bytes.Buffer) {
	t.Helper()

	var text bytes.Buffer
	for i := range 15000 {
		fmt.Fprintf(&text, "%-79s\n", fmt.Sprintf("line %d of the file that is copied across two reels", i+1))
	}

	big := filepath.Join(root, "big.txt")
	if err := os.WriteFile(big, text.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	return big, &text
}

// TestContainerStepBackward: a stacker loads reels in order, so a
// request for a volume before the one loaded (a search of the set
// wrapping around to its start: REMOUNT) and a read that finds a blank
// reel are asked of the operators, as with no stacker; at a single-user
// govax nobody answers, and DIRECTORY, TYPE, and COPY fail as VMS 7.1's
// DIRECTORY did after a REMOUNT aborted, RMS$_FND over SS$_ABORT. No
// blank reel is initialized for a read, and no reel is made but the one
// the unload stepped to.
func TestContainerStepBackward(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	root := s.Console.HostRoot
	big, _ := bigTextFile(t, root)

	session(t, s, fmt.Sprintf(`CONTAINER ATTACH/STEP/CREATE/CAPACITY=1 MUA0: "%s"`, filepath.Join(root, "set_01.tap")))

	out := runLines(s, "INITIALIZE MUA0: SET1", "MOUNT MUA0: SET1", fmt.Sprintf(`COPY "%s" MUA0:BIG.TXT`, big))
	if strings.Contains(out, "Request ") {
		t.Fatalf("the operators were asked for a volume writing:\n%s", out)
	}

	for _, c := range []struct{ cmd, want string }{
		{"DIRECTORY MUA0:BIG.TXT", "%DIRECT-E-OPENIN, error opening MUA0:[]BIG.TXT;* as input\n" +
			"-RMS-E-FND, ACP file or directory lookup failed\n-SYSTEM-F-ABORT, abort\n"},
		{"TYPE MUA0:BIG.TXT", "%TYPE-W-SEARCHFAIL, error searching for MUA0:[]BIG.TXT;\n" +
			"-RMS-E-FND, ACP file or directory lookup failed\n-SYSTEM-F-ABORT, abort\n"},
		{"COPY MUA0:BIG.TXT SYS$SYSDEVICE:[000000]", "%COPY-E-SEARCHFAIL, error searching for MUA0:[]BIG.TXT;\n" +
			"-RMS-E-FND, ACP file or directory lookup failed\n-SYSTEM-F-ABORT, abort\n"},
	} {
		if got := s.Run(c.cmd); !strings.HasSuffix(got, c.want) {
			t.Errorf("%s\n%s\nwant it to end\n%s", c.cmd, got, c.want)
		}
	}

	if out := s.Run("DIRECTORY MUA0:BIG.TXT"); !strings.Contains(out, "REMOUNT relative volume 1 (SET1)") &&
		!strings.Contains(out, "MOUNT relative volume 2 (SET102)") {
		t.Errorf("no request for the set's volume:\n%s", out)
	}

	if _, err := os.Stat(filepath.Join(root, "set_04.tap")); err == nil {
		t.Error("the stacker made a fourth reel for a read")
	}

	if info, err := os.Stat(filepath.Join(root, "set_03.tap")); err != nil || info.Size() != 0 {
		t.Errorf("set_03.tap, the reel the unload stepped to, should be blank: %v, %v", info, err)
	}
}

// TestContainerStepCreateLimit: a series with /CREATE creates at most 99
// blank reels; the step after the 99th ends the series, the drive empty
// and no file made, and the operators are told why (docs/SECURITY.md,
// S3-3).
func TestContainerStepCreateLimit(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	root := s.Console.HostRoot

	session(t, s, fmt.Sprintf(`CONTAINER ATTACH/STEP/CREATE MUA0: "%s"`, filepath.Join(root, "c_001.tap")))

	var out strings.Builder
	for range 100 {
		out.WriteString(runLines(s, "MOUNT/FOREIGN MUA0:", "DISMOUNT MUA0:"))
	}

	if _, err := os.Stat(filepath.Join(root, "c_100.tap")); err != nil {
		t.Errorf("the 99th blank reel, c_100.tap, wasn't made: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "c_101.tap")); err == nil {
		t.Error("a 100th blank reel, c_101.tap, was made")
	}

	if a, ok := s.Console.RTL.Mounts.AttachmentOf("MUA0"); ok {
		t.Errorf("MUA0 still holds %s", a.Path)
	}

	if !strings.Contains(out.String(), "the series has created 99 blank reels, the most it may") {
		t.Errorf("the operators weren't told why the series ended:\n%s", lastLines(out.String(), 12))
	}
}

// lastLines is the last n lines of text.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}

	return strings.Join(lines, "\n")
}

// TestContainerStepBusy: a series ends at a reel another govax session
// has, the operators told why and the reel left as it is.
func TestContainerStepBusy(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	root := s.Console.HostRoot
	next := filepath.Join(root, "week_02.tap")

	for _, path := range []string{filepath.Join(root, "week_01.tap"), next} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	lock, err := hostlock.TryLock(next)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = lock.Close() }()

	session(t, s, fmt.Sprintf(`CONTAINER ATTACH/STEP MUA0: "%s"`, filepath.Join(root, "week_01.tap")))

	out := runLines(s, "INITIALIZE MUA0: WEEK1", "MOUNT MUA0: WEEK1", "DISMOUNT MUA0:")
	if !strings.Contains(strings.Join(strings.Fields(out), " "), "the next reel is in use by another govax session") {
		t.Errorf("DISMOUNT:\n%s", out)
	}

	if _, ok := s.Console.Mounts.Tape("MUA0"); ok {
		t.Error("the busy reel was loaded")
	}
}
