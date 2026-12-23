package dclcmd

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

func TestParseVaultValues(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		text       string
		create, ok bool
	}{{"write", true, true}, {" NEVER ", false, true}, {"always", false, false}, {"", false, false}} {
		if create, ok := ParseVaultCreate(c.text); create != c.create || ok != c.ok {
			t.Errorf("ParseVaultCreate(%q) = %v, %v", c.text, create, ok)
		}
	}

	for _, c := range []struct {
		text string
		want time.Duration
		ok   bool
	}{{"1", time.Second, true}, {"0.5", 500 * time.Millisecond, true}, {"0", 0, true}, {"60", time.Minute, true},
		{"61", 0, false}, {"-1", 0, false}, {"NaN", 0, false}, {"soon", 0, false}} {
		if d, ok := ParseVaultDelay(c.text); d != c.want || ok != c.ok {
			t.Errorf("ParseVaultDelay(%q) = %v, %v", c.text, d, ok)
		}
	}

	for _, c := range []struct {
		text string
		want int
		ok   bool
	}{{"100", 100, true}, {"0", 0, true}, {"-3", 0, false}, {"many", 0, false}} {
		if n, ok := ParseVaultLimit(c.text); n != c.want || ok != c.ok {
			t.Errorf("ParseVaultLimit(%q) = %v, %v", c.text, n, ok)
		}
	}

	for _, c := range []struct {
		text string
		want int64
		ok   bool
	}{{"1", 1_000_000, true}, {"190", 190_000_000, true}, {"0", 0, false}, {"-1", 0, false}, {"big", 0, false}} {
		if n, ok := ParseVaultCapacity(c.text); n != c.want || ok != c.ok {
			t.Errorf("ParseVaultCapacity(%q) = %v, %v", c.text, n, ok)
		}
	}

	for _, path := range []string{"", "  ", "none", "NONE", " None "} {
		if !VaultPathOff(path) {
			t.Errorf("VaultPathOff(%q) is false", path)
		}
	}
}

// TestReadVaultConfigDefaults: a vault named on the command line, with
// no keys set, has Decision 13's defaults, its path taken from the root.
func TestReadVaultConfigDefaults(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for _, key := range VaultKeys() {
		_ = settings.Delete(key)
	}

	root := t.TempDir()

	cfg, err := ReadVaultConfig("vault", true, root)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Dir != filepath.Join(root, "vault") || !cfg.Create || cfg.Delay != time.Second || cfg.Limit != DefaultVaultLimit || cfg.Capacity != 0 || cfg.AbortAlways {
		t.Errorf("defaults: %+v", cfg)
	}

	if cfg, err := ReadVaultConfig("", false, root); err != nil || cfg.On() {
		t.Errorf("no --vault and no key: %+v, %v", cfg, err)
	}
}

// TestReadVaultConfigKeys: the keys are read, the command line wins over
// vax.vault.path ("none" turning the vault off), and a value that isn't
// valid is an error.
func TestReadVaultConfigKeys(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	root := t.TempDir()
	abs := filepath.Join(t.TempDir(), "elsewhere")

	settings.Set(VaultPathSetting, abs)
	settings.Set(VaultCreateSetting, "never")
	settings.Set(VaultDelaySetting, "0")
	settings.Set(VaultLimitSetting, "7")
	settings.Set(VaultCapacitySetting, "2")
	settings.Set(VaultFallbackSetting, "abort")

	cfg, err := ReadVaultConfig("", false, root)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Dir != abs || cfg.Create || cfg.Delay != 0 || cfg.Limit != 7 || cfg.Capacity != 2_000_000 || !cfg.AbortAlways {
		t.Errorf("the keys: %+v", cfg)
	}

	if cfg, err := ReadVaultConfig("none", true, root); err != nil || cfg.On() {
		t.Errorf("--vault none: %+v, %v", cfg, err)
	}

	if cfg, err := ReadVaultConfig("mine", true, root); err != nil || cfg.Dir != filepath.Join(root, "mine") {
		t.Errorf("--vault mine: %+v, %v", cfg, err)
	}

	settings.Set(VaultLimitSetting, "lots")

	if _, err := ReadVaultConfig("", false, root); err == nil {
		t.Error("a limit that isn't a number was taken")
	}
}

// TestVaultReelCapacity: a vault's reel always has an end (S4-1): its
// own capacity, else vax.tape.capacity's, else a TU81's when
// vax.tape.capacity gives none.
func TestVaultReelCapacity(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	_ = settings.Delete(TapeCapacitySetting)

	if got := VaultReelCapacity(2_000_000); got != 2_000_000 {
		t.Errorf("configured: %d", got)
	}

	if got := VaultReelCapacity(0); got != rms.DefaultTapeCapacity {
		t.Errorf("unset, vax.tape.capacity unset: %d", got)
	}

	settings.Set(TapeCapacitySetting, "5")

	if got := VaultReelCapacity(0); got != 5_000_000 {
		t.Errorf("unset, vax.tape.capacity 5: %d", got)
	}

	settings.Set(TapeCapacitySetting, "0")

	if got := VaultReelCapacity(0); got != rms.DefaultTapeCapacity {
		t.Errorf("unset, vax.tape.capacity 0 (no end): %d", got)
	}
}
