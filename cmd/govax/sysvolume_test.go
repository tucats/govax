package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/rms"
)

// TestMain starts every test in this package with no system volume
// (docs/planning/PHASE-87 - system volume.md): run would otherwise mount, and the
// first time make, the one in the user's own profile root, or one a
// profile's vax.default.system.file names. Nor does it find or make a
// profile root (docs/planning/PHASE-173 - profile roots.md): its root is
// a temporary directory (rootOverride). A test of the system volume
// sets systemOptions itself (withSystemVolume). Nor do they use the
// user's authorization file (docs/planning/PHASE-95 - authentication.md):
// each run of the package's tests has a temporary one.
func TestMain(m *testing.M) {
	systemOptions = systemFlags{file: "none"}

	dir, err := os.MkdirTemp("", "govax-uaf")
	if err != nil {
		panic(err)
	}

	authorizationFile = filepath.Join(dir, "sysuaf.json")
	queueFile = filepath.Join(dir, "qman.json")
	rootOverride = dir
	hostRoot = dir

	// Run as govax itself, for a test that needs govax in a process of
	// its own (asGovax).
	if args, ok := os.LookupEnv(asGovaxVariable); ok {
		var list []string
		if err := json.Unmarshal([]byte(args), &list); err != nil {
			panic(err)
		}

		os.Args = append([]string{"govax"}, list...)

		// The run's own configuration keys (withSettings), in memory
		// only: no profile is changed.
		if values, ok := os.LookupEnv(asGovaxSettingsVariable); ok {
			var keys map[string]string
			if err := json.Unmarshal([]byte(values), &keys); err != nil {
				panic(err)
			}

			for k, v := range keys {
				settings.SetDefault(k, v)
			}

			// A run given its authorization file uses it in place of
			// the temporary one (withAuthorization).
			if _, ok := keys["vax.authorization.file"]; ok {
				authorizationFile = ""
			}
		}

		// Its root is its home directory (asGovaxAt's), so that two runs
		// that share a home share their histories.
		rootOverride = os.Getenv("HOME")
		hostRoot = rootOverride

		main()
		_ = os.RemoveAll(dir)

		os.Exit(0)
	}

	status := m.Run()

	_ = os.RemoveAll(dir)

	os.Exit(status)
}

// withSystemVolume gives one test the system volume options flags, put
// back when it ends.
func withSystemVolume(t *testing.T, flags systemFlags) {
	t.Helper()

	saved := systemOptions
	systemOptions = flags

	t.Cleanup(func() { systemOptions = saved })
}

// TestRun_systemVolume runs govax with a system volume of its own, by
// the options, three times: the first start makes it (an RD54, the
// default, timed), a one-shot command reads it, and --system-initialize
// makes it again, keeping the old one.
func TestRun_systemVolume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sys", "govax-system.dsk")
	withSystemVolume(t, systemFlags{file: path})

	start := time.Now()

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, emptyStdin(), nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	t.Logf("first start, making an RD54 system volume: %v", time.Since(start))

	if want := "%MOUNT-I-CREATED, container " + path + " created as an RD54 volume labeled GOVAXSYS\n"; !strings.Contains(buf.String(), want) {
		t.Errorf("first start's output lacks %q:\n%s", want, buf.String())
	}

	// The device is named with the node's name, the host's here.
	if !onDevice("GOVAXSYS", "DUA0").MatchString(buf.String()) {
		t.Errorf("first start's output doesn't mount GOVAXSYS on DUA0:\n%s", buf.String())
	}

	// The session wrote nothing to the volume after making it, so it left
	// the refresh stamp, for the next start to skip the refresh.
	if _, err := os.Stat(path + ".refreshed"); err != nil {
		t.Errorf("no refresh stamp after the first start: %v", err)
	}

	// A one-shot command sees its files; the volume is mounted quietly.
	buf.Reset()

	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{"DIRECTORY DUA0:[SYSTEM.SYSLIB]"}); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	out := buf.String()
	for _, want := range []string{"FTNRTL.EXE;1", "FORSYSDEF.TLB;1"} {
		if !strings.Contains(out, want) {
			t.Errorf("DIRECTORY's output lacks %s:\n%s", want, out)
		}
	}

	if strings.Contains(out, "%MOUNT-") {
		t.Errorf("a one-shot command shows mount messages:\n%s", out)
	}

	// --system-refresh refreshes in full, and leaves the stamp again.
	withSystemVolume(t, systemFlags{file: path, refresh: true})
	buf.Reset()

	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{"SHOW TIME"}); err != nil {
		t.Fatalf("run --system-refresh: %v\n%s", err, buf.String())
	}

	if _, err := os.Stat(path + ".refreshed"); err != nil {
		t.Errorf("no refresh stamp after --system-refresh: %v", err)
	}

	// --system-initialize, and the device moved by --system-device.
	withSystemVolume(t, systemFlags{file: path, device: "DUB", initialize: true})
	buf.Reset()

	if err := run(nil, 0, 0, &buf, emptyStdin(), nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	if want := "%MOUNT-I-SYSINIT, system volume " + path + " initialized again, the old one kept as " + path + ".old\n"; !strings.Contains(buf.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, buf.String())
	}

	if !onDevice("GOVAXSYS", "DUB0").MatchString(buf.String()) {
		t.Errorf("not mounted on DUB0:\n%s", buf.String())
	}

	if _, err := os.Stat(path + ".old"); err != nil {
		t.Errorf("the old volume: %v", err)
	}
}

