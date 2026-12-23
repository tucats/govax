package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/tapehost"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vault"
)

// The vault (docs/planning/PHASE-204 - tape vault.md).

// runUntilWait runs s until a process waits silently for a volume, and
// returns the wait.
func runUntilWait(t *testing.T, s *multitest.System, lines ...*multitest.Line) *corevms.VolumeWait {
	t.Helper()

	sys := s.C.RTL.System

	if err := s.RunUntil(func() bool { return len(sys.VolumeWaits()) > 0 }); err != nil {
		var all []string
		for _, l := range lines {
			all = append(all, l.Transcript())
		}

		t.Fatalf("%v: no wait for a volume\n%s", err, strings.Join(all, "\n-----\n"))
	}

	return sys.VolumeWaits()[0]
}

// TestVaultNeeds204: what each request for a volume needs (Decision 4),
// with no vault: BACKUP's save to an empty tape drive waits silently for
// its first reel, the wait saying the label, the save set, and that it
// may be a new reel; a restore's wait says it reads; MOUNT's says its
// label alone. Given up, each fails as it would have without waiting. A
// disk's assisted mount says its need with its request.
func TestVaultNeeds204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := assistSystem(t)
	openDrives(t, s, "MUA1")
	s.WriteFile("DUA1:[ALICE]X.TXT", "the file BACKUP saves")

	sys := s.C.RTL.System

	steps := []struct {
		command string
		want    corevms.VaultNeed
		after   string
	}{
		{
			"BACKUP X.TXT MUA1:W52F01.BCK/REWIND",
			corevms.VaultNeed{Kind: corevms.VaultMount, Device: "MUA1", Label: "W52F01", Write: true, Create: true, SaveSet: "W52F01.BCK", Volume: 1},
			"medium is offline",
		},
		{
			"BACKUP MUA1:W52F01.BCK/SAVE_SET/LIST",
			corevms.VaultNeed{Kind: corevms.VaultMount, Device: "MUA1", Label: "W52F01", SaveSet: "W52F01.BCK", Volume: 1},
			"medium is offline",
		},
		{
			"MOUNT MUA1: VBG035",
			corevms.VaultNeed{Kind: corevms.VaultMount, Device: "MUA1", Label: "VBG035"},
			"medium is offline",
		},
	}

	for _, step := range steps {
		before := strings.Count(a.Transcript(), step.after)

		a.Type(step.command)
		w := runUntilWait(t, s, a)

		if got := w.Need(); got != step.want {
			t.Errorf("%s: the need is %+v, want %+v", step.command, got, step.want)
		}

		if w.User() != "ALICE" {
			t.Errorf("%s: the wait's user is %q", step.command, w.User())
		}

		// Nothing was asked of the operators.
		for _, r := range sys.OutstandingRequests() {
			t.Errorf("%s: a request: %v", step.command, r.Lines)
		}

		w.GiveUp()

		if err := s.RunUntil(func() bool { return strings.Count(a.Transcript(), step.after) > before }); err != nil {
			t.Fatalf("%s: %v\n%s", step.command, err, a.Transcript())
		}

		if waits := sys.VolumeWaits(); len(waits) != 0 {
			t.Errorf("%s: %d waits left", step.command, len(waits))
		}
	}

	// A disk's assisted mount asks the operators, its need beside the
	// request.
	a.Type("MOUNT DUA3: SCR191")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)

	requests := sys.OutstandingRequests()
	if len(requests) != 1 || requests[0].Need == nil {
		t.Fatalf("the requests: %+v", requests)
	}

	want := corevms.VaultNeed{Kind: corevms.VaultMount, Device: "DUA3", Disk: true, Label: "SCR191"}
	if got := *requests[0].Need; got != want || requests[0].User != "ALICE" {
		t.Errorf("the disk's need is %+v from %s, want %+v", got, requests[0].User, want)
	}

	c.Type("REPLY/ABORT=" + lastRequest(c.Transcript()))
	runUntil(t, s, "OPRABORT", a, c)
}

// vaultReel builds user's reel labeled label in the vault at dir, as
// INITIALIZE would make it, and returns its path.
func vaultReel(t *testing.T, dir, user, label string) string {
	t.Helper()

	path, err := vault.New(dir).Path(user, label, vault.Reel)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := vault.New(dir).Prepare(user); err != nil {
		t.Fatal(err)
	}

	r, err := tapehost.Build(path, label, false)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	return path
}

