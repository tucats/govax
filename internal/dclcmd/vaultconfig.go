package dclcmd

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/hfs"
)

// The vault's configuration keys (docs/planning/PHASE-204 - tape
// vault.md, Decisions 1, 6, 8, and 13).
const (
	// VaultPathSetting is the vault's directory, a host path, relative
	// to the profile's root when it isn't absolute; unset, empty, or
	// "none" is no vault. The command line's --vault wins over it.
	VaultPathSetting = "vax.vault.path"

	// VaultCreateSetting is "write" (the default), the vault creating a
	// reel a write asks for that it doesn't have, or "never".
	VaultCreateSetting = "vax.vault.create"

	// VaultDelaySetting is how many seconds the vault waits before it
	// acts on a request, from 0 to MaxVaultDelay, a fraction allowed; 1
	// by default.
	VaultDelaySetting = "vax.vault.delay"

	// VaultLimitSetting is the most reels and disks each user may have
	// in the vault, 0 for no limit; DefaultVaultLimit by default.
	VaultLimitSetting = "vax.vault.limit"

	// VaultFallbackSetting is "operator" (the default), a request the
	// vault can't serve left to a person at an operator terminal when one
	// is there, or "abort", every such request aborted.
	VaultFallbackSetting = "vax.vault.fallback"

	// VaultCapacitySetting is the capacity of each reel the vault
	// creates or loads, in millions of bytes, from 1 (ParseVaultCapacity):
	// a vault's reel always has an end (docs/SECURITY.md, S4-1). By
	// default vax.tape.capacity's, or a TU81's when that gives none
	// (VaultReelCapacity).
	VaultCapacitySetting = "vax.vault.capacity"
)

// The vault's defaults and bounds.
const (
	// VaultNone is the path that names no vault.
	VaultNone = "none"

	// DefaultVaultDelay is vax.vault.delay's default.
	DefaultVaultDelay = time.Second

	// MaxVaultDelay is vax.vault.delay's largest, in seconds.
	MaxVaultDelay = 60

	// DefaultVaultLimit is vax.vault.limit's default.
	DefaultVaultLimit = 100

	// MaxVaultLimit is vax.vault.limit's largest.
	MaxVaultLimit = 1_000_000
)

// VaultKeys are the vault's configuration keys.
func VaultKeys() []string {
	return []string{VaultPathSetting, VaultCreateSetting, VaultDelaySetting, VaultLimitSetting, VaultFallbackSetting, VaultCapacitySetting}
}

// ParseVaultCreate reads vax.vault.create's value: true for "write",
// false for "never", in any case.
func ParseVaultCreate(text string) (create, ok bool) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "write":
		return true, true
	case "never":
		return false, true
	}

	return false, false
}

// ParseVaultFallback reads vax.vault.fallback's value: true for
// "abort", false for "operator", in any case.
func ParseVaultFallback(text string) (abort, ok bool) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "abort":
		return true, true
	case "operator":
		return false, true
	}

	return false, false
}

// ParseVaultDelay reads vax.vault.delay's value, a number of seconds
// from 0 to MaxVaultDelay ("0.5" allowed).
func ParseVaultDelay(text string) (time.Duration, bool) {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(seconds) || seconds < 0 || seconds > MaxVaultDelay {
		return 0, false
	}

	return time.Duration(seconds * float64(time.Second)), true
}

// ParseVaultCapacity reads vax.vault.capacity's value, a number of
// millions of bytes from 1 to MaxTapeCapacity: unlike vax.tape.capacity,
// it has no 0 for a reel with no end.
func ParseVaultCapacity(text string) (int64, bool) {
	n, ok := ParseTapeCapacity(text)
	if !ok || n <= 0 {
		return 0, false
	}

	return n, true
}

// VaultReelCapacity is the capacity of a reel the vault creates or
// loads, given vax.vault.capacity's (0 when unset): that, else
// vax.tape.capacity's, else a TU81's when vax.tape.capacity gives a
// reel no end, so that no reel of the vault can grow its host file
// without limit (docs/SECURITY.md, S4-1).
func VaultReelCapacity(configured int64) int64 {
	if configured > 0 {
		return configured
	}

	if t := defaultTapeCapacity(); t > 0 {
		return t
	}

	return rms.DefaultTapeCapacity
}

// ParseVaultLimit reads vax.vault.limit's value, a number from 0 to
// MaxVaultLimit.
func ParseVaultLimit(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 0 || n > MaxVaultLimit {
		return 0, false
	}

	return n, true
}

// VaultPathOff reports whether path names no vault: empty or "none".
func VaultPathOff(path string) bool {
	path = strings.TrimSpace(path)

	return path == "" || strings.EqualFold(path, VaultNone)
}

// ReadVaultConfig is the vault's configuration for a run: its directory
// from given, the command line's --vault, when set (given true), else
// from vax.vault.path, either taken from root when relative; and the
// other keys, each its default when unset. A value that isn't valid is
// an error, so that a vault doesn't run with settings the operator
// didn't mean.
func ReadVaultConfig(path string, given bool, root string) (corevms.VaultConfig, error) {
	if !given {
		path = settings.Get(VaultPathSetting)
	}

	if VaultPathOff(path) {
		return corevms.VaultConfig{}, nil
	}

	dir, err := hfs.FromRoot(root, strings.TrimSpace(path))
	if err != nil {
		return corevms.VaultConfig{}, fmt.Errorf("the vault's directory %q: %w", path, err)
	}

	cfg := corevms.VaultConfig{Dir: dir, Create: true, Delay: DefaultVaultDelay, Limit: DefaultVaultLimit}

	read := func(key string, parse func(string) bool) error {
		if !settings.Exists(key) {
			return nil
		}

		if value := settings.Get(key); !parse(value) {
			return fmt.Errorf("%s is %q, which isn't valid", key, value)
		}

		return nil
	}

	err = errors.Join(
		read(VaultCreateSetting, func(v string) (ok bool) { cfg.Create, ok = ParseVaultCreate(v); return ok }),
		read(VaultDelaySetting, func(v string) (ok bool) { cfg.Delay, ok = ParseVaultDelay(v); return ok }),
		read(VaultLimitSetting, func(v string) (ok bool) { cfg.Limit, ok = ParseVaultLimit(v); return ok }),
		read(VaultFallbackSetting, func(v string) (ok bool) { cfg.AbortAlways, ok = ParseVaultFallback(v); return ok }),
		read(VaultCapacitySetting, func(v string) (ok bool) { cfg.Capacity, ok = ParseVaultCapacity(v); return ok }),
	)

	if err != nil {
		return corevms.VaultConfig{}, err
	}

	return cfg, nil
}