// TestRun_mountNextUnit checks --mount with a controller alone: the next
// unit after the system volume's.
func TestRun_mountNextUnit(t *testing.T) {
	dir := t.TempDir()
	withSystemVolume(t, systemFlags{file: filepath.Join(dir, "govax-system.dsk")})

	work := filepath.Join(dir, "work.dsk")

	if err := rms.InitializeContainer(work, 0, "WORK", 0, "RX50"); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer

	saved := mountRequests
	mountRequests = []mountRequest{{device: "DUA", path: work}}

	t.Cleanup(func() { mountRequests = saved })

	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{"SHOW DEVICES DUA1"}); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	if !strings.Contains(buf.String(), "WORK") {
		t.Errorf("DUA1 isn't the work volume:\n%s", buf.String())
	}
}

// TestRun_attach checks --attach, --attach-nowrite, and --mount's
// standing attachments (docs/planning/PHASE-191 - containers and
// devices.md, Decision 9): --attach puts a container in its drive and
// mounts nothing, so MOUNT by label finds it; --attach-nowrite's drive is
// write-locked; --mount's container stays in its drive after DISMOUNT/NOUNLOAD,
// which MOUNT by label mounts again. None is looked up in the root's
// containers.json, here a list that names nothing.
func TestRun_attach(t *testing.T) {
	dir := t.TempDir()
	withSystemVolume(t, systemFlags{file: filepath.Join(dir, "govax-system.dsk")})

	savedRoot, savedHost := rootOverride, hostRoot
	rootOverride, hostRoot = dir, dir

	t.Cleanup(func() { rootOverride, hostRoot = savedRoot, savedHost })

	if err := os.WriteFile(filepath.Join(dir, "containers.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	containers := map[string]string{}

	for _, label := range []string{"WORKA", "WORKB", "WORKC"} {
		path := filepath.Join(dir, strings.ToLower(label)+".dsk")
		if err := rms.InitializeContainer(path, 0, label, 0, "RX50"); err != nil {
			t.Fatal(err)
		}

		containers[label] = path
	}

	proc := filepath.Join(dir, "t12.com")
	lines := []string{
		"$ SET NOON",
		"$ SHOW DEVICES DUA2",
		"$ MOUNT/NOASSIST DUA2: WORKA",
		"$ MOUNT/NOASSIST DUA3: WORKB",
		"$ DISMOUNT/NOUNLOAD DUA1:",
		"$ MOUNT/NOASSIST DUA1: WORKC",
		"$ D = \"DUA1\"",
		"$ LOOP:",
		"$ WRITE SYS$OUTPUT \"#\", D, \" \", F$GETDVI(D,\"MNT\"), \" \", F$GETDVI(D,\"VOLNAM\"), \" \", F$GETDVI(D,\"SWL\")",
		"$ IF D .EQS. \"DUA3\" THEN EXIT",
		"$ D = \"DUA\" + F$STRING(F$INTEGER(F$EXTRACT(3,1,D)) + 1)",
		"$ GOTO LOOP",
	}

	if err := os.WriteFile(proc, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer

	saved := mountRequests
	mountRequests = []mountRequest{
		{device: "DUA1", path: containers["WORKC"], write: true},
		{device: "DUA2", path: containers["WORKA"], write: true, attachOnly: true},
		{device: "DUA3", path: containers["WORKB"], attachOnly: true},
	}

	t.Cleanup(func() { mountRequests = saved })

	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{`@"` + proc + `"`}); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	out := buf.String()

	if !regexp.MustCompile(`(?m)^[A-Z0-9_]+\$DUA2: +Online +0$`).MatchString(out) {
		t.Errorf("DUA2: isn't online:\n%s", out)
	}

	for _, want := range []string{
		"#DUA1 TRUE WORKC FALSE\n",
		"#DUA2 TRUE WORKA FALSE\n",
		"#DUA3 TRUE WORKB TRUE\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q:\n%s", want, out)
		}
	}
}

