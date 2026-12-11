// Package sysman is SYSMAN, the System Management utility
// (docs/planning/PHASE-164 - disk quotas.md, Decision 6), and the old
// DISKQUOTA utility beside it (Decision 14): govax's own, in Go, as
// AUTHORIZE is (internal/authorize).
//
// # A note for a reader new to VMS
//
// A VMS disk volume may have disk quotas: a file, [000000]QUOTA.SYS, with
// an entry for each owner (a UIC, or a resource identifier) giving the
// blocks its files use, its permanent quota, and its overdraft. While the
// volume's quotas are on, the file system charges every file's blocks,
// and one block for its header, to the file's owner, and refuses what
// would take an owner past its limits. SYSMAN's DISKQUOTA commands
// manage the file: CREATE, ADD, MODIFY, REMOVE, SHOW, ENABLE, DISABLE,
// and REBUILD (which counts every owner's usage again from the volume's
// headers). Before VMS 7.1 the same commands were a utility of their own,
// DISKQUOTA.EXE, which VMS 7.1 still has.
//
// SYSMAN manages a "management environment", a set of nodes of a
// cluster to send its commands to. govax is one node, so the
// environment is always the local node. Its other command groups
// (LICENSE, PARAMETERS, STARTUP, ...) aren't here.
//
// # How it fits
//
// The quota file itself is ods2's, and the rules that charge owners are
// rms's (internal/rms's quota.go); this package calls rms's quota API
// (quotaentry.go), as IO$_ACPCONTROL's quota functions do, so SYSMAN and
// a VAX program can't disagree. The utility knows nothing of DCL: the
// process's DCL (internal/dclshell's sysman.go) gives it its credentials,
// its output, the lines it reads, and the process machinery DO, SPAWN,
// ATTACH, and @ need, as functions.
//
// Its words are VMS 7.1's, as the phase's probe showed them
// (testdata/dq164): messages SYSMAN's, SMI's, and DISKQ's
// (internal/vmsdef's sysmanmessages.go).
package sysman
