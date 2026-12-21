package corevms

import "github.com/tucats/govax/internal/vmsdef"

// IO$_ACPCONTROL on a tape mounted as a labeled volume (docs/planning/
// PHASE-199 - ANSI tape volumes.md, subtask 5): p1 is the FIB's
// descriptor, its FIB$W_CNTRLFUNC the function and FIB$L_CNTRLVAL its
// value. The I/O manual's magnetic tape functions:
//
//   - FIB$C_REWINDFIL: to the beginning of the file accessed (with none,
//     of the file the tape is at).
//   - FIB$C_REWINDVOL: to the beginning of the volume.
//   - FIB$C_POSEND: to the end of the volume, where a create at the
//     current position adds a file.
//   - FIB$C_SPACE: FIB$L_CNTRLVAL blocks through the file accessed,
//     negative backward, the blocks moved in the IOSB's second word.
//   - FIB$C_CLSEREXCP: a serious exception cleared.
//   - FIB$C_NEXTVOL: the next volume of a set, which govax doesn't yet
//     support (Decision 7): SS$_ILLIOFUNC.
//
// A rewind or space of a file written gives it its trailer labels, so
// that it can be read (rms/tapecontrol.go). The statuses the manual
// doesn't give are unconfirmed: SS$_ACCONFLICT for a rewind of the
// volume or POSEND with a file accessed, SS$_FILNOTACC for a space with
// none, SS$_ENDOFFILE for a space stopped at the file's edge, and
// SS$_BADPARAM for a function a tape has no use for.

// tapeControlFunctions are a tape's IO$_ACPCONTROL functions, by
// FIB$W_CNTRLFUNC.
var tapeControlFunctions = map[uint32]func(env *Environment, req *ioRequest, f *fib) ioStatus{
	vmsdef.Symbols["FIB$C_REWINDFIL"]: tapeRewindFile,
	vmsdef.Symbols["FIB$C_REWINDVOL"]: tapeRewindVolume,
	vmsdef.Symbols["FIB$C_POSEND"]:    tapePositionEnd,
	vmsdef.Symbols["FIB$C_SPACE"]:     tapeSpace,
	vmsdef.Symbols["FIB$C_CLSEREXCP"]: tapeClearException,
	vmsdef.Symbols["FIB$C_NEXTVOL"]: func(env *Environment, req *ioRequest, _ *fib) ioStatus {
		if req.channel.tape == nil {
			return env.tapeACPDone(req, ssFilNotAcc)
		}

		return env.tapeACPDone(req, ssIllIoFunc)
	},
}

// tapeACPControl is IO$_ACPCONTROL on a tape (this file's comment).
func tapeACPControl(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if r0 := env.tapeACPMount(req); r0 != 0 {
		return ioStatus{}, r0
	}

	f, ok := env.readFIB(req.p[0])
	if !ok {
		return ioStatus{}, ssAccVio
	}

	fn, ok := tapeControlFunctions[f.cntrlfunc]
	if !ok {
		return ioStatus{status: ssBadParam}, 0
	}

	return fn(env, req, f), 0
}

// tapeControlStatus is a control function's end: err's status, or
// SS$_NORMAL.
func (env *Environment) tapeControlStatus(req *ioRequest, err error) ioStatus {
	if err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err))
	}

	return env.tapeACPDone(req, ssNormal)
}

// tapeRewindFile is FIB$C_REWINDFIL, SS$_FILNOTACC without a file
// accessed (VMS 7.1, ans199's A06).
func tapeRewindFile(env *Environment, req *ioRequest, _ *fib) ioStatus {
	if req.channel.tape == nil {
		return env.tapeACPDone(req, ssFilNotAcc)
	}

	return env.tapeControlStatus(req, env.Mounts.TapeACPRewindFile(req.channel.Device.Name, req.channel.tape))
}

// tapeRewindVolume is FIB$C_REWINDVOL.
func tapeRewindVolume(env *Environment, req *ioRequest, _ *fib) ioStatus {
	return env.tapeControlStatus(req, env.Mounts.TapeACPRewindVolume(req.channel.Device.Name))
}

// tapePositionEnd is FIB$C_POSEND.
func tapePositionEnd(env *Environment, req *ioRequest, _ *fib) ioStatus {
	return env.tapeControlStatus(req, env.Mounts.TapeACPPositionEnd(req.channel.Device.Name))
}

// tapeSpace is FIB$C_SPACE: FIB$L_CNTRLVAL, a signed longword, blocks
// through the channel's file.
func tapeSpace(env *Environment, req *ioRequest, f *fib) ioStatus {
	file := req.channel.tape
	if file == nil {
		return ioStatus{status: ssFilNotAcc}
	}

	// The blocks moved are in the IOSB when the space succeeds: VMS 7.1
	// gave none for one that met the file's end or beginning (ans199's
	// A06), though the tape had moved there.
	moved, err := env.Mounts.TapeACPSpace(req.channel.Device.Name, file, int(int32(f.cntrlval)))
	done := env.tapeControlStatus(req, err)

	if err == nil {
		done.count = uint16(max(moved, -moved))
	}

	return done
}

// tapeClearException is FIB$C_CLSEREXCP.
func tapeClearException(env *Environment, req *ioRequest, _ *fib) ioStatus {
	return env.tapeControlStatus(req, env.Mounts.TapeACPClearException(req.channel.Device.Name))
}
