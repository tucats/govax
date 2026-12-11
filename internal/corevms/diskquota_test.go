package corevms

import (
	"encoding/binary"
	"testing"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// The IO$_ACPCONTROL function code and the statuses its tests expect.
var (
	fnACPControl   = vmsdef.Symbols["IO$_ACPCONTROL"]
	ssQFNotAct     = vmsdef.Symbols["SS$_QFNOTACT"]
	ssQFActive     = vmsdef.Symbols["SS$_QFACTIVE"]
	ssNoDiskQuota  = vmsdef.Symbols["SS$_NODISKQUOTA"]
	ssDupDskQuota  = vmsdef.Symbols["SS$_DUPDSKQUOTA"]
	ssWritLckTest  = vmsdef.Symbols["SS$_WRITLCK"]
	ssNoPrivTest   = vmsdef.Symbols["SS$_NOPRIV"]
	ssBadParamTest = uint32(ssBadParam)
)

// quotaQIO is an IO$_ACPCONTROL on channel ch with a FIB asking for
// function fn, with cntrlval and wcc in its fields, and a transfer block
// for owner with usage, quota, and overdraft; fidNum and fidSeq are
// FIB$W_FID's (ENA's quota file). It returns the IOSB's
// status, the entry returned (owner, usage, quota, overdraft), its length,
// and FIB$L_WCC after the call.
type quotaCall struct {
	fn, cntrlval, wcc                  uint32
	owner, usage, permQuota, overdraft uint32
	fidNum, fidSeq                     uint16
}

type quotaResult struct {
	status                             uint16
	length                             uint16
	owner, usage, permQuota, overdraft uint32
	flags                              uint32
	wcc                                uint32
}

func quotaQIO(t *testing.T, env *Environment, a *arena, ch uint32, c quotaCall) quotaResult {
	t.Helper()

	fibd, fib := newFIB(a, 64, 0)
	putWord(t, env, fib+fibCNTRLFUNC, uint16(c.fn))
	putLongword(t, env, fib+fibCNTRLVAL, c.cntrlval)
	putLongword(t, env, fib+fibWCC, c.wcc)
	putWord(t, env, fib+fibFID, c.fidNum)
	putWord(t, env, fib+fibFID+2, c.fidSeq)

	var block [quotaRecordBytes]byte

	binary.LittleEndian.PutUint32(block[4:], c.owner)
	binary.LittleEndian.PutUint32(block[8:], c.usage)
	binary.LittleEndian.PutUint32(block[12:], c.permQuota)
	binary.LittleEndian.PutUint32(block[16:], c.overdraft)

	in := a.alloc(quotaRecordBytes)
	putBytes(t, env, in, block[:])

	ind := a.alloc(8)
	putWord(t, env, ind, quotaRecordBytes)
	putLongword(t, env, ind+4, in)

	outd, out := a.outDesc(quotaRecordBytes)
	outlen := a.alloc(4)

	r0, st, _ := diskQIO(t, env, a, ch, fnACPControl, fibd, ind, outlen, outd)
	if r0 != ssNormal {
		t.Fatalf("IO$_ACPCONTROL function %d: R0 %#x", c.fn, r0)
	}

	got := readBytes(t, env, out, quotaRecordBytes)

	return quotaResult{
		status:    st,
		length:    uint16(a.readLong(outlen)),
		flags:     binary.LittleEndian.Uint32(got[0:]),
		owner:     binary.LittleEndian.Uint32(got[4:]),
		usage:     binary.LittleEndian.Uint32(got[8:]),
		permQuota: binary.LittleEndian.Uint32(got[12:]),
		overdraft: binary.LittleEndian.Uint32(got[16:]),
		wcc:       a.readLong(fib + fibWCC),
	}
}

// fibConst is a $FIBDEF constant.
func fibConst(name string) uint32 { return vmsdef.Symbols[name] }

// TestDiskACPControlQuotas walks the quota functions on a volume given a
// quota file: ADD, EXA of one entry and a wildcard walk, MOD with each
// flag (MOD_USE refused until the channel locks the volume), REM, and
// DSA and ENA, by the rules VMS 7.1 showed (testdata/dq164, round 2).
func TestDiskACPControlQuotas(t *testing.T) {
	env, a, ch := diskFixture(t, true)

	// Before there is a quota file, the functions find quotas off.
	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_EXA_QUOTA"), owner: 0x00010004}); uint32(r.status) != ssQFNotAct {
		t.Fatalf("EXA without a quota file: %#x", r.status)
	}

	if err := env.Mounts.CreateQuotaFile(env.Credentials(), "DUA0"); err != nil {
		t.Fatalf("CreateQuotaFile: %v", err)
	}

	uic := func(g, m uint32) uint32 { return g<<16 | m }

	add := func(owner, perm, over uint32) uint16 {
		return quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_ADD_QUOTA"), owner: owner, permQuota: perm, overdraft: over}).status
	}

	for _, o := range []uint32{uic(0o200, 1), uic(0o200, 2), uic(0o300, 1)} {
		if st := add(o, 500, 50); uint32(st) != ssNormal {
			t.Fatalf("ADD %#x: %#x", o, st)
		}
	}

	if st := add(uic(0o200, 1), 1, 1); uint32(st) != ssDupDskQuota {
		t.Errorf("ADD again: %#x, want DUPDSKQUOTA", st)
	}

	// One entry.
	r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_EXA_QUOTA"), owner: uic(0o200, 2)})
	if uint32(r.status) != ssNormal || r.length != quotaRecordBytes || r.flags != dqfActive ||
		r.owner != uic(0o200, 2) || r.permQuota != 500 || r.overdraft != 50 {
		t.Errorf("EXA [200,2]: %+v", r)
	}

	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_EXA_QUOTA"), owner: uic(0o200, 9)}); uint32(r.status) != ssNoDiskQuota {
		t.Errorf("EXA [200,9]: %#x, want NODISKQUOTA", r.status)
	}

	// ADD keeps the transfer block's usage; REM of an entry with one
	// removes it, with OVRDSKQUOTA, a success.
	r = quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_ADD_QUOTA"), owner: uic(0o400, 1), usage: 7, permQuota: 144, overdraft: 14})
	if uint32(r.status) != ssNormal {
		t.Errorf("ADD with a usage: %#x", r.status)
	}

	r = quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_REM_QUOTA"), owner: uic(0o400, 1)})
	if uint32(r.status) != ssOvrDskQuota || r.usage != 7 || r.permQuota != 144 {
		t.Errorf("REM of an entry in use: %#x %+v, want OVRDSKQUOTA and usage 7", r.status, r)
	}

	// A wildcard walk of group 200: two entries, each's record number
	// in WCC ([0,0]'s is record 1), then NODISKQUOTA with the file's
	// record count (a block's, 16).
	var seen []uint32

	wcc := uint32(0)

	for range 5 {
		r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_EXA_QUOTA"), cntrlval: fibMAllMem, wcc: wcc, owner: uic(0o200, 0)})
		if uint32(r.status) == ssNoDiskQuota {
			if r.wcc != 16 {
				t.Errorf("walk's end: WCC %d, want 16", r.wcc)
			}

			break
		}

		if uint32(r.status) != ssNormal || r.wcc != uint32(len(seen))+2 {
			t.Fatalf("walk: %+v", r)
		}

		seen = append(seen, r.owner)
		wcc = r.wcc
	}

	if len(seen) != 2 || seen[0] != uic(0o200, 1) || seen[1] != uic(0o200, 2) {
		t.Errorf("walk of [200,*] saw %#x", seen)
	}

	// MOD: each limit alone, then the usage, refused until locked.
	r = quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_MOD_QUOTA"), cntrlval: fibMModPerm, owner: uic(0o200, 1), permQuota: 700, overdraft: 9})
	if uint32(r.status) != ssNormal || r.permQuota != 700 || r.overdraft != 50 {
		t.Errorf("MOD_PERM: %+v", r)
	}

	r = quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_MOD_QUOTA"), cntrlval: fibMModOver, owner: uic(0o200, 1), permQuota: 1, overdraft: 70})
	if uint32(r.status) != ssNormal || r.permQuota != 700 || r.overdraft != 70 {
		t.Errorf("MOD_OVER: %+v", r)
	}

	modUse := quotaCall{fn: fibConst("FIB$C_MOD_QUOTA"), cntrlval: fibMModUse, owner: uic(0o200, 1), usage: 33}
	if r := quotaQIO(t, env, a, ch, modUse); uint32(r.status) != ssAccConflict {
		t.Errorf("MOD_USE unlocked: %#x, want ACCONFLICT", r.status)
	}

	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_LOCK_VOL")}); uint32(r.status) != ssNormal {
		t.Fatalf("LOCK_VOL: %#x", r.status)
	}

	if r := quotaQIO(t, env, a, ch, modUse); uint32(r.status) != ssNormal || r.usage != 33 || r.permQuota != 700 {
		t.Errorf("MOD_USE locked: %+v", r)
	}

	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_UNLK_VOL")}); uint32(r.status) != ssNormal || env.Mounts.VolumeLocked("DUA0") {
		t.Errorf("UNLK_VOL: %#x, locked %v", r.status, env.Mounts.VolumeLocked("DUA0"))
	}

	// REM returns the entry removed.
	r = quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_REM_QUOTA"), owner: uic(0o300, 1)})
	if uint32(r.status) != ssNormal || r.owner != uic(0o300, 1) || r.permQuota != 500 {
		t.Errorf("REM: %+v", r)
	}

	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_REM_QUOTA"), owner: uic(0o300, 1)}); uint32(r.status) != ssNoDiskQuota {
		t.Errorf("REM again: %#x", r.status)
	}

	// DSA, then ENA (the quota file's ID read while it's open).
	qfid := quotaFileID(t, env)
	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_DSA_QUOTA")}); uint32(r.status) != ssNormal || env.Mounts.QuotasOn("DUA0") {
		t.Errorf("DSA: %#x", r.status)
	}

	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_DSA_QUOTA")}); uint32(r.status) != ssQFNotAct {
		t.Errorf("DSA again: %#x", r.status)
	}

	// ENA needs FIB$W_FID to name the quota file: none, or another
	// file's, is NOSUCHFILE.
	ena := quotaCall{fn: fibConst("FIB$C_ENA_QUOTA")}
	if r := quotaQIO(t, env, a, ch, ena); uint32(r.status) != ssNoSuchFile || env.Mounts.QuotasOn("DUA0") {
		t.Errorf("ENA without a file ID: %#x, want NOSUCHFILE", r.status)
	}

	ena.fidNum, ena.fidSeq = 4, 4 // the MFD's
	if r := quotaQIO(t, env, a, ch, ena); uint32(r.status) != ssNoSuchFile {
		t.Errorf("ENA of the MFD: %#x, want NOSUCHFILE", r.status)
	}

	ena.fidNum, ena.fidSeq = qfid.Num, qfid.Seq

	if r := quotaQIO(t, env, a, ch, ena); uint32(r.status) != ssNormal || !env.Mounts.QuotasOn("DUA0") {
		t.Errorf("ENA: %#x", r.status)
	}

	if r := quotaQIO(t, env, a, ch, ena); uint32(r.status) != ssQFActive {
		t.Errorf("ENA again: %#x", r.status)
	}

	// A function govax doesn't have.
	if r := quotaQIO(t, env, a, ch, quotaCall{fn: 99}); uint32(r.status) != ssBadParamTest {
		t.Errorf("function 99: %#x", r.status)
	}
}

