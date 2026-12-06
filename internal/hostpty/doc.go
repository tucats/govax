// Package hostpty runs a host program on a pseudo-terminal of the host's
// own (docs/planning/PHASE-147 - SSH.md, Decision 10).
//
// A pseudo-terminal is a pair of files the host's kernel joins: a program
// started with the slave as its controlling terminal sees a terminal,
// with its modes, its size, and its signals (Ctrl/C is SIGINT), and
// whoever holds the master reads what the program writes and types what
// it reads. govax uses one to run a full-screen editor for a user who is
// not at the host's terminal, logged in over SSH: the user's keys are
// typed at the master, and what the editor writes is read from it and
// sent back to the user.
//
// Open opens a pair; Start starts a program on a new pair, in a session
// of its own, the slave its controlling terminal, at a size. Both work on
// macOS and Linux without cgo, through the kernel's ioctls. Elsewhere
// (Windows, whose pseudo-console is another mechanism) Supported is
// false and both return ErrUnsupported.
//
// The package is a leaf: it knows nothing of govax.
package hostpty