// vaultSystem is a system with a vault (no delay) holding ALICE's reel
// VBG035, ALICE and CAROL logged in, CAROL an operator for TAPES (when
// oper), and MUA1: open to the world.
func vaultSystem(t *testing.T, cfg corevms.VaultConfig, oper bool) (s *multitest.System, a, c *multitest.Line, dir string) {
	t.Helper()

	dir = filepath.Join(t.TempDir(), "vault")
	cfg.Dir = dir

	s = multitest.New(t, multitest.Options{System: true, Homes: true, Vault: cfg,
		Accounts: []corevms.UserAccount{alice, operAccount(t)}})
	openDrives(t, s, "MUA1")

	vaultReel(t, dir, "ALICE", "VBG035")

	var err error

	if a, err = s.Login("ALICE"); err != nil {
		t.Fatal(err)
	}

	if c, err = s.Login("CAROL"); err != nil {
		t.Fatal(err)
	}

	if oper {
		c.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/ENABLE=TAPES")
	}

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	return s, a, c, dir
}

// TestVaultMount204: MOUNT of a tape on an empty drive waits silently,
// and the vault loads ALICE's reel of the label: the mount is made, and
// the operators are told in a message from the vault. DISMOUNT unloads
// the reel, which goes back to the vault, and a second MOUNT loads it
// again. Another user's reel isn't ALICE's.
func TestVaultMount204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, dir := vaultSystem(t, corevms.VaultConfig{Create: true}, true)

	a.Type("MOUNT MUA1: VBG035")
	runUntil(t, s, "%MOUNT-I-MOUNTED, VBG035 mounted on _GOVAX$MUA1:", a, c)
	runUntil(t, s, "VAULT loaded reel VBG035 of user ALICE in _GOVAX$MUA1:", c, a)

	if !strings.Contains(c.Transcript(), "Message from user VAULT on GOVAX\nVAULT loaded reel VBG035 of user ALICE in _GOVAX$MUA1:") {
		t.Errorf("CAROL: no message from the vault:\n%s", c.Transcript())
	}

	if att, ok := s.C.RTL.Mounts.AttachmentOf("MUA1"); !ok || !att.Vault {
		t.Errorf("MUA1's attachment: %+v, %v", att, ok)
	}

	a.Type("DISMOUNT MUA1:")
	runUntil(t, s, "$ DISMOUNT MUA1:\n$ ", a)

	if _, loaded := s.C.RTL.Mounts.Tape("MUA1"); loaded {
		t.Error("the reel is still in MUA1: after DISMOUNT")
	}

	a.Type("MOUNT MUA1: VBG035")
	runUntil(t, s, "VAULT loaded reel VBG035 of user ALICE in _GOVAX$MUA1:\n", c, a)
	runUntil(t, s, "$ MOUNT MUA1: VBG035\n%MOUNT-I-MOUNTED, VBG035 mounted on _GOVAX$MUA1:\n$ ", a)

	a.Type("DISMOUNT MUA1:")
	runUntil(t, s, "VBG035 mounted on _GOVAX$MUA1:\n$ DISMOUNT MUA1:\n$ ", a)

	// CAROL's reel of the same label is no help to ALICE.
	vaultReel(t, dir, "CAROL", "CAROL1")
	c.Type("REPLY/DISABLE=TAPES")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MUA1: CAROL1")
	runUntil(t, s, "%MOUNT-F-MEDOFL", a, c)
}

