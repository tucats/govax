package hfs

import "github.com/tucats/govax/internal/hostpath"

// Context is what a caller supplies for host file operations: the
// system's table of openers, its process's privilege gate, and a reader
// for govax's own files found by a bare name. Each process makes its own
// (it is cheap); every one of them shares the system's Openers.
type Context struct {
	// Openers is the system's table of host file openers, nil for none
	// (no sharing is arbitrated).
	Openers *Openers

	// MayUse is the process's privilege gate (vax.sysprv.host: SYSPRV,
	// when the key is on or the system is multiuser), asked at each open
	// and each operation by name. Nil allows everything.
	MayUse func() bool

	// Fallback finds one of govax's own files by a bare name not found on
	// the host (RMS's Session.HostFallback: the -path directories, then
	// the embedded files), for ModeRead only. Nil finds nothing.
	Fallback func(name string) ([]byte, error)
}

// use is path as the host names it, for op: a leading "~" replaced by
// that home directory, as a shell would (internal/hostpath's rules, by
// host), so that every host file govax reaches by a name a person wrote,
// whichever way the name came, is the file that person meant. It is
// RMS$_PRV when the context's process may not use the host now, and
// RMS$_DNF when the home directory can't be found.
func (c *Context) use(op, path string) (string, error) {
	if c != nil && c.MayUse != nil && !c.MayUse() {
		return "", fail(op, path, StatusPRV)
	}

	expanded, err := hostpath.Expand(path)
	if err != nil {
		return "", &Error{Op: op, Path: path, Status: StatusDNF, Err: err}
	}

	return expanded, nil
}

// openers is the context's table, nil for none.
func (c *Context) openers() *Openers {
	if c == nil {
		return nil
	}

	return c.Openers
}
