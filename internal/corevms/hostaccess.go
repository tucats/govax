package corevms

import "github.com/tucats/govax/internal/hfs"

// Host file access (docs/planning/PHASE-97 - host file access.md).
//
// govax can reach the files of the computer it runs on, the host: a name
// with a "/" in it, a bare name when the default directory is on the
// host, a name with govax's /HOST qualifier, a program's EXE$OPEN, and a
// few more. VMS has no such thing, so no VMS rule says who may. A site
// that wants to keep unprivileged users and their programs inside the
// emulated system turns on the configuration key vax.sysprv.host: then
// only a process whose current privileges include SYSPRV may use a host
// file. With the key off, the default, every process may, as before,
// and the gate isn't even asked, so SET DEBUG PRIVILEGES shows nothing.
//
// Every such access asks one rule, ruleHostFile, through HostAllowed.
// RMS reaches it through the hook UseSession sets on each process's
// session (rms.Session.HostAccess), which rms.Session.Locate asks before
// it places a name on the host.

// HostSYSPRVSetting is the configuration key that makes host files need
// SYSPRV. The machine reads it into System.HostRequiresSYSPRV.
const HostSYSPRVSetting = "vax.sysprv.host"

// HostAllowed is the gate for a host file: 0 if the process may use one
// now, SS$_NOPRIV if not. With System.HostRequiresSYSPRV off it is
// always 0, and nothing is traced. The privileges are the process's
// current ones, read at the moment of the access, from the caller's
// mode (DCL's commands from supervisor mode, a program's from its own;
// no mode is exempt, so the mode shows only in the trace).
func (env *Environment) HostAllowed() uint32 {
	if env.System == nil || !env.HostRequiresSYSPRV {
		return 0
	}

	return env.requirePrivilege(ruleHostFile)
}

// HostCommandAllowed is HostAllowed for one of DCL's own commands that
// reach the host without a file name RMS places (SPAWN/HOST, and MOUNT
// and INITIALIZE/CONTAINER of a container file): the same rule, asked
// from supervisor mode, DCL's, as CommandPrivilege asks it ("HOST_FILE").
// With the key off it is 0, and nothing is traced.
func (env *Environment) HostCommandAllowed() uint32 {
	if env.System == nil || !env.HostRequiresSYSPRV {
		return 0
	}

	return env.CommandPrivilege("HOST_FILE")
}

// FConfigSYSPRVSetting is the configuration key that makes F$CONFIG need
// SYSPRV. The machine reads it into System.FConfigRequiresSYSPRV.
const FConfigSYSPRVSetting = "vax.sysprv.fconfig"

// ConfigAllowed is the gate for F$CONFIG, govax's lexical function that
// reads its configuration: 0 if the process may call it now, SS$_NOPRIV
// if not. With System.FConfigRequiresSYSPRV off (the default) it is
// always 0, and nothing is traced; on, the process's current privileges
// must include SYSPRV, asked from supervisor mode, DCL's.
func (env *Environment) ConfigAllowed() uint32 {
	if env.System == nil || !env.FConfigRequiresSYSPRV {
		return 0
	}

	return env.CommandPrivilege("F$CONFIG")
}

// HostOpeners is the system's table of host file openers, which arbitrates
// programs' opens of host files (EXE$OPEN, HFSRTL's HFS$OPEN) and the
// commands' (RMS's host reads and writes, DCL's OPEN, LIBRARY's hold) by
// RMS's sharing rule, as Mounts does a volume's (internal/hfs's
// sharing.go): the mount table's, which every process's session shares,
// or the system's own when it has none.
func (s *System) HostOpeners() *hfs.Openers {
	if s.Mounts != nil {
		return s.Mounts.HostOpeners()
	}

	return &s.hostOpeners
}

// HostContext is the host file layer's context for env's process: the
// system's table of host file openers, the process's privilege gate
// (HostAllowed), and RMS's reader for govax's own files by a bare name.
func (env *Environment) HostContext() *hfs.Context {
	c := &hfs.Context{MayUse: func() bool { return env.HostAllowed() == 0 }}

	if env.System != nil {
		c.Openers = env.System.HostOpeners()
	}

	if env.Session != nil {
		c.Fallback = env.Session.HostFallback
	}

	return c
}
