// Package vault manages the vault, a host directory that holds the tape reels
// and disks of each VMS user.
//
// # Purpose of the vault
//
// On a VMS system, a program that needs a tape asks for it by its volume
// label. VMS sends a request to the operator, a person who finds the reel on a
// shelf and loads it into a drive. In govax the reels are host files, and an
// automated operator can answer such a request. The vault is the shelf that
// the operator looks on. It is enabled with the --vault option or the
// vax.vault.* configuration keys.
//
// This package is the shelf only. It finds, lists, counts, and deletes the
// files, and it reads which file a reel starts with. Other files do the rest:
//
//   - internal/corevms/vault.go is the operator, which watches for requests
//     and replies to them, and vaultneed.go decides what a request needs;
//   - internal/dclcmd/vault.go loads a container into a drive or creates one;
//   - internal/dclcmd/vaultcmd.go is the VAULT command.
//
// # Layout
//
// The vault has one subdirectory for each VMS user. Each container in it is
// named for its volume label:
//
//	VAULT/SYSTEM/VBG035.TAP    a reel, in the SIMH tape image format
//	VAULT/SMITH/WORK01.DSK     a disk, an ODS-2 container
//
// # Name rules
//
// The username and the label come from the VAX side, where any user can choose
// them, and they become parts of a host path. The rules below ensure that no
// name can reach a file outside the subdirectory of its user:
//
//   - A name may contain only the letters A to Z, the digits, "_", "$", and
//     "-" ([ValidUser], [ValidLabel]). It is always written in upper case.
//   - A label with any other character is not in the vault. ANSI tape labels
//     may contain "/", ":", and "*". A person must load such a reel.
//   - The username and the label are never joined into one name, because
//     either may contain "_" and the result would be ambiguous.
//   - Delete removes regular files only, and refuses a symbolic link.
//
// Every path must be built by the methods of [Vault], which apply these rules.
// FuzzPath and TestPathStaysInside check that a path stays inside.
//
// # First file of a reel
//
// [FirstFile] (reel.go) reads the labels at the start of a reel and returns
// the label of the volume and the name of its first file. VAULT SHOW lists that
// name beside each reel. The operator uses it when BACKUP continues a save set
// on another reel: a reel that starts with a different save set is refused, so
// that BACKUP does not overwrite it.
//
// # Imports and further reading
//
// The package imports only internal/tapeimage and internal/ansilabel from
// govax, and TestLeaf enforces this.
//
// For more, see docs/USING-TAPES.md, Appendix E of docs/SECURITY.md, and
// docs/planning/PHASE-204 - tape vault.md.
package vault
