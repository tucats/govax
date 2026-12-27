package dclcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/tapehost"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vault"
)

// The vault in single-user govax (docs/planning/PHASE-204 - tape
// vault.md): the console's own MOUNT, which no operator could answer
// while the console waits, is served by the vault.

// vaultConsole is a single-user system with a vault at a new directory
// (no delay), and the directory.
func vaultConsole(t *testing.T, cfg corevms.VaultConfig) (*consoletest.System, string) {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	cfg.Dir = filepath.Join(t.TempDir(), "vault")
	s.Console.Commands().RTL.System.VaultConfig = cfg

	return s, cfg.Dir
}

// buildVaultReel makes user's reel labeled label in the vault at dir.
func buildVaultReel(t *testing.T, dir, user, label string) string {
	t.Helper()

	v := vault.New(dir)
	if _, err := v.Prepare(user); err != nil {
		t.Fatal(err)
	}

	path, err := v.Path(user, label, vault.Reel)
	if err != nil {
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

// TestVaultConsoleMount: the console's MOUNT of a reel in the vault
// waits and is served; one the vault hasn't is given up at once, as
// with no vault, MEDOFL (the console is the requester's own terminal,
// so no person could answer).
func TestVaultConsoleMount(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, dir := vaultConsole(t, corevms.VaultConfig{Create: true, Delay: time.Second})
	buildVaultReel(t, dir, "SYSTEM", "VBG035")

	if got := s.Run("MOUNT MUA0: VBG035"); !strings.Contains(got, "%MOUNT-I-MOUNTED, VBG035 mounted on _GOVAX$MUA0:") {
		t.Errorf("MOUNT MUA0: VBG035:\n%s", got)
	}

	s.Quietly("DISMOUNT MUA0:")

	if got := s.Run("MOUNT MUA0: NOSUCH"); !strings.Contains(got, "MEDOFL") {
		t.Errorf("MOUNT MUA0: NOSUCH:\n%s", got)
	}
}

// TestVaultCommand: VAULT CREATE makes and initializes a reel, which
// MOUNT then mounts through the vault; VAULT SHOW lists the reels, the
// drive one is in, a reel's first file; VAULT DELETE leaves one in a
// drive and deletes one that isn't; the limit; names the vault can't
// hold; and a system with no vault.
func TestVaultCommand(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, dir := vaultConsole(t, corevms.VaultConfig{Limit: 3})

	if got := s.Run("VAULT SHOW"); !strings.Contains(got, "%GOVAX-I-VAULTNONE, user SYSTEM has nothing in the vault") {
		t.Errorf("VAULT SHOW, empty:\n%s", got)
	}

	if got := s.Run("VAULT CREATE DAY01/LOG"); !strings.Contains(got, "%GOVAX-S-VAULTCREATED, reel DAY01 created in the vault for user SYSTEM") {
		t.Errorf("VAULT CREATE DAY01/LOG:\n%s", got)
	}

	if info, err := vault.FirstFile(filepath.Join(dir, "SYSTEM", "DAY01.TAP")); err != nil || !info.Labeled || info.Volume != "DAY01" {
		t.Errorf("DAY01: %+v, %v", info, err)
	}

	if got := s.Run("VAULT CREATE day01"); !strings.Contains(got, "%GOVAX-E-VAULTEXISTS, reel DAY01 of user SYSTEM is already in the vault") {
		t.Errorf("VAULT CREATE day01 again:\n%s", got)
	}

	if got := s.Run("VAULT CREATE TOOLONG"); !strings.Contains(got, "%GOVAX-E-VAULTNAME, the vault cannot hold the label TOOLONG") {
		t.Errorf("VAULT CREATE TOOLONG:\n%s", got)
	}

	// Written by a user, as a procedure would: mounted from the vault.
	if got := s.Run("MOUNT MUA0: DAY01"); !strings.Contains(got, "%MOUNT-I-MOUNTED, DAY01 mounted on _GOVAX$MUA0:") {
		t.Fatalf("MOUNT MUA0: DAY01:\n%s", got)
	}

	s.Quietly("CREATE/DIRECTORY DUA0:[V204]")
	s.WriteText("[V204]X.TXT", "a line")
	s.Quietly("COPY DUA0:[V204]X.TXT MUA0:X.TXT")

	got := s.Run("VAULT SHOW")
	for _, want := range []string{
		"Vault of user SYSTEM\n\nLabel        Kind        Bytes  Last written       First file\n",
		"DAY01        Reel ",
		"  X.TXT  in _GOVAX$MUA0:\n",
		"\nTotal of 1 reel or disk, ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("VAULT SHOW: no %q:\n%s", want, got)
		}
	}

	if got := s.Run("VAULT DELETE DAY01"); !strings.Contains(got, "%GOVAX-E-VAULTLOADED, DAY01 of user SYSTEM is in drive _GOVAX$MUA0:") {
		t.Errorf("VAULT DELETE of a loaded reel:\n%s", got)
	}

	s.Run("DISMOUNT MUA0:")
	s.Quietly("VAULT CREATE DAY02", "VAULT CREATE DAY03")

	if got := s.Run("VAULT CREATE DAY04"); !strings.Contains(got, "%GOVAX-E-VAULTLIMIT, user SYSTEM has 3 reels and disks in the vault, its limit") {
		t.Errorf("VAULT CREATE past the limit:\n%s", got)
	}

	if got := s.Run("VAULT SHOW DAY02"); !strings.Contains(got, "DAY02        Reel ") || strings.Contains(got, "DAY01") || !strings.Contains(got, "(no files)") {
		t.Errorf("VAULT SHOW DAY02:\n%s", got)
	}

	if got := s.Run("VAULT DELETE DAY01/LOG"); !strings.Contains(got, "%GOVAX-S-VAULTDELETED, DAY01 deleted from the vault for user SYSTEM") {
		t.Errorf("VAULT DELETE DAY01/LOG:\n%s", got)
	}

	if got := s.Run("VAULT DELETE DAY01"); !strings.Contains(got, "%GOVAX-E-VAULTNOTFOUND, user SYSTEM has no reel or disk DAY01 in the vault") {
		t.Errorf("VAULT DELETE of no reel:\n%s", got)
	}

	if got := s.Run("VAULT SHOW/ALL"); !strings.Contains(got, "Total of 2 reels and disks, ") {
		t.Errorf("VAULT SHOW/ALL:\n%s", got)
	}

	s.Console.Commands().RTL.System.VaultConfig = corevms.VaultConfig{}

	if got := s.Run("VAULT SHOW"); !strings.Contains(got, "%GOVAX-E-NOVAULT, this system has no vault") {
		t.Errorf("VAULT SHOW with no vault:\n%s", got)
	}
}

// TestVaultBusy: a reel another govax session has is neither loaded nor
// deleted, and the user is told why (docs/planning/PHASE-207 - container
// locking.md, Decision 8).
func TestVaultBusy(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, dir := vaultConsole(t, corevms.VaultConfig{Create: true, Delay: time.Second})
	path := buildVaultReel(t, dir, "SYSTEM", "HELD01")

	lock, err := hostlock.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}

	if got := s.Run("VAULT DELETE HELD01"); !strings.Contains(got, "%GOVAX-E-VAULTBUSY, HELD01 of user SYSTEM is in use by another govax session") {
		t.Errorf("VAULT DELETE:\n%s", got)
	}

	if got := s.Run("MOUNT MUA0: HELD01"); strings.Contains(got, "%MOUNT-I-MOUNTED") {
		t.Errorf("MOUNT:\n%s", got)
	}

	if _, ok := s.Console.Mounts.AttachmentOf("MUA0"); ok {
		t.Error("the busy reel was loaded")
	}

	_ = lock.Close()

	if got := s.Run("VAULT DELETE HELD01"); strings.Contains(got, "%GOVAX-E") {
		t.Errorf("VAULT DELETE of a free reel:\n%s", got)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the reel is still there: %v", err)
	}
}
