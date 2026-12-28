// Package hostowner tells which host account owns a host file.
//
// govax's host files hold what its users trust it with, and a file's
// mode says only what accounts other than its owner may do. A file or a
// directory that belongs to another account is that account's to change
// whatever its mode, so the checks of govax's files ask for the owner
// too (docs/SECURITY.md, finding S6-6): a multiuser system's check at
// its start (cmd/govax's hostmodes.go) and a printer's queue directory
// before a file is written there (internal/hostprint).
//
// macOS and Linux tell a file's owner as a user id. Windows has no user
// ids, and there [Of] reports that the owner isn't known, which every
// caller takes as nothing to report.
//
// A leaf: it imports nothing of govax.
package hostowner