// TestVaultFallback204: a reel the vault doesn't have, with CAROL an
// operator for TAPES, is left to her, with the vault's message; she
// loads it herself. With no operator logged in, the vault gives the
// silent wait up, and the mount fails as it would have without waiting,
// MEDOFL. vax.vault.fallback "abort" gives the wait up even with CAROL
// there.
func TestVaultFallback204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, dir := vaultSystem(t, corevms.VaultConfig{Create: true}, true)

	a.Type("MOUNT MUA1: NOSUCH")
	runUntil(t, s, "VAULT has no reel NOSUCH for user ALICE", c, a)

	if waits := s.C.RTL.System.VolumeWaits(); len(waits) != 1 {
		t.Fatalf("the mount isn't waiting: %d waits\n%s", len(waits), a.Transcript())
	}

	// CAROL loads a reel labeled NOSUCH herself.
	reel := vaultReel(t, t.TempDir(), "X", "NOSUCH")
	if _, err := s.C.RTL.Mounts.Attach("MUA1", rms.AttachOptions{Name: reel, Path: reel, Kind: rms.AttachStanding, Tape: true}); err != nil {
		t.Fatal(err)
	}
	runUntil(t, s, "%MOUNT-I-MOUNTED, NOSUCH mounted on _GOVAX$MUA1:", a, c)

	a.Type("DISMOUNT MUA1:")
	c.Type("REPLY/DISABLE=TAPES")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	a.Type("MOUNT MUA1: NOSUCH")
	runUntil(t, s, "%MOUNT-F-MEDOFL, medium is offline", a, c)

	_ = dir

	// "abort": given up with CAROL enabled too.
	s2, a2, c2, _ := vaultSystem(t, corevms.VaultConfig{AbortAlways: true}, true)

	a2.Type("MOUNT MUA1: NOSUCH")
	runUntil(t, s2, "%MOUNT-F-MEDOFL, medium is offline", a2, c2)

	if !strings.Contains(c2.Transcript(), "VAULT has no reel NOSUCH for user ALICE") {
		t.Errorf("CAROL wasn't told:\n%s", c2.Transcript())
	}
}

// vaultLines are n lines of 100 characters, about n hundred bytes of a
// file, each line its own number.
func vaultLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("%08d %s", i, strings.Repeat("x", 91))
	}

	return lines
}

// runUntilPrompt types command at l and runs s until l's transcript
// ends at the DCL prompt after command's output, which it returns.
func runUntilPrompt(t *testing.T, s *multitest.System, l *multitest.Line, command string) string {
	t.Helper()

	l.Type(command)

	err := s.RunUntil(func() bool {
		text := l.Transcript()
		at := strings.LastIndex(text, "$ "+command+"\n")

		return at >= 0 && strings.HasSuffix(text, "\n$ ") && len(text) > at+len(command)+3
	})
	if err != nil {
		t.Fatalf("%v: waiting for %s to end\n%s", err, command, l.Transcript())
	}

	text := l.Transcript()

	return text[strings.LastIndex(text, "$ "+command+"\n"):]
}

