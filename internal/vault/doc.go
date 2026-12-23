// Package vault is the vault's directory on the host: the reels and
// disks that govax's automated operator loads into drives when the VAX
// asks for them (docs/planning/PHASE-204 - tape vault.md).
//
// A vault is a host directory with one subdirectory for each VMS user,
// and in it that user's containers, each named for its volume label:
//
//	VAULT/SYSTEM/VBG035.TAP    a reel, a SIMH tape image
//	VAULT/SMITH/WORK01.DSK     a disk, an ODS-2 container
//
// The names are in upper case. A username or a label is used in a name
// only if it is made of the letters A to Z, the digits, "_", "$", and
// "-" (ValidUser, ValidLabel). The username and the label are never
// joined into one name, since either can contain "_", and a label with
// any other character (ANSI's labels allow "/", ":", "*", and more) is
// never the vault's: a person must load that reel. So a name the VAX
// gives can never reach outside the vault's directory.
//
// The package only finds, lists, counts, and deletes the files, and
// reads the first file a reel holds (FirstFile). Loading a reel into a
// drive, creating one, and answering the operator's request are the
// caller's (corevms's vault.go and dclcmd's vault.go). It imports no
// govax package but the two leaves that read a reel, tapeimage and
// ansilabel (TestLeaf).
package vault
