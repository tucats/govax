package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"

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