// TestVaultBackup204: BACKUP through the vault with no operator, as a
// batch job's would be. A save to a label the vault hasn't creates the
// reel, initialized with it; a save that runs past the end of the reel
// gets its next volumes created too, each asked for by BACKUP's request
// and answered by the vault with the label; a listing reads the save set
// back across its reels, each loaded in turn. The reels are in ALICE's
// directory of the vault.
func TestVaultBackup204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, dir := vaultSystem(t, corevms.VaultConfig{Create: true, Capacity: 1_000_000, Limit: 10}, false)
	s.WriteFile("DUA1:[ALICE]X.TXT", "the file BACKUP saves")
	s.WriteFile("DUA1:[ALICE]BIG.DAT", vaultLines(22000)...)

	got := runUntilPrompt(t, s, a, "BACKUP X.TXT MUA1:W52F01.BCK/REWIND/LABEL=W52F01")
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, W52F01 mounted on _GOVAX$MUA1:") || strings.Contains(got, "-F-") {
		t.Errorf("the first save:\n%s", got)
	}

	if info, err := vault.FirstFile(filepath.Join(dir, "ALICE", "W52F01.TAP")); err != nil || info.Volume != "W52F01" || info.FirstFile != "W52F01.BCK" {
		t.Errorf("the reel W52F01: %+v, %v", info, err)
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")

	// Across three reels of a million bytes.
	got = runUntilPrompt(t, s, a, "BACKUP BIG.DAT MUA1:W52G01.BCK/REWIND/LABEL=W52G01")

	for _, want := range []string{
		"%MOUNT-I-MOUNTED, W52G01 mounted on _GOVAX$MUA1:",
		"%BACKUP-I-RESUME, resuming operation on volume 2",
		"%MOUNT-I-OPRQST, Please mount volume W52G02 in device _GOVAX$MUA1:",
		"%BACKUP-I-OPREPLY, operator reply is \"W52G02\"",
		"%MOUNT-I-MOUNTED, W52G02 mounted on _GOVAX$MUA1:",
		"%BACKUP-I-RESUME, resuming operation on volume 3",
		"%MOUNT-I-MOUNTED, W52G03 mounted on _GOVAX$MUA1:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the save across reels: no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "-F-") || strings.Contains(got, "Enter \"YES\"") {
		t.Errorf("the save across reels:\n%s", got)
	}

	entries, err := vault.New(dir).List("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	var labels []string
	for _, e := range entries {
		labels = append(labels, e.Label)
	}

	if want := "VBG035 W52F01 W52G01 W52G02 W52G03"; strings.Join(labels, " ") != want {
		t.Errorf("ALICE's reels: %v, want %s", labels, want)
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")

	got = runUntilPrompt(t, s, a, "BACKUP MUA1:W52G01.BCK/SAVE_SET/LIST")
	if !strings.Contains(got, "BIG.DAT;1") || strings.Contains(got, "-F-") || strings.Contains(got, "-E-") {
		t.Errorf("the listing across reels:\n%s", got)
	}

	if !strings.Contains(got, "W52G03") && !strings.Contains(got, "volume 3") {
		t.Errorf("the listing didn't reach the third reel:\n%s", got)
	}

	// And restored from them, the file as it was.
	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")
	runUntilPrompt(t, s, a, "CREATE/DIRECTORY [.R]")

	got = runUntilPrompt(t, s, a, "BACKUP MUA1:W52G01.BCK/SAVE_SET [.R]")
	if strings.Contains(got, "-F-") || strings.Contains(got, "-E-") {
		t.Errorf("the restore across reels:\n%s", got)
	}

	if got := runUntilPrompt(t, s, a, "DIFFERENCES BIG.DAT [.R]BIG.DAT"); !strings.Contains(got, "Number of difference sections found: 0") {
		t.Errorf("the restored file differs:\n%s", got)
	}

	if strings.Contains(c.Transcript(), "VAULT") {
		t.Errorf("CAROL, not an operator, heard from the vault:\n%s", c.Transcript())
	}
}

// TestVaultBackupGuards204: the collision guard refuses a reel that
// holds another save set as a save set's next volume, and with no
// operator the request is aborted, BACKUP ending with ABORT as at a
// person's REPLY/ABORT, the vault's text the reply it shows; the limit
// keeps the vault from creating a reel past it.
func TestVaultBackupGuards204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, _, dir := vaultSystem(t, corevms.VaultConfig{Create: true, Capacity: 1_000_000, Limit: 3}, false)
	s.WriteFile("DUA1:[ALICE]X.TXT", "the file BACKUP saves")
	s.WriteFile("DUA1:[ALICE]BIG.DAT", vaultLines(15000)...)

	// December 2's daily, on its own reel.
	runUntilPrompt(t, s, a, "BACKUP X.TXT MUA1:DY1202.BCK/REWIND/LABEL=DY1202")
	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")

	// December 22's runs onto a second reel, DY1202 by BACKUP's rule.
	got := runUntilPrompt(t, s, a, "BACKUP BIG.DAT MUA1:DY1222.BCK/REWIND/LABEL=DY1222")

	for _, want := range []string{
		"%MOUNT-I-OPRQST, Please mount volume DY1202 in device _GOVAX$MUA1:",
		"%BACKUP-I-OPREPLY, operator reply is \"VAULT reel DY1202 of user ALICE holds save",
		"%BACKUP-F-ABORT, operator requested abort",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the guarded save: no %q:\n%s", want, got)
		}
	}

	if info, err := vault.FirstFile(filepath.Join(dir, "ALICE", "DY1202.TAP")); err != nil || info.FirstFile != "DY1202.BCK" {
		t.Errorf("December 2's reel was written: %+v, %v", info, err)
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")

	// ALICE has VBG035, DY1202, DY1222: at the limit of 3.
	got = runUntilPrompt(t, s, a, "BACKUP X.TXT MUA1:W52F01.BCK/REWIND/LABEL=W52F01")
	if !strings.Contains(got, "MEDOFL") {
		t.Errorf("a save past the limit:\n%s", got)
	}

	if _, found, _ := vault.New(dir).Find("ALICE", "W52F01", vault.Reel); found {
		t.Error("a reel past the limit was created")
	}
}

// TestVaultVolumeSet204: RMS's volume sets through the vault, with no
// operator. A file copied past the end of RMS201, the set mounted as
// RMS201,RMS202, gets the next volume from the vault, which creates
// RMS202 blank and answers as REPLY/BLANK_TAPE does; a copy back goes
// to RMS201 again (a REMOUNT, answered with its label) and on to
// RMS202. The user sees none of it, as with a person at OPA0:; CAROL,
// an operator, sees each request and the vault's answer to it.
func TestVaultVolumeSet204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, dir := vaultSystem(t, corevms.VaultConfig{Create: true, Capacity: 1_000_000, Limit: 10}, true)
	vaultReel(t, dir, "ALICE", "RMS201")
	s.WriteFile("DUA1:[ALICE]BIG.DAT", vaultLines(15000)...)

	got := runUntilPrompt(t, s, a, "MOUNT MUA1: RMS201,RMS202")
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, RMS201 mounted on _GOVAX$MUA1:") {
		t.Fatalf("the set's mount:\n%s", got)
	}

	if got := runUntilPrompt(t, s, a, "COPY BIG.DAT MUA1:BIG.DAT"); strings.Contains(got, "%COPY-") {
		t.Errorf("the copy to the set:\n%s", got)
	}

	if info, err := vault.FirstFile(filepath.Join(dir, "ALICE", "RMS202.TAP")); err != nil || info.Volume != "RMS202" || info.FirstFile != "BIG.DAT" {
		t.Errorf("the reel RMS202: %+v, %v", info, err)
	}

	runUntilPrompt(t, s, a, "CREATE/DIRECTORY [.R]")

	if got := runUntilPrompt(t, s, a, "COPY MUA1:BIG.DAT [.R]BIG.DAT"); strings.Contains(got, "%COPY-") {
		t.Errorf("the copy from the set:\n%s", got)
	}

	if got := runUntilPrompt(t, s, a, "DIFFERENCES BIG.DAT [.R]BIG.DAT"); !strings.Contains(got, "Number of difference sections found: 0") {
		t.Errorf("the file read back differs:\n%s", got)
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")

	log := c.Transcript()
	for _, want := range []string{
		"MOUNT relative volume 2 (RMS202) on _GOVAX$MUA1:",
		"VAULT created reel RMS202 for user ALICE in _GOVAX$MUA1:",
		"REMOUNT relative volume 1 (RMS201) on _GOVAX$MUA1:",
		"VAULT loaded reel RMS201 of user ALICE in _GOVAX$MUA1:",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("CAROL, an operator: no %q:\n%s", want, log)
		}
	}

	// A set mounted with one label: the volume written past its end is
	// RMS302 by BACKUP's rule, and read back by the same rule.
	vaultReel(t, dir, "ALICE", "RMS301")
	runUntilPrompt(t, s, a, "MOUNT MUA1: RMS301")

	if got := runUntilPrompt(t, s, a, "COPY BIG.DAT MUA1:BIG.DAT"); strings.Contains(got, "%COPY-") {
		t.Errorf("the copy to RMS301:\n%s", got)
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")
	runUntilPrompt(t, s, a, "MOUNT MUA1: RMS301")

	if got := runUntilPrompt(t, s, a, "COPY MUA1:BIG.DAT [.R]BIG3.DAT"); strings.Contains(got, "%COPY-") {
		t.Errorf("the copy from RMS301:\n%s", got)
	}

	if got := runUntilPrompt(t, s, a, "DIFFERENCES BIG.DAT [.R]BIG3.DAT"); !strings.Contains(got, "Number of difference sections found: 0") {
		t.Errorf("the file read back from RMS301 differs:\n%s", got)
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")

	if !strings.Contains(c.Transcript(), "VAULT loaded reel RMS302 of user ALICE in _GOVAX$MUA1:") {
		t.Errorf("CAROL: RMS302 wasn't loaded:\n%s", c.Transcript())
	}

	// A wrong reel under the label guessed, RMS402 of no set: the vault
	// loads it once, and when it is refused the request made again is
	// CAROL's, who loads the right reel and replies with its label.
	vaultReel(t, dir, "ALICE", "RMS401")
	runUntilPrompt(t, s, a, "MOUNT MUA1: RMS401")

	if got := runUntilPrompt(t, s, a, "COPY BIG.DAT MUA1:BIG.DAT"); strings.Contains(got, "%COPY-") {
		t.Errorf("the copy to RMS401:\n%s", got)
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")

	right := filepath.Join(t.TempDir(), "RMS402.TAP")
	if err := os.Rename(filepath.Join(dir, "ALICE", "RMS402.TAP"), right); err != nil {
		t.Fatal(err)
	}

	vaultReel(t, dir, "ALICE", "RMS402")
	runUntilPrompt(t, s, a, "MOUNT MUA1: RMS401")

	before := strings.Count(c.Transcript(), "VAULT loaded reel RMS402")
	requests := strings.Count(c.Transcript(), "MOUNT new relative volume 2 ()")

	a.Type("COPY MUA1:BIG.DAT [.R]BIG4.DAT")
	runUntil(t, s, "RMS402 not on _GOVAX$MUA1:", c, a)

	if err := s.RunUntil(func() bool {
		return strings.Count(c.Transcript(), "MOUNT new relative volume 2 ()") >= requests+2
	}); err != nil {
		t.Fatalf("%v: no second request\n%s", err, c.Transcript())
	}

	if _, err := s.C.RTL.Mounts.Attach("MUA1", rms.AttachOptions{Name: right, Path: right, Kind: rms.AttachStanding, Tape: true}); err != nil {
		t.Fatal(err)
	}

	c.Type("REPLY/TO=" + lastRequest(c.Transcript()) + ` "RMS402"`)
	runUntil(t, s, "$ COPY MUA1:BIG.DAT [.R]BIG4.DAT\n$ ", a, c)

	if got := runUntilPrompt(t, s, a, "DIFFERENCES BIG.DAT [.R]BIG4.DAT"); !strings.Contains(got, "Number of difference sections found: 0") {
		t.Errorf("the file read back from RMS401 differs:\n%s", got)
	}

	if n := strings.Count(c.Transcript(), "VAULT loaded reel RMS402") - before; n != 1 {
		t.Errorf("the vault loaded RMS402 %d times:\n%s", n, c.Transcript())
	}

	runUntilPrompt(t, s, a, "DISMOUNT MUA1:")
}

// TestVaultCommand204: VAULT SHOW/USER of someone else and SHOW/ALL need
// OPER; a user's own needs nothing; VAULT CREATE makes a reel in the
// user's own subdirectory.
func TestVaultCommand204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, dir := vaultSystem(t, corevms.VaultConfig{}, false)

	if got := runUntilPrompt(t, s, a, "VAULT SHOW/USER=ALICE"); !strings.Contains(got, "VBG035       Reel ") {
		t.Errorf("ALICE's VAULT SHOW/USER=ALICE:\n%s", got)
	}

	for _, command := range []string{"VAULT SHOW/USER=CAROL", "VAULT SHOW/ALL"} {
		if got := runUntilPrompt(t, s, a, command); !strings.Contains(got, "%SYSTEM-F-NOPRIV") {
			t.Errorf("ALICE's %s:\n%s", command, got)
		}
	}

	if got := runUntilPrompt(t, s, c, "VAULT CREATE CAROL1"); strings.Contains(got, "%") {
		t.Errorf("CAROL's VAULT CREATE CAROL1:\n%s", got)
	}

	if _, found, _ := vault.New(dir).Find("CAROL", "CAROL1", vault.Reel); !found {
		t.Error("CAROL1 isn't in CAROL's subdirectory")
	}

	runUntilPrompt(t, s, c, "SET PROCESS/PRIVILEGE=OPER")

	got := runUntilPrompt(t, s, c, "VAULT SHOW/ALL")
	if !strings.Contains(got, "Vault of user ALICE\n") || !strings.Contains(got, "Vault of user CAROL\n") {
		t.Errorf("CAROL's VAULT SHOW/ALL:\n%s", got)
	}
}

// TestVaultDisk204: a disk in the vault answers MOUNT's assisted mount
// on an empty disk drive, as a reel answers one on a tape drive. The
// vault never creates a disk: a label it hasn't is refused, and with no
// operator the request is aborted.
func TestVaultDisk204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, _, dir := vaultSystem(t, corevms.VaultConfig{Create: true}, false)
	openDrives(t, s, "DUA3")

	path, err := vault.New(dir).Path("ALICE", "SCR191", vault.Disk)
	if err != nil {
		t.Fatal(err)
	}

	if err := damage.BuildSample(path, "SCR191"); err != nil {
		t.Fatal(err)
	}

	got := runUntilPrompt(t, s, a, "MOUNT DUA3: SCR191")
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, SCR191 mounted on _GOVAX$DUA3:") {
		t.Fatalf("MOUNT DUA3: SCR191:\n%s", got)
	}

	if att, ok := s.C.RTL.Mounts.AttachmentOf("DUA3"); !ok || !att.Vault {
		t.Errorf("DUA3's attachment: %+v, %v", att, ok)
	}

	// DISMOUNT unloads it, and it goes back to the vault; a MOUNT loads
	// it again.
	runUntilPrompt(t, s, a, "DISMOUNT DUA3:")

	if att, ok := s.C.RTL.Mounts.AttachmentOf("DUA3"); ok {
		t.Errorf("after DISMOUNT, DUA3 holds %+v", att)
	}

	got = runUntilPrompt(t, s, a, "MOUNT DUA3: SCR191")
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, SCR191 mounted on _GOVAX$DUA3:") {
		t.Errorf("the second MOUNT DUA3: SCR191:\n%s", got)
	}

	runUntilPrompt(t, s, a, "DISMOUNT DUA3:")

	got = runUntilPrompt(t, s, a, "MOUNT DUA3: NODISK")
	for _, want := range []string{
		"%MOUNT-I-OPREPLY, VAULT has no disk NODISK for user ALICE",
		"was aborted by operator _GOVAX$VAULT:",
		"%MOUNT-F-OPRABORT, mount aborted by operator",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("MOUNT DUA3: NODISK: no %q:\n%s", want, got)
		}
	}

	if _, found, _ := vault.New(dir).Find("ALICE", "NODISK", vault.Disk); found {
		t.Error("the vault created a disk")
	}

	if got := runUntilPrompt(t, s, a, "VAULT SHOW SCR191"); !strings.Contains(got, "SCR191       Disk ") || !strings.Contains(got, "  -\n") {
		t.Errorf("VAULT SHOW SCR191:\n%s", got)
	}
}