// onDevice matches MOUNT's MOUNTED message for label on device, its name
// the node's (the host's, in these tests) and the device's.
func onDevice(label, device string) *regexp.Regexp {
	return regexp.MustCompile(`%MOUNT-I-MOUNTED, ` + label + ` mounted on _[A-Z0-9_]+\$` + device + `:\n`)
}

// TestRun_attachTape checks --attach and --attach-create for tape drives
// (docs/planning/PHASE-197 - tapes plan and containers.md, Decisions 4
// and 6): their reels go in after STARTUP.COM has defined MUA0: to
// MUA3:, the one --attach-create names made, empty, since it doesn't
// exist; and a reel for a drive STARTUP.COM didn't define ends govax
// with NOSUCHDEV.
func TestRun_attachTape(t *testing.T) {
	dir := t.TempDir()
	withSystemVolume(t, systemFlags{file: filepath.Join(dir, "govax-system.dsk")})

	savedRoot, savedHost := rootOverride, hostRoot
	rootOverride, hostRoot = dir, dir

	t.Cleanup(func() { rootOverride, hostRoot = savedRoot, savedHost })

	blank := filepath.Join(dir, "blank.tap")
	if err := os.WriteFile(blank, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	made := filepath.Join(dir, "made.tap")

	saved := mountRequests
	t.Cleanup(func() { mountRequests = saved })

	mountRequests = []mountRequest{
		{device: "MUA0", path: blank, write: true, attachOnly: true},
		{device: "MUA3:", path: made, write: true, attachOnly: true, create: true},
		{device: "MUA1", path: filepath.Join(dir, "step_01.tap"), write: true, attachOnly: true, create: true, step: true},
	}

	var buf bytes.Buffer

	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{"MCR SYSMAN CONTAINER SHOW MU"}); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)^_[A-Z0-9_]+\$MUA0: +blank\.tap +\(none\) +not mounted, static$`),
		regexp.MustCompile(`(?m)^_[A-Z0-9_]+\$MUA3: +made\.tap +\(none\) +not mounted, static$`),
		regexp.MustCompile(`(?m)^_[A-Z0-9_]+\$MUA1: +step_01\.tap +\(none\) +not mounted, static, stepping$`),
	} {
		if !want.MatchString(buf.String()) {
			t.Errorf("no line matching %s:\n%s", want, buf.String())
		}
	}

	if info, err := os.Stat(made); err != nil || info.Size() != 0 {
		t.Errorf("--attach-create's reel: %v, %v; want an empty file", info, err)
	}

	mountRequests = []mountRequest{{device: "MUA4", path: blank, write: true, attachOnly: true}}
	buf.Reset()

	err := run(nil, 0, 0, &buf, emptyStdin(), []string{"SHOW DEVICE MU"})
	if err == nil || !strings.Contains(err.Error(), "NOSUCHDEV") {
		t.Errorf("--attach MUA4: run = %v, want NOSUCHDEV\n%s", err, buf.String())
	}

	// --attach-step of a disk drive is refused.
	mountRequests = []mountRequest{{device: "DUA2", path: blank, write: true, attachOnly: true, step: true}}
	buf.Reset()

	err = run(nil, 0, 0, &buf, emptyStdin(), []string{"SHOW DEVICE MU"})
	if err == nil || !strings.Contains(err.Error(), "STEPDISK") {
		t.Errorf("--attach-step DUA2: run = %v, want STEPDISK\n%s", err, buf.String())
	}
}
