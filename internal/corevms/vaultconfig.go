package corevms

import "time"

// VaultConfig is the vault's configuration (docs/planning/PHASE-204 -
// tape vault.md, Decisions 1, 6, 8, and 13): where its directory is, and
// how its operator behaves. cmd/govax makes it from the command line's
// --vault and the vax.vault.* keys (dclcmd's ReadVaultConfig), and the
// machine gives it to each System it makes (System.VaultConfig).
type VaultConfig struct {
	// Dir is the vault's directory, an absolute host path; "" is no
	// vault.
	Dir string

	// Create says the vault creates a reel that a write asks for and the
	// vault doesn't have (vax.vault.create's "write"); false is "never".
	Create bool

	// Delay is how long the vault waits, on the system's clock, before
	// it acts on a request (vax.vault.delay).
	Delay time.Duration

	// Limit is the most reels and disks each user may have in the vault
	// (vax.vault.limit); 0 is no limit.
	Limit int

	// AbortAlways says the vault aborts every request it can't serve
	// (vax.vault.fallback's "abort"); false ("operator") leaves such a
	// request to a person at an operator terminal, when there is one.
	AbortAlways bool

	// Capacity is a reel's capacity when the vault creates one, as
	// rms.AttachOptions takes it (vax.vault.capacity); 0 is the default,
	// vax.tape.capacity's.
	Capacity int64
}

// On reports whether c is a vault: it has a directory.
func (c VaultConfig) On() bool { return c.Dir != "" }
