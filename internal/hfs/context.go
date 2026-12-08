package hfs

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

// allowed is nil when the context's process may use the host now, and
// RMS$_PRV for op on path when it may not.
func (c *Context) allowed(op, path string) error {
	if c == nil || c.MayUse == nil || c.MayUse() {
		return nil
	}

	return fail(op, path, StatusPRV)
}

// openers is the context's table, nil for none.
func (c *Context) openers() *Openers {
	if c == nil {
		return nil
	}

	return c.Openers
}
