package corevms

import (
	"encoding/binary"
	"errors"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// IO$_ACPCONTROL on a disk (docs/planning/PHASE-164 - disk quotas.md,
// Decision 7): the file system's control functions a program asks for
// with a FIB. govax does the disk quota functions and the volume's
// allocation lock; FIB$W_CNTRLFUNC says which.
//
//	FIB$C_LOCK_VOL   7   lock the volume against allocation
//	FIB$C_UNLK_VOL   8   unlock it
//	FIB$C_ENA_QUOTA  9   enable the volume's quota file
//	FIB$C_DSA_QUOTA 10   disable it
//	FIB$C_ADD_QUOTA 11   add an entry
//	FIB$C_EXA_QUOTA 12   examine an entry
//	FIB$C_MOD_QUOTA 13   modify an entry
//	FIB$C_REM_QUOTA 14   remove an entry
//
// The arguments (the I/O User's Reference Manual, section 1.6.8.4):
//
//	p1  the FIB's descriptor
//	p2  the descriptor of a quota file transfer block: a record of the
//	    quota file, the entry to add or the one to look for
//	p3  a word for the length of the entry returned
//	p4  the descriptor of a buffer for the entry returned
//
// The transfer block's layout is the quota file record's ($DQFDEF):
//
//	DQF$L_FLAGS      0   DQF$V_ACTIVE (bit 0) marks an entry in use
//	DQF$L_UIC        4   the owner
//	DQF$L_USAGE      8   blocks in use
//	DQF$L_PERMQUOTA 12   the permanent quota
//	DQF$L_OVERDRAFT 16   the overdraft
//	(reserved)      20   12 bytes
//
// For EXA, MOD, and REM, FIB$L_CNTRLVAL's FIB$V_ALL_MEM and ALL_GRP make
// the UIC a wildcard ([g,*], [*,m], or every entry), and FIB$L_WCC holds
// the search's context: 0 to start, and what the last call left there to
// go on. Each call does one entry and returns it through p3/p4; the walk
// ends with SS$_NODISKQUOTA, FIB$L_WCC then the file's number of records.
// MOD changes what FIB$V_MOD_PERM, MOD_OVER,
// and MOD_USE say, from the transfer block; MOD_USE only on a volume the
// channel has locked (SS$_ACCONFLICT otherwise). ENA needs FIB$W_FID to
// name the quota file.
//
// What each needs is rms's (quotaentry.go, volumelock.go): ENA, DSA, and
// LOCK_VOL SYSPRV, a system UIC, or the volume's ownership; ADD, MOD,
// and REM write access to the quota file; EXA read access, except for the
// process's own entry.

// The quota functions' FIB fields and constants ($FIBDEF, generated).
var (
	fibCNTRLFUNC = vmsdef.Symbols["FIB$W_CNTRLFUNC"]
	fibCNTRLVAL  = vmsdef.Symbols["FIB$L_CNTRLVAL"]
	fibWCC       = vmsdef.Symbols["FIB$L_WCC"]

	fibMAllMem  = uint32(1) << vmsdef.Symbols["FIB$V_ALL_MEM"]
	fibMAllGrp  = uint32(1) << vmsdef.Symbols["FIB$V_ALL_GRP"]
	fibMModUse  = uint32(1) << vmsdef.Symbols["FIB$V_MOD_USE"]
	fibMModPerm = uint32(1) << vmsdef.Symbols["FIB$V_MOD_PERM"]
	fibMModOver = uint32(1) << vmsdef.Symbols["FIB$V_MOD_OVER"]
)

// quotaRecordBytes is the size of a quota file record, and of the
// transfer block a program passes and gets back.
const quotaRecordBytes = 32

// dqfActive is DQF$V_ACTIVE as a mask: set in every entry returned.
const dqfActive = 1

// acpControlFunctions are IO$_ACPCONTROL's functions, by FIB$W_CNTRLFUNC.
var acpControlFunctions = map[uint32]func(env *Environment, req *ioRequest, f *fib) ioStatus{
	vmsdef.Symbols["FIB$C_LOCK_VOL"]:  acpLockVolume,
	vmsdef.Symbols["FIB$C_UNLK_VOL"]:  acpUnlockVolume,
	vmsdef.Symbols["FIB$C_ENA_QUOTA"]: acpEnableQuota,
	vmsdef.Symbols["FIB$C_DSA_QUOTA"]: acpDisableQuota,
	vmsdef.Symbols["FIB$C_ADD_QUOTA"]: acpAddQuota,
	vmsdef.Symbols["FIB$C_EXA_QUOTA"]: acpExamineQuota,
	vmsdef.Symbols["FIB$C_MOD_QUOTA"]: acpModifyQuota,
	vmsdef.Symbols["FIB$C_REM_QUOTA"]: acpRemoveQuota,
}

// diskACPControl is IO$_ACPCONTROL: the FIB is read, and the function its
// FIB$W_CNTRLFUNC names done. A FIB that can't be read is SS$_ACCVIO in
// R0 (so is a transfer block or buffer, by acpTransfer and
// storeQuotaEntry, though those come back in the I/O status block); a
// function govax doesn't have is SS$_BADPARAM.
func diskACPControl(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if env.Mounts == nil {
		return ioStatus{status: ssDevNotMnt}, 0
	}

	f, ok := env.readFIB(req.p[0])
	if !ok {
		return ioStatus{}, ssAccVio
	}

	fn, ok := acpControlFunctions[f.cntrlfunc]
	if !ok {
		return ioStatus{status: ssBadParam}, 0
	}

	return fn(env, req, f), 0
}

// quotaStatus is err's status in the I/O status block, SS$_NORMAL for nil.
func quotaStatus(err error) ioStatus {
	if err == nil {
		return ioStatus{status: ssNormal}
	}

	return ioStatus{status: rms.QuotaStatus(err)}
}

// acpLockVolume is FIB$C_LOCK_VOL: the volume is locked against
// allocation, the lock kept on the channel. Locking it again on the same
// channel does nothing; a volume another has locked is SS$_WRITLCK.
func acpLockVolume(env *Environment, req *ioRequest, _ *fib) ioStatus {
	c := req.channel
	if c.volLock != "" {
		return ioStatus{status: ssNormal}
	}

	if err := env.Mounts.LockVolume(env.Credentials(), diskDevice(req)); err != nil {
		return quotaStatus(err)
	}

	c.volLock = diskDevice(req)

	return ioStatus{status: ssNormal}
}

// acpUnlockVolume is FIB$C_UNLK_VOL: the channel's lock is let go. A
// channel that holds none is left as it is.
func acpUnlockVolume(env *Environment, req *ioRequest, _ *fib) ioStatus {
	env.unlockChannel(req.channel)

	return ioStatus{status: ssNormal}
}

// unlockChannel lets go of the allocation lock channel c holds, if any:
// UNLK_VOL, and $DASSGN's deaccess.
func (env *Environment) unlockChannel(c *channel) {
	if c.volLock != "" && env.Mounts != nil {
		env.Mounts.UnlockVolume(c.volLock)
	}

	c.volLock = ""
}

// acpEnableQuota is FIB$C_ENA_QUOTA: the quota file FIB$W_FID names is
// opened and the volume's quotas enforced. A FIB without a file ID is
// SS$_NOSUCHFILE, as VMS 7.1 said (testdata/dq164, round 2); govax's
// quota file is always [000000]QUOTA.SYS, so another file is
// SS$_NOSUCHFILE too (unconfirmed).
func acpEnableQuota(env *Environment, req *ioRequest, f *fib) ioStatus {
	return quotaStatus(env.Mounts.EnableQuotaFileAs(env.Credentials(), diskDevice(req), f.fid))
}

// acpDisableQuota is FIB$C_DSA_QUOTA: the volume's quotas are turned off
// and its quota file closed.
func acpDisableQuota(env *Environment, req *ioRequest, _ *fib) ioStatus {
	return quotaStatus(env.Mounts.DisableQuotasAs(env.Credentials(), diskDevice(req)))
}

// quotaTransfer is a transfer block as the program passed it.
type quotaTransfer struct {
	owner, usage, permQuota, overdraft uint32
}

// acpTransfer reads p2's transfer block. A block shorter than the record
// reads as zeros past its end; one too short to hold the UIC, or none at
// all, is SS$_BADPARAM, and one that can't be read SS$_ACCVIO.
func (env *Environment) acpTransfer(req *ioRequest) (quotaTransfer, uint32) {
	desc := req.p[1]
	if desc == 0 {
		return quotaTransfer{}, ssBadParam
	}

	size, err1 := env.mem.LoadWord(env.cpu, desc)
	addr, err2 := env.mem.LoadLongword(env.cpu, desc+4)

	if err1 != nil || err2 != nil {
		return quotaTransfer{}, ssAccVio
	}

	if size < 8 {
		return quotaTransfer{}, ssBadParam
	}

	raw, err := loadBytes(env, addr, int(min(uint32(size), quotaRecordBytes)))
	if err != nil {
		return quotaTransfer{}, ssAccVio
	}

	var b [quotaRecordBytes]byte

	copy(b[:], raw)

	return quotaTransfer{
		owner:     binary.LittleEndian.Uint32(b[4:]),
		usage:     binary.LittleEndian.Uint32(b[8:]),
		permQuota: binary.LittleEndian.Uint32(b[12:]),
		overdraft: binary.LittleEndian.Uint32(b[16:]),
	}, ssNormal
}

// storeQuotaEntry returns e through p4's buffer (as much of the record as
// it holds) and its length through p3's word; either may be 0. A buffer
// that can't be written is SS$_ACCVIO.
func (env *Environment) storeQuotaEntry(req *ioRequest, e rms.QuotaEntry) uint32 {
	if req.p[3] == 0 {
		return ssNormal
	}

	var b [quotaRecordBytes]byte

	binary.LittleEndian.PutUint32(b[0:], dqfActive)
	binary.LittleEndian.PutUint32(b[4:], e.Owner)
	binary.LittleEndian.PutUint32(b[8:], e.Usage)
	binary.LittleEndian.PutUint32(b[12:], e.PermQuota)
	binary.LittleEndian.PutUint32(b[16:], e.Overdraft)

	n, _, err := storeDescriptor(env, req.p[3], string(b[:]))
	if err != nil {
		return ssAccVio
	}

	if req.p[2] != 0 {
		_ = env.mem.StoreWord(env.cpu, req.p[2], n)
	}

	return ssNormal
}

// acpAddQuota is FIB$C_ADD_QUOTA: an entry for the transfer block's UIC
// with its usage, permanent quota, and overdraft (VMS 7.1 kept the
// usage an ADD gave: testdata/dq164, round 2).
func acpAddQuota(env *Environment, req *ioRequest, _ *fib) ioStatus {
	t, st := env.acpTransfer(req)
	if st != ssNormal {
		return ioStatus{status: st}
	}

	_, err := env.Mounts.AddQuotaUsage(env.Credentials(), diskDevice(req), t.owner, rms.QuotaLimits{
		PermQuota: t.permQuota, SetPermQuota: true,
		Overdraft: t.overdraft, SetOverdraft: true,
	}, t.usage)

	return quotaStatus(err)
}

// quotaPattern is the entries the transfer block's UIC and FIB$L_CNTRLVAL
// pick, and whether that is a wildcard (FIB$L_WCC then the context).
func quotaPattern(t quotaTransfer, f *fib) (rms.QuotaPattern, bool) {
	p := rms.QuotaPattern{
		Owner:      t.owner,
		AllMembers: f.cntrlval&fibMAllMem != 0,
		AllGroups:  f.cntrlval&fibMAllGrp != 0,
	}

	return p, p.AllMembers || p.AllGroups
}

// quotaWalk is EXA, MOD, and REM's common part: the transfer block read,
// op done on the entries it picks from FIB$L_WCC's context (0 for a
// single owner), the context past the entry stored back for a wildcard,
// and the entry returned through p3/p4 with status (SS$_NORMAL, or what
// REM says). The context is the entry's record number, counting from 1;
// a walk that finds no more leaves the file's number of records there
// with SS$_NODISKQUOTA, as VMS 7.1 did (testdata/dq164, round 2). A
// request for a single owner leaves FIB$L_WCC alone.
func (env *Environment) quotaWalk(req *ioRequest, f *fib,
	op func(t quotaTransfer, p rms.QuotaPattern, context uint32) (rms.QuotaEntry, uint32, error),
	status func(e rms.QuotaEntry) uint32,
) ioStatus {
	t, st := env.acpTransfer(req)
	if st != ssNormal {
		return ioStatus{status: st}
	}

	p, wild := quotaPattern(t, f)

	context := uint32(0)
	if wild {
		context = f.wcc
	}

	e, next, err := op(t, p, context)
	if err != nil {
		if wild && errors.Is(err, rms.ErrNoQuotaEntry) {
			env.storeFIBLong(f, fibWCC, next)
		}

		return quotaStatus(err)
	}

	if wild {
		env.storeFIBLong(f, fibWCC, next)
	}

	if st := env.storeQuotaEntry(req, e); st != ssNormal {
		return ioStatus{status: st}
	}

	if status == nil {
		return ioStatus{status: ssNormal}
	}

	return ioStatus{status: status(e)}
}

// acpExamineQuota is FIB$C_EXA_QUOTA: the entry found is returned.
func acpExamineQuota(env *Environment, req *ioRequest, f *fib) ioStatus {
	return env.quotaWalk(req, f, func(_ quotaTransfer, p rms.QuotaPattern, context uint32) (rms.QuotaEntry, uint32, error) {
		return env.Mounts.FindQuota(env.Credentials(), diskDevice(req), p, context)
	}, nil)
}

// acpModifyQuota is FIB$C_MOD_QUOTA: the entry found is changed as
// FIB$L_CNTRLVAL's MOD_ flags say and returned changed. MOD_USE on a
// volume the channel hasn't locked is SS$_ACCONFLICT, as VMS 7.1 said
// (testdata/dq164, round 2).
func acpModifyQuota(env *Environment, req *ioRequest, f *fib) ioStatus {
	if f.cntrlval&fibMModUse != 0 && req.channel.volLock == "" {
		return ioStatus{status: ssAccConflict}
	}

	return env.quotaWalk(req, f, func(t quotaTransfer, p rms.QuotaPattern, context uint32) (rms.QuotaEntry, uint32, error) {
		return env.Mounts.ModifyQuota(env.Credentials(), diskDevice(req), p, context, rms.QuotaChange{
			QuotaLimits: rms.QuotaLimits{
				PermQuota: t.permQuota, SetPermQuota: f.cntrlval&fibMModPerm != 0,
				Overdraft: t.overdraft, SetOverdraft: f.cntrlval&fibMModOver != 0,
			},
			Usage: t.usage, SetUsage: f.cntrlval&fibMModUse != 0,
		})
	}, nil)
}

// acpRemoveQuota is FIB$C_REM_QUOTA: the entry found is removed and
// returned as it was. An entry whose usage isn't 0 is removed all the
// same, the status SS$_OVRDSKQUOTA, a success that says blocks are still
// charged to it (VMS 7.1's, removing an entry with a usage of 7 under a
// quota of 144: testdata/dq164, round 2).
func acpRemoveQuota(env *Environment, req *ioRequest, f *fib) ioStatus {
	return env.quotaWalk(req, f, func(_ quotaTransfer, p rms.QuotaPattern, context uint32) (rms.QuotaEntry, uint32, error) {
		return env.Mounts.RemoveQuota(env.Credentials(), diskDevice(req), p, context)
	}, func(e rms.QuotaEntry) uint32 {
		if e.Usage != 0 {
			return ssOvrDskQuota
		}

		return ssNormal
	})
}

// The statuses VMS 7.1 gave MOD_USE without the lock, and REM of an
// entry in use.
var (
	ssAccConflict = vmsdef.Symbols["SS$_ACCONFLICT"]
	ssOvrDskQuota = vmsdef.Symbols["SS$_OVRDSKQUOTA"]
)