// TestVaultDriveProtection204: the vault serves only requests the
// requester may make. A drive whose protection gives ALICE nothing
// (MUA2:, VMS's default for a tape drive) refuses her MOUNT before any
// request, so the vault loads nothing there.
func TestVaultDriveProtection204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, _, _ := vaultSystem(t, corevms.VaultConfig{Create: true}, false)

	got := runUntilPrompt(t, s, a, "MOUNT MUA2: VBG035")
	if !strings.Contains(got, "NOPRIV") {
		t.Errorf("MOUNT MUA2: VBG035:\n%s", got)
	}

	if _, ok := s.C.RTL.Mounts.AttachmentOf("MUA2"); ok {
		t.Error("the vault loaded a reel in MUA2:")
	}

	got = runUntilPrompt(t, s, a, "BACKUP NL: MUA2:NEW001.BCK/SAVE_SET/LABEL=NEW001")
	if _, ok := s.C.RTL.Mounts.AttachmentOf("MUA2"); ok {
		t.Errorf("the vault loaded a reel in MUA2: for BACKUP:\n%s", got)
	}
}

// TestVaultSharedDrive204 (SECURITY.md's S4-2): ALICE's and CAROL's
// MOUNTs of their own reels wait on the same empty drive. ALICE is
// suspended once hers waits, so the reel the vault loads for her sits in
// the drive unused. The vault holds it for her: CAROL's MOUNT doesn't
// wake for it (it would fail on ALICE's label), and CAROL's request,
// due meanwhile, is put off rather than taking ALICE's reel out.
// Resumed, ALICE mounts it, and CAROL's MOUNT fails, the drive in use.
// With the drive free, CAROL's next MOUNT is served. A hold runs out:
// with ALICE suspended past the hold's time (here 5 seconds, a minute by
// default), CAROL's request is
// served, and ALICE's MOUNT, resumed, fails rather than mounting
// CAROL's reel.
func TestVaultSharedDrive204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	const hold = 5 * time.Second

	s, a, c, dir := vaultSystem(t, corevms.VaultConfig{Delay: time.Second, Hold: hold}, false)
	vaultReel(t, dir, "CAROL", "CAROL1")
	sys := s.C.RTL.System

	// A second login of ALICE's, whose WAIT is a moment on the clock
	// between CAROL's request and the hold running out.
	x, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	holds := func(label string) bool {
		att, ok := s.C.RTL.Mounts.AttachmentOf("MUA1")

		return ok && strings.Contains(att.Path, label)
	}

	// loadSuspended has ALICE's MOUNT wait, suspends her, has CAROL's
	// MOUNT wait too, and runs until the vault has loaded ALICE's reel;
	// it returns when.
	loadSuspended := func() time.Time {
		t.Helper()

		a.Type("MOUNT MUA1: VBG035")
		runUntilWait(t, s, a)

		if out := s.Dispatch(fmt.Sprintf("SET PROCESS/SUSPEND/IDENTIFICATION=%08X", a.Env.Process.PID)); out != "" {
			t.Fatalf("SET PROCESS/SUSPEND: %s", out)
		}

		c.Type("MOUNT MUA1: CAROL1")

		if err := s.RunUntil(func() bool { return len(sys.VolumeWaits()) == 2 }); err != nil {
			t.Fatalf("%v: CAROL's MOUNT isn't waiting\n%s", err, c.Transcript())
		}

		if err := s.RunUntil(func() bool { return holds("VBG035") }); err != nil {
			t.Fatalf("%v: the vault didn't load VBG035, or took it out again\n%s\n-----\n%s", err, a.Transcript(), c.Transcript())
		}

		return sys.Now()
	}

	resume := func() {
		t.Helper()

		if out := s.Dispatch(fmt.Sprintf("SET PROCESS/RESUME/IDENTIFICATION=%08X", a.Env.Process.PID)); out != "" {
			t.Fatalf("SET PROCESS/RESUME: %s", out)
		}
	}

	loadSuspended()
	runUntilPrompt(t, s, x, "WAIT 00:00:02")

	if !holds("VBG035") {
		t.Fatalf("CAROL's request took ALICE's reel out of the drive:\n%s", c.Transcript())
	}

	if out := c.Transcript(); strings.Contains(out, "%MOUNT-") {
		t.Fatalf("CAROL's MOUNT woke for ALICE's reel:\n%s", out)
	}

	resume()
	runUntil(t, s, "%MOUNT-I-MOUNTED, VBG035 mounted on _GOVAX$MUA1:", a, c)
	runUntil(t, s, "%MOUNT-F-", c, a)

	a.Type("DISMOUNT MUA1:")
	runUntil(t, s, "$ DISMOUNT MUA1:\n$ ", a)

	c.Type("MOUNT MUA1: CAROL1")
	runUntil(t, s, "%MOUNT-I-MOUNTED, CAROL1 mounted on _GOVAX$MUA1:", c, a)

	c.Type("DISMOUNT MUA1:")
	runUntil(t, s, "CAROL1 mounted on _GOVAX$MUA1:\n$ DISMOUNT MUA1:\n$ ", c)

	// The hold runs out.
	loaded := loadSuspended()

	runUntil(t, s, "%MOUNT-I-MOUNTED, CAROL1 mounted on _GOVAX$MUA1:\n$ DISMOUNT MUA1:\n$ MOUNT MUA1: CAROL1\n%MOUNT-I-MOUNTED, CAROL1", c, a)

	// loaded was read a moment after the load.
	if held := sys.Now().Sub(loaded); held < hold-time.Second {
		t.Errorf("CAROL's request was served %v after ALICE's reel was loaded, within the hold", held)
	}

	resume()
	runUntil(t, s, "%MOUNT-F-", a, c)

	if strings.Count(a.Transcript(), "%MOUNT-I-MOUNTED") != 1 {
		t.Errorf("ALICE's MOUNT mounted another reel:\n%s", a.Transcript())
	}
}
