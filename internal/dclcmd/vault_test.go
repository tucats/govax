package dclcmd_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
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