// TestDiskACPControlAccess checks the functions' access rules for an
// unprivileged process outside the system groups: its own entry only, no
// change to the file, and no ENA, DSA, or LOCK_VOL.
func TestDiskACPControlAccess(t *testing.T) {
	env, a, ch := diskFixture(t, true)

	if err := env.Mounts.CreateQuotaFile(env.Credentials(), "DUA0"); err != nil {
		t.Fatal(err)
	}

	own, other := uint32(0o200<<16|1), uint32(0o300<<16|1)

	for _, o := range []uint32{own, other} {
		if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_ADD_QUOTA"), owner: o, permQuota: 10}); uint32(r.status) != ssNormal {
			t.Fatal(r.status)
		}
	}

	env.Process.UIC = uint32(security.NewUIC(0o200, 1))
	env.Process.CurrentPrivileges = privTMPMBX

	for _, tc := range []struct {
		name string
		call quotaCall
		want uint32
	}{
		{"EXA own", quotaCall{fn: fibConst("FIB$C_EXA_QUOTA"), owner: own}, ssNormal},
		{"EXA other", quotaCall{fn: fibConst("FIB$C_EXA_QUOTA"), owner: other}, ssNoPrivTest},
		{"ADD", quotaCall{fn: fibConst("FIB$C_ADD_QUOTA"), owner: 0o200<<16 | 5}, ssNoPrivTest},
		{"MOD", quotaCall{fn: fibConst("FIB$C_MOD_QUOTA"), cntrlval: fibMModPerm, owner: own, permQuota: 99}, ssNoPrivTest},
		{"REM", quotaCall{fn: fibConst("FIB$C_REM_QUOTA"), owner: own}, ssNoPrivTest},
		{"DSA", quotaCall{fn: fibConst("FIB$C_DSA_QUOTA")}, ssNoPrivTest},
		{"LOCK_VOL", quotaCall{fn: fibConst("FIB$C_LOCK_VOL")}, ssNoPrivTest},
	} {
		if r := quotaQIO(t, env, a, ch, tc.call); uint32(r.status) != tc.want {
			t.Errorf("%s: %#x, want %#x", tc.name, r.status, tc.want)
		}
	}
}

