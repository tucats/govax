package sysman_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/rms"
)

// containerSystem is a govax whose profile root is a temporary
// directory, with two scratch containers in it, for SYSMAN's CONTAINER
// commands: their paths, labeled ONE and TWO.
func containerSystem(t *testing.T) (*consoletest.System, string, string) {
	t.Helper()

	root := t.TempDir()
	one := filepath.Join(root, "one.dsk")
	two := filepath.Join(root, "two.dsk")

	for path, label := range map[string]string{one: "ONE", two: "TWO"} {
		if err := damage.BuildSample(path, label); err != nil {
			t.Fatal(err)
		}
	}

	s := consoletest.NewSystem(t, nil)
	s.Console.HostRoot = root

	return s, one, two
}

// withoutOPCOM is text with OPCOM's messages taken out: the console is
// an operator, and sees each attach and detach.
func withoutOPCOM(text string) string {
	var kept []string

	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.Contains(lines[i], "%%%%%%%%%%%  OPCOM") {
			for i < len(lines) && lines[i] != "" {
				i++
			}

			continue
		}

		kept = append(kept, lines[i])
	}

	return strings.Join(kept, "\n")
}

// nodeName is s's node name, as messages give it.
func nodeName(s *consoletest.System) string {
	return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETSYI("NODENAME")`))
}

// TestContainerAttachShowDetach attaches a container by its host path,
// shows it, and detaches it; SHOW with none, and by a prefix; SHOW the
// file's name alone, /FULL its path on a line of its own.
func TestContainerAttachShowDetach(t *testing.T) {
	t.Parallel()

	s, one, two := containerSystem(t)
	node := nodeName(s)

	got := withoutOPCOM(session(t, s,
		"CONTAINER SHOW DUA2",
		fmt.Sprintf(`CONTAINER ATTACH DUA2: "%s"`, one),
		fmt.Sprintf(`CONTAINER ATTACH DUA3 "%s" /NOWRITE`, two),
		"CONTAINER SHOW DUA2",
		"CONTAINER SHOW/FULL DUA",
		"CONTAINER DETACH DUA2:",
		"CONTAINER SHOW DUA3",
		"CONTAINER DETACH DUA3",
		"EXIT"))

	want := "%SYSMAN-I-NOCONTAINERS, no containers are attached\n" +
		"Containers on node " + node + "\n\n" +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "Device", "Container", "Volume", "Status") +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "_"+node+"$DUA2:", "one.dsk", "ONE", "not mounted, static") +
		"Containers on node " + node + "\n\n" +
		fmt.Sprintf("%-20s %-12s %s\n", "Device", "Volume", "Status") +
		fmt.Sprintf("%-20s %-12s %s\n", "_"+node+"$DUA2:", "ONE", "not mounted, static") +
		`Path: "` + one + `"` + "\n\n" +
		fmt.Sprintf("%-20s %-12s %s\n", "_"+node+"$DUA3:", "TWO", "not mounted, write-locked, static") +
		`Path: "` + two + `"` + "\n" +
		"Containers on node " + node + "\n\n" +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "Device", "Container", "Volume", "Status") +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "_"+node+"$DUA3:", "two.dsk", "TWO", "not mounted, write-locked, static")

	// DUA0, the system volume's drive, is in /FULL's listing of DUA too.
	got = regexp.MustCompile(`(?m)^_[A-Z0-9]+\$DUA0: .*\n(.*\n)*?\n`).ReplaceAllString(got, "")

	if got != want {
		t.Errorf("session:\n%s\nwant:\n%s", got, want)
	}

	// The drives made exist, and are disks.
	if got := s.Run(`WRITE SYS$OUTPUT F$GETDVI("DUA2","DEVCLASS")`); strings.TrimSpace(got) != "1" {
		t.Errorf("DUA2's DEVCLASS = %q, want 1 (a disk)", got)
	}
}

// TestContainerRefusals checks each refusal's message: a drive with a
// container, one container in two drives, a file that isn't there or
// isn't regular, an empty drive, a drive that isn't a disk, a RAM disk,
// a name that can't be a drive's, and the system volume's drive.
func TestContainerRefusals(t *testing.T) {
	t.Parallel()

	s, one, two := containerSystem(t)
	node := nodeName(s)
	missing := filepath.Join(filepath.Dir(one), "missing.dsk")
	dir := filepath.Dir(one)

	got := withoutOPCOM(session(t, s,
		fmt.Sprintf(`CONTAINER ATTACH DUA2 "%s"`, one),
		fmt.Sprintf(`CONTAINER ATTACH DUA2 "%s"`, two),
		fmt.Sprintf(`CONTAINER ATTACH DUA3 "%s"`, one),
		fmt.Sprintf(`CONTAINER ATTACH DUA3 "%s"`, missing),
		fmt.Sprintf(`CONTAINER ATTACH DUA3 "%s"`, dir),
		"CONTAINER DETACH DUA4",
		fmt.Sprintf(`CONTAINER ATTACH NLA0 "%s"`, two),
		fmt.Sprintf(`CONTAINER ATTACH DUA "%s"`, two),
		"CONTAINER DETACH DUA0",
		"EXIT"))

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	dev := func(d string) string { return "_" + node + "$" + d + ":" }
	want := noderr + "-SYSMAN-E-DRIVEFULL, " + dev("DUA2") + ` holds container "` + one + `" - use CONTAINER DETACH first` + "\n" +
		noderr + `-SYSMAN-E-INUSE, container "` + one + `" is attached to ` + dev("DUA2") + "\n" +
		noderr + `-SYSMAN-E-OPENIN, error opening "` + missing + `" as input` + "\n" +
		"-RMS-E-FNF, file not found\n" +
		noderr + `-SYSMAN-E-NOTREGULAR, container "` + dir + `" is not a regular file` + "\n" +
		noderr + "-SYSMAN-E-NOCONTAINER, " + dev("DUA4") + " holds no container\n" +
		noderr + "-SYSMAN-E-NODISK, " + dev("NLA0") + " is not a disk or tape drive\n" +
		noderr + "-SYSTEM-W-NOSUCHDEV, no such device available\n" +
		noderr + "-SYSMAN-E-VOLMOUNTED, a volume is mounted on " + dev("DUA0") + " - dismount it first\n"

	if got != want {
		t.Errorf("session:\n%s\nwant:\n%s", got, want)
	}
}

// TestContainerBusy: a container another govax process has is refused as
// BUSY, and not as another drive's, until that process lets it go.
func TestContainerBusy(t *testing.T) {
	t.Parallel()

	s, one, _ := containerSystem(t)

	other, err := hostlock.TryLock(one)
	if err != nil {
		t.Fatal(err)
	}

	attach := fmt.Sprintf(`CONTAINER ATTACH DUA2 "%s"`, one)
	want := "%SYSMAN-I-NODERR, error returned from node " + nodeName(s) + "\n" +
		`-SYSMAN-E-BUSY, container "` + one + `" is in use by another govax session` + "\n"

	if got := withoutOPCOM(session(t, s, attach, attach+"/NOWRITE", "EXIT")); got != want+want {
		t.Errorf("session:\n%s\nwant twice:\n%s", got, want)
	}

	_ = other.Close()

	if got := withoutOPCOM(session(t, s, attach, "EXIT")); strings.Contains(got, "-E-") {
		t.Errorf("after it was let go:\n%s", got)
	}

	if _, err := hostlock.TryLock(one); !errors.Is(err, hostlock.ErrLocked) {
		t.Errorf("an attached container's lock: %v, want ErrLocked", err)
	}
}

// TestContainerList attaches by containers.json's names: a listed name
// in any case, a write-locked entry, a name the list hasn't, a path
// (refused while there is a list), and a list that can't be used.
func TestContainerList(t *testing.T) {
	t.Parallel()

	s, one, two := containerSystem(t)
	node := nodeName(s)
	root := s.Console.HostRoot
	list := filepath.Join(root, "containers.json")

	text := `{"Data": "one.dsk", "Reference": {"path": "two.dsk", "write": false}}`
	if err := os.WriteFile(list, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	got := withoutOPCOM(session(t, s,
		"CONTAINER ATTACH DUA2 DATA",
		`CONTAINER ATTACH DUA3 "reference"`,
		"CONTAINER ATTACH DUA4 other",
		fmt.Sprintf(`CONTAINER ATTACH DUA4 "%s"`, one),
		"CONTAINER SHOW DUA2",
		"CONTAINER SHOW DUA3",
		"EXIT"))

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	want := noderr + "-SYSMAN-E-NOTLISTED, no container called OTHER is in the container list\n" +
		noderr + `-SYSMAN-E-NOTLISTED, no container called ` + one + ` is in the container list` + "\n" +
		"Containers on node " + node + "\n\n" +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "Device", "Container", "Volume", "Status") +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "_"+node+"$DUA2:", "Data", "ONE", "not mounted, static") +
		"Containers on node " + node + "\n\n" +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "Device", "Container", "Volume", "Status") +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "_"+node+"$DUA3:", "Reference", "TWO", "not mounted, write-locked, static")

	if got != want {
		t.Errorf("session:\n%s\nwant:\n%s", got, want)
	}

	// A list that can't be used refuses every name, and says why.
	if err := os.WriteFile(list, []byte(`{"data": "one.dsk", "DATA": "two.dsk"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	got = session(t, s, "CONTAINER DETACH DUA2", "CONTAINER ATTACH DUA2 DATA", "EXIT")

	// The operators are told of the detach, and of the list.
	for _, want := range []string{"Container Data detached from _" + node + "$DUA2:",
		`The container list containers.json can't be used: "data" and "DATA" name the same container`} {
		if !strings.Contains(got, want) {
			t.Errorf("OPCOM didn't say %q:\n%s", want, got)
		}
	}

	got = withoutOPCOM(got)
	want = noderr + "-SYSMAN-E-BADLIST, the container list can't be used\n" +
		`-GOVAX-I-REASON, "data" and "DATA" name the same container` + "\n"

	if got != want {
		t.Errorf("with a list that can't be used:\n%s\nwant:\n%s", got, want)
	}

	_ = two
}

// TestContainerReels puts reels in tape drives (docs/planning/PHASE-197 -
// tapes plan and containers.md, Decision 6): a blank reel by its path,
// one write-locked, one made by /CREATE (empty and owner-only), and a
// missing one refused without /CREATE; SHOW lists them with no volume;
// DETACH takes one out. A tape drive STARTUP.COM didn't define is
// NOSUCHDEV, not made, and /CREATE of a disk drive is CREATEDISK.
func TestContainerReels(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	node := nodeName(s)
	dir := t.TempDir()
	blank := filepath.Join(dir, "blank.tap")
	locked := filepath.Join(dir, "locked.tap")
	made := filepath.Join(dir, "made.tap")

	for _, path := range []string{blank, locked} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got := withoutOPCOM(session(t, s,
		fmt.Sprintf(`CONTAINER ATTACH MUA0: "%s"`, blank),
		fmt.Sprintf(`CONTAINER ATTACH MUA1: "%s" /NOWRITE`, locked),
		fmt.Sprintf(`CONTAINER ATTACH MUA2: "%s"`, made),
		fmt.Sprintf(`CONTAINER ATTACH MUA2: "%s" /CREATE`, made),
		fmt.Sprintf(`CONTAINER ATTACH MUA4: "%s" /CREATE`, made+"4"),
		fmt.Sprintf(`CONTAINER ATTACH DUA5: "%s" /CREATE`, filepath.Join(dir, "new.dsk")),
		"CONTAINER SHOW MU",
		"CONTAINER DETACH MUA1",
		"CONTAINER SHOW MUA1",
		"EXIT"))

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	dev := func(d string) string { return "_" + node + "$" + d + ":" }
	row := func(d, name, status string) string {
		return fmt.Sprintf("%-20s %-24s %-12s %s\n", dev(d), name, "(none)", status)
	}
	want := noderr + `-SYSMAN-E-OPENIN, error opening "` + made + `" as input` + "\n" +
		"-RMS-E-FNF, file not found\n" +
		noderr + "-SYSTEM-W-NOSUCHDEV, no such device available\n" +
		noderr + "-SYSMAN-E-CREATEDISK, " + dev("DUA5") + " is not a tape drive - omit /CREATE\n" +
		"Containers on node " + node + "\n\n" +
		fmt.Sprintf("%-20s %-24s %-12s %s\n", "Device", "Container", "Volume", "Status") +
		row("MUA0", "blank.tap", "not mounted, static") +
		row("MUA1", "locked.tap", "not mounted, write-locked, static") +
		row("MUA2", "made.tap", "not mounted, static") +
		"%SYSMAN-I-NOCONTAINERS, no containers are attached\n"

	if got != want {
		t.Errorf("session:\n%s\nwant:\n%s", got, want)
	}

	info, err := os.Stat(made)
	if err != nil || info.Size() != 0 {
		t.Fatalf("/CREATE's reel: %v, %v; want an empty file", info, err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("/CREATE's reel has mode %v, want 0600", info.Mode().Perm())
	}

	for _, path := range []string{made + "4", filepath.Join(dir, "new.dsk")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("a refused attach made %s: %v", path, err)
		}
	}
}

// TestContainerReelCapacity: CONTAINER ATTACH/CAPACITY=m gives a reel m
// million bytes before its end-of-tape marker, 0 none; without it a reel
// has a TU81's; a value that isn't a capacity is IVCAPACITY
// (docs/planning/PHASE-198 - magtape driver.md, Decision 6).
func TestContainerReelCapacity(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	node := nodeName(s)
	dir := t.TempDir()

	reels := map[string]string{}
	for _, d := range []string{"MUA0", "MUA1", "MUA2"} {
		reels[d] = filepath.Join(dir, d+".tap")
	}

	got := withoutOPCOM(session(t, s,
		fmt.Sprintf(`CONTAINER ATTACH MUA0: "%s" /CREATE/CAPACITY=1`, reels["MUA0"]),
		fmt.Sprintf(`CONTAINER ATTACH MUA1: "%s" /CREATE/CAPACITY=0`, reels["MUA1"]),
		fmt.Sprintf(`CONTAINER ATTACH MUA2: "%s" /CREATE`, reels["MUA2"]),
		fmt.Sprintf(`CONTAINER ATTACH MUA3: "%s" /CREATE/CAPACITY=2000000`, filepath.Join(dir, "MUA3.tap")),
		"EXIT"))

	want := "%SYSMAN-I-NODERR, error returned from node " + node + "\n" +
		"-SYSMAN-E-IVCAPACITY, 2000000 is not a capacity in millions of bytes\n"
	if got != want {
		t.Errorf("session:\n%s\nwant:\n%s", got, want)
	}

	for d, capacity := range map[string]int64{"MUA0": 1_000_000, "MUA1": 0, "MUA2": rms.DefaultTapeCapacity} {
		tape, ok := s.Console.Mounts.Tape(d)
		if !ok {
			t.Errorf("%s holds no reel", d)

			continue
		}

		if tape.Capacity() != capacity {
			t.Errorf("%s's reel has a capacity of %d, want %d", d, tape.Capacity(), capacity)
		}
	}
}

// TestContainerKinds refuses a container in the wrong kind of drive: a
// reel VMS wrote (testdata/tp197) in a disk drive is ISTAPE, by SYSMAN
// and by MOUNT/CONTAINER, and a disk's container in a tape drive is
// ISDISK, each with what its contents showed. Neither is left attached.
func TestContainerKinds(t *testing.T) {
	t.Parallel()

	s, one, _ := containerSystem(t)
	node := nodeName(s)
	reel := filepath.Join(t.TempDir(), "saveset.tap")

	data, err := os.ReadFile("../../testdata/tp197/vax/saveset.tap")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(reel, data, 0o600); err != nil {
		t.Fatal(err)
	}

	got := withoutOPCOM(session(t, s,
		fmt.Sprintf(`CONTAINER ATTACH DUA2 "%s"`, reel),
		fmt.Sprintf(`CONTAINER ATTACH MUA0 "%s"`, one),
		"CONTAINER SHOW",
		"EXIT"))

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	want := noderr + `-SYSMAN-E-ISTAPE, container "` + reel + `" is a tape reel, not a disk` + "\n" +
		"-GOVAX-I-REASON, it holds records and tape marks in the SIMH tape image format\n" +
		noderr + `-SYSMAN-E-ISDISK, container "` + one + `" is a disk, not a tape reel` + "\n" +
		"-GOVAX-I-REASON, it holds the home block of a Files-11 volume\n"

	// DUA0, the system volume's drive, is the only one CONTAINER SHOW
	// lists.
	if !strings.HasPrefix(got, want) || strings.Contains(got, "DUA2") || strings.Contains(got, "MUA0") {
		t.Errorf("session:\n%s\nwant it to begin:\n%s", got, want)
	}

	got = s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA3:`, reel))
	want = `%MOUNT-F-ISTAPE, container "` + reel + `" is a tape reel, not a disk` + "\n" +
		"-GOVAX-I-REASON, it holds records and tape marks in the SIMH tape image format\n"

	if got != want {
		t.Errorf("MOUNT/CONTAINER of a reel:\n%s\nwant:\n%s", got, want)
	}

	if _, ok := s.Console.Mounts.AttachmentOf("DUA3"); ok {
		t.Error("MOUNT/CONTAINER left the reel in DUA3")
	}
}

// TestContainerClass holds attaches to containers.json's "class": a
// blank reel the list calls a disk is refused by a tape drive, and a
// container of zeros the list calls a tape by a disk drive, though
// neither one's contents say what it is; a listed tape goes in a tape
// drive. A container attached by its path, as the command line's
// --attach does, keeps the class of the list's entry for the same file.
func TestContainerClass(t *testing.T) {
	t.Parallel()

	s, _, _ := containerSystem(t)
	node := nodeName(s)
	root := s.Console.HostRoot

	for name, size := range map[string]int{"blank.tap": 0, "zeros.dsk": 400 * 512, "reel.tap": 0} {
		if err := os.WriteFile(filepath.Join(root, name), make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	text := `{"Blank": {"path": "blank.tap", "class": "Disk"},
		"Zeros": {"path": "zeros.dsk", "class": "TAPE"},
		"Reel": {"path": "reel.tap", "class": "tape"}}`
	if err := os.WriteFile(filepath.Join(root, "containers.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	got := withoutOPCOM(session(t, s,
		"CONTAINER ATTACH MUA0 BLANK",
		"CONTAINER ATTACH DUA2 ZEROS",
		"CONTAINER ATTACH MUA1 REEL",
		"EXIT"))

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	want := noderr + "-SYSMAN-E-ISDISK, container Blank is a disk, not a tape reel\n" +
		"-GOVAX-I-REASON, the container list gives its class as disk\n" +
		noderr + "-SYSMAN-E-ISTAPE, container Zeros is a tape reel, not a disk\n" +
		"-GOVAX-I-REASON, the container list gives its class as tape\n"

	if got != want {
		t.Errorf("session:\n%s\nwant:\n%s", got, want)
	}

	if _, ok := s.Console.Mounts.Tape("MUA1"); !ok {
		t.Error("the listed tape isn't in MUA1")
	}

	blank := filepath.Join(root, "blank.tap")
	err := s.Console.Commands().AttachStanding("MUA2", blank, true, false)

	want = `MOUNT-F-ISDISK, container "` + blank + `" is a disk, not a tape reel` + "\n" +
		"-GOVAX-I-REASON, the container list gives its class as disk"
	if err == nil || err.Error() != want {
		t.Errorf("--attach of the list's disk to a tape drive = %v, want:\n%s", err, want)
	}
}
