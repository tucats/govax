package hfs

import (
	"errors"
	"syscall"
)

// errnoStatuses are the host's error numbers that mean an RMS condition
// (or HFS's), beyond the portable ones hostStatus tests (missing,
// permission, existing). A host whose syscall package lacks a number has
// it as an invented value no error carries, which matches nothing.
//
//   - A read-only file system is RMS$_WLK, "device currently write
//     locked".
//   - A full disk, or a quota reached, is RMS$_FUL, "device full" (VMS's
//     quota has its own SS$_EXDISKQUOTA, but RMS reports the extension it
//     couldn't make; unconfirmed which a host quota is closer to).
//   - A directory where a file was meant is HFS$_ISDIR; a file where a
//     directory was meant (a path through a file) is RMS$_DNF.
//   - A directory that isn't empty is SS$_DIRNOTEMPTY.
//   - A name too long for the host is RMS$_FNM, "error in file name".
//   - A rename to another file system is RMS$_DEV, "inappropriate device
//     type for operation".
var errnoStatuses = []struct {
	errno  syscall.Errno
	status *uint32
}{
	{syscall.EROFS, &StatusWLK},
	{syscall.ENOSPC, &StatusFUL},
	{syscall.EDQUOT, &StatusFUL},
	{syscall.EISDIR, &StatusIsDir},
	{syscall.ENOTDIR, &StatusDNF},
	{syscall.ENOTEMPTY, &StatusDirNotEmpty},
	{syscall.EEXIST, &StatusFEX},
	{syscall.ENAMETOOLONG, &StatusFNM},
	{syscall.EXDEV, &StatusDEV},
}

// errnoStatus is the condition err's host error number means, if
// errnoStatuses has it.
func errnoStatus(err error) (uint32, bool) {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return 0, false
	}

	for _, e := range errnoStatuses {
		if errno == e.errno {
			return *e.status, true
		}
	}

	return 0, false
}
