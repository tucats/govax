package corevms

import (
	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/registers"
)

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
//
// A multiuser system open to users at SSH and web terminals has a second
// lock (docs/planning/PHASE-186 - host lockdown.md): with the key
// vax.multiuser.host false, the default, a process of a remote job
// (Environment.RemoteOrigin: a login at a remote terminal, or what one
// started) may not use the host at all, whatever its privileges, so a
// stolen login can't be used to look at the host's files. With the key
// true, a remote process is held to SYSPRV as a local one is.

// HostSYSPRVSetting is the configuration key that makes host files need
// SYSPRV. The machine reads it into System.HostRequiresSYSPRV.
const HostSYSPRVSetting = "vax.sysprv.host"

// MultiuserHostSetting is the configuration key that lets a remote job's
// processes use the host (with SYSPRV) when true. The machine reads it,
// negated, into System.HostLocked.
const MultiuserHostSetting = "vax.multiuser.host"

// HostAllowed is the gate for a host file: 0 if the process may use one
// now, SS$_NOPRIV if not. With System.HostRequiresSYSPRV off it is
// always 0, and nothing is traced. The privileges are the process's
// current ones, read at the moment of the access, from the caller's
// mode (DCL's commands from supervisor mode, a program's from its own;
// no mode is exempt, so the mode shows only in the trace). Before any of
// that, a remote job's process in a locked system is refused (hostLocked).
func (env *Environment) HostAllowed() uint32 {
	if env.hostLocked(env.callerMode()) {
		return ssNoPriv
	}

	if env.System == nil || !env.HostRequiresSYSPRV {
		return 0
	}

	return env.requirePrivilege(ruleHostFile)
}

// HostCommandAllowed is HostAllowed for one of DCL's own commands that
// reach the host without a file name RMS places (SPAWN/HOST, and MOUNT
// and INITIALIZE/CONTAINER of a container file): the same rule, asked
// from supervisor mode, DCL's, as CommandPrivilege asks it ("HOST_FILE").
// With the key off it is 0, and nothing is traced. A remote job's process
// in a locked system is refused first, as HostAllowed refuses it.
func (env *Environment) HostCommandAllowed() uint32 {
	if env.hostLocked(dclMode) {
		return ssNoPriv
	}

	if env.System == nil || !env.HostRequiresSYSPRV {
		return 0
	}

	return env.CommandPrivilege("HOST_FILE")
}

// hostLocked reports whether the host is closed to env's process: the
// system is locked (vax.multiuser.host false) and the process's job is a
// remote one. No privilege opens it, so none is looked at; the refusal is
// the privilege refusal's, SS$_NOPRIV, which tells a remote user nothing
// about the host. SET DEBUG PRIVILEGES traces it, naming the key, for the
// operator, as a caller in mode.
func (env *Environment) hostLocked(mode registers.AccessMode) bool {
	if env.System == nil || !env.System.HostLocked || !env.RemoteOrigin() {
		return false
	}

	env.tracePrivileges(mode, "HOST_FILE (needs %s true): refused, a remote job's process, SS$_NOPRIV",
		MultiuserHostSetting)

	return true
}

// FConfigSYSPRVSetting is the configuration key that makes F$CONFIG need
// SYSPRV. The machine reads it into System.FConfigRequiresSYSPRV.
const FConfigSYSPRVSetting = "vax.sysprv.fconfig"

// ConfigAllowed is the gate for F$CONFIG, govax's lexical function that
// reads its configuration: 0 if the process may call it now, SS$_NOPRIV
// if not. With System.FConfigRequiresSYSPRV off it is always 0, and
// nothing is traced; on, the process's current privileges must include
// SYSPRV, asked from supervisor mode, DCL's. The key's default is off in
// single-user govax and on in a multiuser system (FConfigRequired).
func (env *Environment) ConfigAllowed() uint32 {
	if env.System == nil || !env.FConfigRequired(env.Multiuser()) {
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

// FConfigRequired reports whether F$CONFIG needs SYSPRV: as
// vax.sysprv.fconfig says when the configuration gives it, and otherwise
// in a multiuser system only (docs/SECURITY.md, finding S1-10).
func (s *System) FConfigRequired(multiuser bool) bool {
	if s.FConfigKeySet {
		return s.FConfigRequiresSYSPRV
	}

	return multiuser
}
