package main

// The command line's --vault (docs/planning/PHASE-204 - tape vault.md,
// Decision 1): the vault's directory for this run, or "none" for no
// vault, either way winning over vax.vault.path. dclcmd's
// ReadVaultConfig applies them.
var (
	vaultPath  string
	vaultGiven bool
)