// TestDiskLockVolume checks the allocation lock: another channel's create
// is refused with SS$_WRITLCK while one channel holds it, a second lock
// from another channel is refused too, and deassigning the locking
// channel lets it go.
func TestDiskLockVolume(t *testing.T) {
	env, a, ch := diskFixture(t, true)
	ch2 := assignCall(t, env, a, "DUA0", uint32(registers.User))

	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_LOCK_VOL")}); uint32(r.status) != ssNormal {
		t.Fatalf("LOCK_VOL: %#x", r.status)
	}

	// Locking again on the same channel is nothing; on another, refused.
	if r := quotaQIO(t, env, a, ch, quotaCall{fn: fibConst("FIB$C_LOCK_VOL")}); uint32(r.status) != ssNormal {
		t.Errorf("LOCK_VOL again: %#x", r.status)
	}

	if r := quotaQIO(t, env, a, ch2, quotaCall{fn: fibConst("FIB$C_LOCK_VOL")}); uint32(r.status) != ssWritLckTest {
		t.Errorf("LOCK_VOL from another channel: %#x", r.status)
	}

	create := func(name string) uint16 {
		fibd, _ := newFIB(a, 64, 0)
		_, st, _ := diskQIO(t, env, a, ch2, fnCreateNew, fibd, a.desc(name))

		return st
	}

	if st := create("LOCKED.DAT"); uint32(st) != ssWritLckTest {
		t.Errorf("create while locked: %#x, want WRITLCK", st)
	}

	wantR0(t, callLNM(t, env, serviceSysDassgn, ch), ssNormal)

	if env.Mounts.VolumeLocked("DUA0") {
		t.Fatal("still locked after $DASSGN")
	}

	if st := create("FREE.DAT"); uint32(st) != ssNormal {
		t.Errorf("create after the lock went: %#x", st)
	}
}

// quotaFileID is the file ID of DUA0's open quota file.
func quotaFileID(t *testing.T, env *Environment) rms.FileID {
	t.Helper()

	q, err := env.Mounts.QuotaFile("DUA0")
	if err != nil {
		t.Fatal(err)
	}

	f := q.Fid()

	return rms.FileID{Num: f.Num, Seq: f.Seq, Rvn: f.Rvn, Nmx: f.Nmx}
}
