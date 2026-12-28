package hostprint

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/hostowner"
)

// HostFileName is the name of the host file that prints a VMS file: the
// queue's name (or, for a direct write, the device's), a hyphen, and the
// file's name and type, without its directory or version. A queue
// SYS$PRINT printing MYJOB.LOG makes "SYS_PRINT-MYJOB.LOG".
//
// Every character but a letter, a digit, "_", and "-" becomes "_": a
// VMS name's "$" (which a shell expands, and some file systems refuse),
// and anything else, so the name means nothing to the host's shell. typ
// may begin with its ".", or not; an empty type adds none.
func HostFileName(prefix, name, typ string) string {
	return hostFileName(prefix, name, typ, 1)
}

// hostFileName is HostFileName's name for the nth file of that name in
// the directory: the second "SYS_PRINT-MYJOB_2.LOG", and so on.
func hostFileName(prefix, name, typ string, n int) string {
	base := safe(prefix) + "-" + safe(name)
	if n > 1 {
		base += fmt.Sprintf("_%d", n)
	}

	if typ = safe(strings.TrimPrefix(typ, ".")); typ != "" {
		base += "." + typ
	}

	return base
}

// safe is s with each character a host file name shouldn't hold made "_".
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-':
			return r
		}

		return '_'
	}, s)
}

// ErrQueueOwner is a queue directory that belongs to another host
// account, where no file is put.
var ErrQueueOwner = errors.New("the queue directory belongs to another host account")

// checkQueueOwner refuses a queue directory that isn't govax's own
// account's. A printer with no queue key waits in a directory of a
// known name in the host's temporary directory, where any account may
// make that directory first. MkdirAll is content with a directory that
// is there, so the files that users print would go into one that
// another account owns and may rename or replace before the print
// command reads them (docs/SECURITY.md, finding S6-6). A host that
// doesn't tell who owns a file (Windows) is asked nothing.
func checkQueueOwner(dir string) error {
	user, known := hostowner.User()
	if !known {
		return nil
	}

	return queueOwnedBy(dir, user)
}

// queueOwnedBy is checkQueueOwner for a govax that runs as user.
func queueOwnedBy(dir string, user int) error {
	// Stat, not Lstat: an operator may name a link to the directory. The
	// question is whose the directory is that the files go into.
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("%s: the queue directory is not a directory", dir)
	}

	if _, other := hostowner.Other(info, user); other {
		return fmt.Errorf("%s: %w", dir, ErrQueueOwner)
	}

	return nil
}

// maxCopies bounds the search for a free name: far more files of one name
// than an operator would leave failed in a queue directory.
const maxCopies = 10000

// Create makes the host file that will print a VMS file, in the queue
// directory (made first, with its parents, readable only by govax's
// user, if it isn't there), named by HostFileName. If a file of that name
// is there already (an earlier print that failed), the new one is the
// first free of "_2", "_3", ... before the type. The file is new, open for
// writing, readable only by govax's user; Create returns it and its path.
func (p Printer) Create(prefix, name, typ string) (*os.File, string, error) {
	if err := os.MkdirAll(p.Directory, 0o700); err != nil {
		return nil, "", err
	}

	if err := checkQueueOwner(p.Directory); err != nil {
		return nil, "", err
	}

	for n := 1; n <= maxCopies; n++ {
		path := filepath.Join(p.Directory, hostFileName(prefix, name, typ, n))

		// O_EXCL makes the open fail if the file exists, so two prints
		// at once can't take the same name.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return f, path, nil
		}

		if !errors.Is(err, fs.ErrExist) {
			return nil, "", err
		}
	}

	return nil, "", fmt.Errorf("%s holds %d files named %s", p.Directory, maxCopies, HostFileName(prefix, name, typ))
}
