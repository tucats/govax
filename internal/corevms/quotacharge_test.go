package corevms

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// quotaCheckCall matches a service's check of a quota in the sources:
// env.chargeAST("SYS$NAME"), and the other quotas' functions.
var quotaCheckCall = regexp.MustCompile(`\.(chargeAST|chargeTimer|chargeBytes|chargeFile)\("(SYS\$[A-Z_]+)"[,)]`)

// checkQuota is the quota that each check function asks about.
var checkQuota = map[string]quota{
	"chargeAST": quotaASTLM, "chargeTimer": quotaTQELM, "chargeBytes": quotaBYTLM, "chargeFile": quotaFILLM,
}

// quotaLeft sets what is left of a quota in env's process to n, 0 or 1,
// by holding one of the resource and setting the limit beside it. One
// left of the byte limit is enough bytes for one of anything.
var quotaLeft = map[quota]func(env *Environment, n uint32){
	// One AST is queued and not delivered.
	quotaASTLM: func(env *Environment, n uint32) {
		if env.outstandingASTs() == 0 {
			env.Process.ast.enabled[registers.User] = false
			env.queueAST(0x4000, 0, uint32(registers.User))
		}

		env.Process.ASTLimit = env.outstandingASTs() + n
	},
	// One timer request waits.
	quotaTQELM: func(env *Environment, n uint32) {
		if env.outstandingTimers() == 0 {
			env.timers = append(env.timers, &timerRequest{expiry: ^uint64(0)})
		}

		env.Process.Job.Pooled.TQELM = env.outstandingTimers() + n
	},
	// The I/O limits: nothing waits, and the limit is what is left.
	// Resource wait mode is off, so $QIO returns its status.
	quotaBIOLM: func(env *Environment, n uint32) {
		env.Process.ResourceWaitDisabled = true
		buffered, _ := env.outstandingIO()
		env.Process.BufferedIOLimit = buffered + n
	},
	quotaDIOLM: func(env *Environment, n uint32) {
		env.Process.ResourceWaitDisabled = true
		_, direct := env.outstandingIO()
		env.Process.DirectIOLimit = direct + n
	},
	// The byte limit: what is taken from it, and 4,096 bytes for each
	// one left. Resource wait mode is off here too.
	quotaBYTLM: func(env *Environment, n uint32) {
		env.Process.ResourceWaitDisabled = true
		env.Process.Job.Pooled.BYTLM = env.bytesOffLimit() + env.outstandingBytes() + n*4096
	},
	// The open file limit: the files that are open, and n more.
	quotaFILLM: func(env *Environment, n uint32) {
		env.Process.Job.Pooled.FILLM = env.outstandingFiles() + n
	},
}

// quotaFAB is where fileAtLimit's calls build their FAB, and
// quotaVolumes the test processes that have the volume mounted and the
// file TEST.DAT on it.
const (
	quotaFAB     = 0x1000
	quotaFNA     = 0x1100
	quotaArgList = 0x8000
)

var quotaVolumes = map[*Environment]bool{}

// quotaFile makes sure that env has a volume on DUA0 with TEST.DAT on
// it, closed, whatever its quotas are: the file is made with the limits
// out of the way.
func quotaFile(t *testing.T, env *Environment) {
	t.Helper()

	if quotaVolumes[env] {
		return
	}

	quotaVolumes[env] = true
	t.Cleanup(func() { delete(quotaVolumes, env) })

	job := env.Process.Job
	saved := job.Pooled

	job.Pooled.FILLM, job.Pooled.BYTLM = 100, 32768
	defer func() { job.Pooled = saved }()

	newMountedVolumeFixture(t, env)
	newDiskFAB(t, env, quotaFAB, quotaFNA, testFacPut)

	if r0 := callService(t, env, testPCSysCreate, quotaArgList, []uint32{quotaFAB}); !rmsSuccess(r0) {
		t.Fatalf("SYS$CREATE of the test's file: %#x", r0)
	}

	if r0 := callService(t, env, testPCSysClose, quotaArgList, []uint32{quotaFAB}); !rmsSuccess(r0) {
		t.Fatalf("SYS$CLOSE of the test's file: %#x", r0)
	}
}

// fileService calls an RMS service that opens TEST.DAT and returns what
// says why it failed: the FAB's STV when the status is RMS$_ACC, which is
// where a quota's status is, and the status otherwise.
func fileService(t *testing.T, env *Environment, pc uint32, fac byte) uint32 {
	t.Helper()

	quotaFile(t, env)
	newDiskFAB(t, env, quotaFAB, quotaFNA, fac)

	r0 := callService(t, env, pc, quotaArgList, []uint32{quotaFAB})
	if r0 != vmsdef.Symbols["RMS$_ACC"] {
		return r0
	}

	stv, err := env.mem.LoadLongword(env.cpu, quotaFAB+vmsdef.Symbols["FAB$L_STV"])
	if err != nil {
		t.Fatal(err)
	}

	return stv
}

// fileAtLimit calls an RMS service of the registry so that it opens a
// file.
var fileAtLimit = map[string]func(t *testing.T, env *Environment, a *arena) uint32{
	"SYS$OPEN": func(t *testing.T, env *Environment, _ *arena) uint32 {
		return fileService(t, env, testPCSysOpen, testFacGet)
	},
	"SYS$CREATE": func(t *testing.T, env *Environment, _ *arena) uint32 {
		return fileService(t, env, testPCSysCreate, testFacPut)
	},
	// IO$_ACCESS of the file on a channel: the status is the IOSB's.
	"SYS$QIO": func(t *testing.T, env *Environment, a *arena) uint32 {
		quotaFile(t, env)

		if _, found := env.Devices.Find("DUA0"); !found {
			defineTestDevice(env, "DUA0", iodev.DeviceClassDisk)
		}

		ch := assignCall(t, env, a, "DUA0", uint32(registers.User))
		fibd, _ := newFIB(a, 64, 0)

		r0, st, _ := diskQIO(t, env, a, ch, fnAccessOp, fibd, a.desc("TEST.DAT"))
		if r0 != ssNormal {
			return r0
		}

		return uint32(st)
	},
}

// ioAtLimit calls $QIO for a device of each kind. quotaLeft has turned
// resource wait mode off, so the call returns a status.
var ioAtLimit = map[quota]func(t *testing.T, env *Environment, a *arena) uint32{
	quotaBIOLM: func(t *testing.T, env *Environment, a *arena) uint32 {
		_, ch := crembx(t, env, a, 0, 0, 0, "")

		return mbxQIO(t, env, 5, ch, fnReadVBlk, a.alloc(8), 0, a.alloc(32), 32)
	},
	quotaDIOLM: func(t *testing.T, env *Environment, a *arena) uint32 {
		defineTestDevice(env, "DUA7", iodev.DeviceClassDisk)
		ch := assignCall(t, env, a, "DUA7", uint32(registers.User))

		return callQIO(t, env, qioArgs{channel: ch, function: ioCode("IO$_READLBLK"), p: [6]uint32{a.alloc(512), 512}})
	},
}

// bytesAtLimit calls a service of the registry so that it needs bytes
// of the job's byte limit.
var bytesAtLimit = map[string]func(t *testing.T, env *Environment, a *arena) uint32{
	"SYS$CREMBX": func(t *testing.T, env *Environment, a *arena) uint32 {
		r0, _ := crembx(t, env, a, 0, 0, 0, "")

		return r0
	},
	"SYS$QIO": func(t *testing.T, env *Environment, a *arena) uint32 {
		defineTestDevice(env, "TTA7", iodev.DeviceClassTT)
		ch := assignCall(t, env, a, "TTA7", uint32(registers.User))

		return callQIO(t, env, qioArgs{channel: ch, function: ioCode("IO$_WRITEVBLK"), p: [6]uint32{a.str("hi"), 2}})
	},
	"SYS$BRKTHRU": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysBrkthru, 0, a.desc("news"), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	},
}

// timerAtLimit calls a service of the registry so that it takes a timer
// queue entry.
var timerAtLimit = map[string]func(t *testing.T, env *Environment, a *arena) uint32{
	"SYS$SETIMR": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysSetimr, 1, a.quad(-36_000_000_000), 0, 9)
	},
	"SYS$SCHDWK": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysSchdwk, 0, 0, a.quad(-36_000_000_000), 0)
	},
	"SYS$ASCEFC": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysAscefc, 64, a.desc("QUOTA_EFC"), 0, 0)
	},
}

// astAtLimit calls a service of the registry so that it asks for an AST.
// Each is called in a process that has none left of ASTLM, and then in
// one that has.
var astAtLimit = map[string]func(t *testing.T, env *Environment, a *arena) uint32{
	"SYS$DCLAST": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysDclast, 0x4000, 0, 0)
	},
	"SYS$SETIMR": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysSetimr, 1, a.quad(-36_000_000_000), 0x4000, 9)
	},
	"SYS$SCHDWK": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysSchdwk, 0, 0, a.quad(-36_000_000_000), 0)
	},
	"SYS$QIO": func(t *testing.T, env *Environment, a *arena) uint32 {
		_, ch := crembx(t, env, a, 0, 0, 0, "")

		return mbxQIO(t, env, 5, ch, fnReadVBlk, a.alloc(8), 0x4000, a.alloc(32), 32)
	},
	"SYS$ENQ": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysEnq, 0, 5, a.alloc(24), 0, a.desc("QUOTA_TEST"), 0, 0x4000, 0, 0, 0, 0)
	},
	"SYS$GETLKI": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysGetlki, 0, a.long(0), a.items(), 0, 0x4000, 0, 0)
	},
	"SYS$UPDSEC": func(t *testing.T, env *Environment, a *arena) uint32 {
		inadr := a.alloc(8)

		return callLNM(t, env, serviceSysUpdsec, inadr, 0, 0, 0, 0, 0, 0x4000, 0)
	},
	"SYS$BRKTHRU": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysBrkthru, 0, a.desc("news"), 0, 0, 0, 0, 0, 0, 0, 0x4000, 0)
	},
	"SYS$GETDVI": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysGetdvi, 0, 0, a.desc("TT"), a.items(), 0, 0x4000, 0, 0)
	},
	"SYS$GETJPI": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysGetjpi, 0, 0, 0, a.items(), 0, 0x4000, 0)
	},
	"SYS$GETSYI": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysGetsyi, 0, 0, 0, a.items(), 0, 0x4000, 0)
	},
	"SYS$GETQUI": func(t *testing.T, env *Environment, a *arena) uint32 {
		return callLNM(t, env, serviceSysGetqui, 0, 1, 0, 0, 0, 0x4000, 0)
	},
	"SYS$SNDJBC": func(t *testing.T, env *Environment, a *arena) uint32 {
		sndjbc := func(env *Environment, argv []uint32) (uint32, error) { return serviceSysSndjbc(env, argv, false) }

		return callLNM(t, env, sndjbc, 0, 1, 0, 0, 0, 0x4000, 0)
	},
}

// TestQuotaChargesRegistry holds the registry of quota checks
// (quotacharge.go) and the code to each other: every check in the
// package's sources names a service and a quota that the registry has,
// every row of the registry has a check, and each service is refused
// with its row's status when the quota is used up, and not when it
// isn't.
func TestQuotaChargesRegistry(t *testing.T) {
	type key struct {
		service string
		quota   quota
	}

	rows := map[key]quotaCharge{}

	for _, c := range quotaCharges {
		k := key{c.service, c.quota}
		if _, dup := rows[k]; dup {
			t.Errorf("the registry has %s's %v twice", c.service, c.quota)
		}

		if c.status == 0 {
			t.Errorf("the registry's %s has no status for %v", c.service, c.quota)
		}

		rows[k] = c
	}

	// The checks in the sources.
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	checked := map[key]bool{}

	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		for _, m := range quotaCheckCall.FindAllStringSubmatch(string(src), -1) {
			k := key{m[2], checkQuota[m[1]]}
			if _, ok := rows[k]; !ok {
				t.Errorf("%s: %s(%q) has no row in quotaCharges", file, m[1], m[2])
			}

			checked[k] = true
		}

		// $QIO's check of its I/O limit names no service: it is $QIO's
		// alone, for whichever of the two limits the device's kind has.
		if strings.Contains(string(src), ".chargeIO(req)") {
			checked[key{"SYS$QIO", quotaBIOLM}] = true
			checked[key{"SYS$QIO", quotaDIOLM}] = true
		}

		// RMS asks through its context's hook, for $OPEN and $CREATE
		// alike, about the open file limit and a file's bytes.
		if strings.Contains(string(src), "FileQuota:       env.openFileQuota,") {
			for _, service := range []string{"SYS$OPEN", "SYS$CREATE"} {
				checked[key{service, quotaFILLM}] = true
				checked[key{service, quotaBYTLM}] = true
			}
		}
	}

	for k := range rows {
		if !checked[k] {
			t.Errorf("quotaCharges has %s's %v, and no service checks it", k.service, k.quota)
		}
	}

	// Each service at its limit, and under it.
	calls := map[quota]map[string]func(t *testing.T, env *Environment, a *arena) uint32{
		quotaASTLM: astAtLimit,
		quotaTQELM: timerAtLimit,
		quotaBYTLM: bytesAtLimit,
		quotaFILLM: fileAtLimit,
	}

	for _, c := range quotaCharges {
		call, ok := calls[c.quota][c.service]
		if file, isFile := fileAtLimit[c.service]; isFile && c.service != "SYS$QIO" {
			call, ok = file, true
		}

		if io, isIO := ioAtLimit[c.quota]; isIO {
			call, ok = io, true
		}

		if !ok {
			t.Errorf("no call of %s for %v", c.service, c.quota)

			continue
		}

		t.Run(c.service+"/"+c.quota.String(), func(t *testing.T) {
			env, _ := fixture()
			a := newArena(t, env)

			quotaLeft[c.quota](env, 0)
			wantR0(t, call(t, env, a), c.status)

			// With one left the service isn't refused for the quota.
			quotaLeft[c.quota](env, 1)

			if got := call(t, env, a); got == c.status {
				t.Errorf("R0 = %#x with one of %v left: refused", got, c.quota)
			}
		})
	}
}

// TestTimerChargesHeld: what holds a timer queue entry of the job, and
// what gives it back (quotause.go's outstandingTimers).
func TestTimerChargesHeld(t *testing.T) {
	env, _ := fixture()
	child := newSubprocess(t, env)
	a := newArena(t, env)
	limit := env.Process.Job.Pooled.TQELM

	want := func(what string, used uint32) {
		t.Helper()

		for _, e := range []*Environment{env, child} {
			if got := e.remainingTimers(); got != limit-used {
				t.Errorf("%s: process %X sees %d entries left, want %d", what, e.Process.PID, got, limit-used)
			}
		}
	}

	far := a.quad(-36_000_000_000)

	wantR0(t, callLNM(t, env, serviceSysSetimr, 1, far, 0, 7), ssNormal)
	want("a timer request", 1)

	wantR0(t, callLNM(t, env, serviceSysCantim, 7, 0), ssNormal)
	want("the request cancelled", 0)

	// A wakeup is an entry too, and an AST of the process that asked.
	wantR0(t, callLNM(t, env, serviceSysSchdwk, 0, 0, far, 0), ssNormal)
	want("a wakeup scheduled", 1)

	if got, limit := env.remainingASTs(), env.Process.ASTLimit; got != limit-1 {
		t.Errorf("a wakeup scheduled: %d ASTs left, want %d", got, limit-1)
	}

	wantR0(t, callLNM(t, env, serviceSysCanwak, 0, 0), ssNormal)
	want("the wakeup cancelled", 0)

	// A subprocess's timer is the job's.
	child.timers = append(child.timers, &timerRequest{expiry: ^uint64(0)})
	want("a subprocess's timer request", 1)

	child.timers = nil

	// A temporary cluster holds an entry until its last association
	// goes; a permanent one holds none.
	wantR0(t, callLNM(t, env, serviceSysAscefc, 64, a.desc("QUOTA_TEMP"), 0, 0), ssNormal)
	want("a temporary cluster", 1)

	wantR0(t, callLNM(t, env, serviceSysAscefc, 64, a.desc("QUOTA_TEMP"), 0, 0), ssNormal)
	want("the same cluster associated again", 1)

	wantR0(t, callLNM(t, env, serviceSysDacefc, 64), ssNormal)
	want("the cluster disassociated", 0)

	wantR0(t, callLNM(t, env, serviceSysAscefc, 96, a.desc("QUOTA_PERM"), 0, 1), ssNormal)
	want("a permanent cluster", 0)

	// $SETIMR stops at the limit.
	set := uint32(0)

	for ; set < limit+5; set++ {
		if st := callLNM(t, env, serviceSysSetimr, 1, far, 0, 100+set); st != ssNormal {
			wantR0(t, st, ssExQuota)

			break
		}
	}

	if set != limit {
		t.Errorf("%d timer requests made, want the limit, %d", set, limit)
	}
}

// TestASTChargesHeld: what holds one of the AST limit, and what gives it
// back (quotause.go's outstandingASTs).
func TestASTChargesHeld(t *testing.T) {
	env, _, a, tt := qioFixture(t, "")
	limit := env.Process.ASTLimit

	want := func(what string, used uint32) {
		t.Helper()

		if got := env.remainingASTs(); got != limit-used {
			t.Errorf("%s: %d ASTs left, want %d", what, got, limit-used)
		}
	}

	far := a.quad(-36_000_000_000)

	// The terminal's Ctrl/C and Ctrl/Y ASTs hold one each. $CANCEL gives
	// back the Ctrl/C AST's, and $DASSGN the Ctrl/Y AST's.
	enableAST(t, env, tt, fnCtrlCAST, 0x4000, 1, 0)
	enableAST(t, env, tt, fnCtrlYAST, 0x4000, 1, 0)
	want("a Ctrl/C AST and a Ctrl/Y AST enabled", 2)

	wantR0(t, callLNM(t, env, serviceSysCancel, tt), ssNormal)
	want("after $CANCEL", 1)

	wantR0(t, callLNM(t, env, serviceSysDassgn, tt), ssNormal)
	want("after $DASSGN", 0)

	// A scheduled wakeup is charged to the process that asked for it,
	// until $CANWAK.
	wantR0(t, callLNM(t, env, serviceSysSchdwk, 0, 0, far, 0), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysSchdwk, 0, 0, far, 0), ssNormal)
	want("two wakeups scheduled", 2)

	wantR0(t, callLNM(t, env, serviceSysCanwak, 0, 0), ssNormal)
	want("the wakeups cancelled", 0)

	// A mailbox's attention AST, until it is cancelled (p1 of 0) or
	// delivered.
	_, ch := crembx(t, env, a, 0, 0, 0, "")
	attn := func(fn, astadr uint32) uint32 {
		return callQIO(t, env, qioArgs{channel: ch, function: fn, p: [6]uint32{astadr}})
	}

	wantR0(t, attn(fnSetMode|ioModWrtAttn, 0x4000), ssNormal)
	want("a write attention AST enabled", 1)

	wantR0(t, attn(fnSetMode|ioModWrtAttn, 0x4000), ssNormal)
	want("the same request again, which replaces the first", 1)

	wantR0(t, attn(fnSetMode|ioModWrtAttn, 0), ssNormal)
	want("the request cancelled", 0)

	wantR0(t, attn(fnSetMode|ioModReadAttn, 0x4000), ssNormal)
	want("a read attention AST enabled", 1)

	wantR0(t, mbxQIO(t, env, 6, ch, fnWriteNow, 0, 0, a.str("hi"), 2), ssNormal)
	want("the message written: the AST is queued, still charged", 1)

	env.Process.ast.queue = nil
	want("the AST delivered", 0)

	// A lock's blocking AST holds nothing, as VMS 7.1 showed
	// (testdata/quo212's LK); its completion AST holds one until it is
	// delivered.
	lksb := a.alloc(24)

	wantR0(t, callLNM(t, env, serviceSysEnq, 0, 5, lksb, 0, a.desc("QUOTA_HELD"), 0, 0, 0, 0x5000, 0, 0), ssNormal)
	want("a lock granted with a blocking AST", 0)

	wantR0(t, callLNM(t, env, serviceSysDeq, a.readLong(lksb+4), 0, 0, 0), ssNormal)
	want("the lock dequeued", 0)

	// A lock with a completion AST alone: one, until the AST is
	// delivered.
	wantR0(t, callLNM(t, env, serviceSysEnq, 0, 5, lksb, 0, a.desc("QUOTA_HELD"), 0, 0x4000, 0, 0, 0, 0), ssNormal)
	want("a lock granted with a completion AST", 1)

	env.Process.ast.queue = nil
	want("the AST delivered", 0)
}

// TestDclastStopsAtTheLimit: a program that declares ASTs while they are
// disabled is refused at its ASTLM, so the queue can't grow without
// bound, and has its ASTs again once they are delivered.
func TestDclastStopsAtTheLimit(t *testing.T) {
	env, _ := fixture()
	limit := env.Process.ASTLimit

	env.Process.ast.enabled[registers.User] = false

	declared := uint32(0)

	for ; declared < limit+10; declared++ {
		if st := callLNM(t, env, serviceSysDclast, 0x4000, declared, 0); st != ssNormal {
			wantR0(t, st, ssExQuota)

			break
		}
	}

	if declared != limit {
		t.Errorf("%d ASTs declared, want the limit, %d", declared, limit)
	}

	if got := len(env.Process.ast.queue); uint32(got) != limit {
		t.Errorf("%d ASTs queued, want %d", got, limit)
	}

	// The system's own AST is queued regardless, and isn't charged.
	env.queueSystemAST(0x4000, 0, uint32(registers.Supervisor))

	if got := env.remainingASTs(); got != 0 {
		t.Errorf("%d ASTs left with the queue full, want 0", got)
	}
}

// TestQIOWaitsForItsLimit: with resource wait mode on, a $QIO past the
// buffered I/O limit doesn't return a status: the process waits for the
// resource (MWAIT, which SHOW SYSTEM shows as RWAST) until one of its
// requests completes, and then the request is made again.
func TestQIOWaitsForItsLimit(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	_, ch := crembx(t, env, a, 0, 0, 0, "")

	env.Process.BufferedIOLimit = 2

	read := func() (uint32, error) {
		return serviceSysQio(env, []uint32{5, ch, fnReadVBlk, a.alloc(8), 0, 0, a.alloc(32), 32, 0, 0, 0, 0})
	}

	for i := range 2 {
		if st, err := read(); st != ssNormal || err != nil {
			t.Fatalf("read %d: R0 = %#x, %v", i, st, err)
		}
	}

	if got := env.remainingBufferedIO(); got != 0 {
		t.Fatalf("%d left of BIOLM, want 0", got)
	}

	// The third waits.
	if _, err := read(); err != ErrWait {
		t.Fatalf("the read past the limit: %v, want a wait", err)
	}

	w := env.pendingWait
	if w == nil || w.state != sched.StateMWAIT || w.resource != sched.ResourceAST {
		t.Fatalf("the wait is %+v, want MWAIT for RSN$_ASTWAIT", w)
	}

	if w.over() {
		t.Error("the wait is over with nothing completed")
	}

	if got := len(env.pendingIO); got != 2 {
		t.Errorf("%d requests pending, want 2: the waiting request isn't queued", got)
	}

	// A message completes one read, and the wait is over. (The write is
	// a request too, so the test lends it one of the limit.)
	env.Process.BufferedIOLimit = 3
	wantR0(t, callQIO(t, env, qioArgs{channel: ch, function: fnWriteNow, p: [6]uint32{a.str("hi"), 2}}), ssNormal)
	env.Process.BufferedIOLimit = 2

	if !w.over() {
		t.Error("the wait isn't over after a read completed")
	}

	if st, err := read(); st != ssNormal || err != nil {
		t.Errorf("the read made again: R0 = %#x, %v", st, err)
	}

	// With resource wait mode off, the status.
	env.Process.ResourceWaitDisabled = true

	if st, err := read(); st != ssExQuota || err != nil {
		t.Errorf("with resource wait mode off: R0 = %#x, %v, want SS$_EXQUOTA", st, err)
	}
}

// TestByteChargesHeld: what takes bytes of the job's byte limit, and
// what gives them back (quotause.go's bytesOffLimit and
// outstandingBytes). The sizes are VMS 7.1's (testdata/quo212).
func TestByteChargesHeld(t *testing.T) {
	env, line, a, tt := drivenFixture(t)
	job := env.Process.Job
	job.Pooled.BYTLM = 32768

	want := func(what string, offLimit, held uint32) {
		t.Helper()

		if got := env.byteLimit(); got != 32768-offLimit {
			t.Errorf("%s: the limit is %d, want %d", what, got, 32768-offLimit)
		}

		if got := env.remainingBytes(); got != 32768-offLimit-held {
			t.Errorf("%s: %d bytes left, want %d", what, got, 32768-offLimit-held)
		}
	}

	want("a quiet process", 0, 0)

	// A temporary mailbox: its buffer quota and about 200 bytes, in
	// units of 64, from the limit and the count, until it is deleted.
	for _, c := range []struct{ bufquo, charge uint32 }{
		{16, 256}, {1000, 1216}, {0, 1280}, {2000, 2240}, {4000, 4224},
	} {
		st, ch := crembx(t, env, a, 0, 0, c.bufquo, "")
		wantR0(t, st, ssNormal)
		want(fmt.Sprintf("a mailbox of %d", c.bufquo), c.charge, 0)

		wantR0(t, callLNM(t, env, serviceSysDassgn, ch), ssNormal)
		want(fmt.Sprintf("the mailbox of %d deleted", c.bufquo), 0, 0)
	}

	// A logical name makes no difference, and a permanent mailbox
	// charges nothing.
	st, named := crembx(t, env, a, 0, 0, 2000, "QUOTA_MBX")
	wantR0(t, st, ssNormal)
	want("a named mailbox", 2240, 0)
	wantR0(t, callLNM(t, env, serviceSysDassgn, named), ssNormal)

	st, _ = crembx(t, env, a, 1, 0, 2000, "QUOTA_PERMANENT")
	wantR0(t, st, ssNormal)
	want("a permanent mailbox", 0, 0)

	// The charge is the job's: a subprocess sees it, and its own mailbox
	// is charged to the same limit. The creator's job pays until the
	// mailbox is deleted, though the creator has no channel left.
	child := newSubprocess(t, env)

	st, mine := crembx(t, env, a, 0, 0, 1000, "QUOTA_SHARED")
	wantR0(t, st, ssNormal)

	if got := child.remainingBytes(); got != 32768-1216 {
		t.Errorf("the subprocess has %d bytes left, want %d", got, 32768-1216)
	}

	ca := newArena(t, child)
	st, theirs := crembx(t, child, ca, 0, 0, 0, "QUOTA_SHARED")
	wantR0(t, st, ssNormal)
	want("a second channel to the mailbox", 1216, 0)

	wantR0(t, callLNM(t, env, serviceSysDassgn, mine), ssNormal)
	want("the creator's channel gone", 1216, 0)

	wantR0(t, callLNM(t, child, serviceSysDassgn, theirs), ssNormal)
	want("the last channel gone", 0, 0)

	// A file takes its window's bytes from the limit and the count.
	slot := env.files.Alloc(&rms.FileHandle{})
	want("a file open", openFileBytes, 0)
	env.files.Release(slot)
	want("the file closed", 0, 0)

	// A read of the terminal holds its transfer's bytes while it waits,
	// from the count only.
	buf := a.alloc(300)
	wantR0(t, callQIO(t, env, qioArgs{channel: tt, function: fnReadVBlk, p: [6]uint32{buf, 300}}), ssNormal)
	want("a terminal read waiting", 0, 300)

	line.Feed("yes\r")
	env.pollEvents()
	want("the read completed", 0, 0)

	wantR0(t, callQIO(t, env, qioArgs{channel: tt, function: fnReadVBlk, p: [6]uint32{buf, 300}}), ssNormal)
	want("a second read waiting", 0, 300)
	wantR0(t, callLNM(t, env, serviceSysCancel, tt), ssNormal)
	want("the read cancelled", 0, 0)

	// A write completes inside the call and holds nothing.
	wantR0(t, callQIO(t, env, qioArgs{channel: tt, function: ioCode("IO$_WRITEVBLK"), p: [6]uint32{a.str("hello"), 5}}), ssNormal)
	want("a write", 0, 0)
}

// TestCrembxStopsAtTheByteLimit: a job creates temporary mailboxes until
// its byte limit has no room for one more and the reserve, and the
// refusal is SS$_EXBYTLM. VMS 7.1 created seven mailboxes of 4,000 bytes
// with 32,576 bytes to start with (testdata/quo212, the case LM).
func TestCrembxStopsAtTheByteLimit(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	env.Process.Job.Pooled.BYTLM = 32576

	made := 0

	for ; made < 20; made++ {
		st, _ := crembx(t, env, a, 0, 0, 4000, "")
		if st != ssNormal {
			wantR0(t, st, ssExBytLm)

			break
		}
	}

	if made != 7 {
		t.Errorf("%d mailboxes created, want 7", made)
	}

	if got, want := env.remainingBytes(), uint32(32576-7*4224); got != want {
		t.Errorf("%d bytes left, want %d", got, want)
	}

	if env.byteLimit() != env.remainingBytes() {
		t.Errorf("the limit is %d and the count %d: a mailbox takes both", env.byteLimit(), env.remainingBytes())
	}
}

// TestQIOWaitsForBytes: a terminal transfer that the job hasn't the
// bytes for waits for the job's quota, and is made again when the bytes
// are back. With resource wait mode off, or a transfer larger than the
// whole limit, the status is SS$_EXQUOTA.
func TestQIOWaitsForBytes(t *testing.T) {
	env, line, a, tt := drivenFixture(t)
	env.Process.Job.Pooled.BYTLM = 2000

	// A read that waits holds 1,000 of the 2,000.
	buf, text := a.alloc(1000), a.alloc(2100)
	wantR0(t, callQIO(t, env, qioArgs{channel: tt, function: fnReadVBlk, p: [6]uint32{buf, 1000}}), ssNormal)

	write := func(n uint32) (uint32, error) {
		return serviceSysQio(env, []uint32{0, tt, ioCode("IO$_WRITEVBLK"), 0, 0, 0, text, n, 0, 0, 0, 0})
	}

	if st, err := write(900); st != ssNormal || err != nil {
		t.Fatalf("a write within the count: R0 = %#x, %v", st, err)
	}

	if _, err := write(1200); err != ErrWait {
		t.Fatalf("a write past the count: %v, want a wait", err)
	}

	w := env.pendingWait
	if w == nil || w.state != sched.StateMWAIT || w.resource != sched.ResourceJobQuota {
		t.Fatalf("the wait is %+v, want MWAIT for RSN$_JQUOTA", w)
	}

	if w.over() {
		t.Error("the wait is over with nothing given back")
	}

	// A transfer larger than the whole limit can never be made.
	if st, err := write(2100); st != ssExQuota || err != nil {
		t.Errorf("a write larger than the limit: R0 = %#x, %v; want SS$_EXQUOTA", st, err)
	}

	// The read's completion gives its bytes back.
	line.Feed("yes\r")
	env.pollEvents()

	if !w.over() {
		t.Error("the wait isn't over with the read completed")
	}

	if st, err := write(1200); st != ssNormal || err != nil {
		t.Errorf("the write made again: R0 = %#x, %v", st, err)
	}

	// With resource wait mode off, the status.
	wantR0(t, callQIO(t, env, qioArgs{channel: tt, function: fnReadVBlk, p: [6]uint32{buf, 1000}}), ssNormal)

	env.Process.ResourceWaitDisabled = true

	if st, err := write(1200); st != ssExQuota || err != nil {
		t.Errorf("a write past the count, the mode off: R0 = %#x, %v; want SS$_EXQUOTA", st, err)
	}

	if st, err := write(900); st != ssNormal || err != nil {
		t.Errorf("a write within the count, the mode off: R0 = %#x, %v", st, err)
	}
}

// TestFileChargesHeld: what counts as one of the job's open files, and
// what the job's open file limit refuses (quotause.go's
// outstandingFiles, chargeFile). VMS 7.1's $OPEN past the limit was
// RMS$_ACC with SS$_EXQUOTA in the STV, and each open file took 192
// bytes of the byte limit (testdata/quo212, the cases FI and LF).
func TestFileChargesHeld(t *testing.T) {
	env, _ := fixture()
	job := env.Process.Job
	job.Pooled.FILLM, job.Pooled.BYTLM = 4, 32768

	want := func(what string, files uint32) {
		t.Helper()

		if got := env.remainingFiles(); got != 4-files {
			t.Errorf("%s: %d files left, want %d", what, got, 4-files)
		}

		if got, want := env.remainingBytes(), 32768-files*openFileBytes; got != want {
			t.Errorf("%s: %d bytes left, want %d", what, got, want)
		}

		if env.byteLimit() != env.remainingBytes() {
			t.Errorf("%s: the limit is %d and the count %d: a file takes both", what, env.byteLimit(), env.remainingBytes())
		}
	}

	quotaFile(t, env)
	want("nothing open", 0)

	// The image's file is one, until the image is run down. A known
	// image's isn't the process's.
	wantR0(t, env.StartImage("DUA0:[000000]PROGRAM.EXE;1"), 0)
	want("an image running", 1)

	// DCL's entry for its command procedures is one, though a stream.
	entry, err := env.AddPermanentStream(&rms.RecordStream{}, 0, rms.PermanentOptions{File: true})
	if err != nil {
		t.Fatal(err)
	}

	want("in a command procedure", 2)

	// A stream that isn't a file (a mailbox, the null device) is none.
	other, err := env.AddPermanentStream(&rms.RecordStream{}, 0, rms.PermanentOptions{})
	if err != nil {
		t.Fatal(err)
	}

	want("a stream that is no file", 2)

	// $OPEN takes one each time, to the limit.
	fabs := []uint32{0x2000, 0x2200, 0x2400}

	open := func(fab uint32) uint32 {
		t.Helper()
		newDiskFAB(t, env, fab, fab+0x100, testFacGet)
		putByte(t, env, fab+vmsdef.Symbols["FAB$B_SHR"], byte(vmsdef.Symbols["FAB$M_SHRGET"]))

		return callService(t, env, testPCSysOpen, quotaArgList, []uint32{fab})
	}

	for i, fab := range fabs[:2] {
		if r0 := open(fab); !rmsSuccess(r0) {
			t.Fatalf("$OPEN %d: %#x", i+1, r0)
		}
	}

	want("two files open", 4)

	wantR0(t, open(fabs[2]), vmsdef.Symbols["RMS$_ACC"])

	if stv, _ := env.mem.LoadLongword(env.cpu, fabs[2]+vmsdef.Symbols["FAB$L_STV"]); stv != ssExQuota {
		t.Errorf("the refused $OPEN's STV = %#x, want SS$_EXQUOTA", stv)
	}

	// No image can start either.
	sub := newSubprocess(t, env)
	wantR0(t, sub.StartImage("DUA0:[000000]OTHER.EXE;1"), ssExQuota)

	if sub.Process.ImageName != "" {
		t.Errorf("the refused image is named %q", sub.Process.ImageName)
	}

	// $CLOSE gives one back, and the $OPEN goes through.
	if r0 := callService(t, env, testPCSysClose, quotaArgList, []uint32{fabs[1]}); !rmsSuccess(r0) {
		t.Fatalf("$CLOSE: %#x", r0)
	}

	want("one closed", 3)

	if r0 := open(fabs[2]); !rmsSuccess(r0) {
		t.Errorf("$OPEN after the close: %#x", r0)
	}

	// Image rundown closes the image's files and gives its own back; the
	// process-permanent entries stay until they are closed.
	env.ImageRundown()
	want("the image run down", 1)

	_ = other

	if _, err := env.files.ClosePermanent(entry.IFI()); err != nil {
		t.Fatal(err)
	}

	want("the procedure done", 0)

	// A file's 192 bytes: a job without them can't open one. The status
	// is govax's choice.
	job.Pooled.BYTLM = 100
	wantR0(t, open(fabs[0]), vmsdef.Symbols["RMS$_ACC"])

	if stv, _ := env.mem.LoadLongword(env.cpu, fabs[0]+vmsdef.Symbols["FAB$L_STV"]); stv != ssExBytLm {
		t.Errorf("the STV of the $OPEN without bytes = %#x, want SS$_EXBYTLM", stv)
	}
}

// TestChannelFileCounts: a file that a program accesses on a channel
// itself (IO$_ACCESS with IO$M_ACCESS) is one of the job's open files
// until the channel deaccesses it or is deassigned.
func TestChannelFileCounts(t *testing.T) {
	env, a, ch := diskFixture(t, true)
	limit := env.Process.Job.Pooled.FILLM

	access := func(ch uint32) {
		t.Helper()

		fibd, _ := newFIB(a, 64, 0)
		if r0, st, _ := diskQIO(t, env, a, ch, fnAccessOp, fibd, a.desc("data.bin")); r0 != ssNormal || st != ssNormal {
			t.Fatalf("IO$_ACCESS = %#x, IOSB %#x", r0, st)
		}
	}

	access(ch)

	if got := env.remainingFiles(); got != limit-1 {
		t.Errorf("%d files left with one accessed, want %d", got, limit-1)
	}

	if r0, st, _ := diskQIO(t, env, a, ch, vmsdef.Symbols["IO$_DEACCESS"]); r0 != ssNormal || st != ssNormal {
		t.Fatalf("IO$_DEACCESS = %#x, IOSB %#x", r0, st)
	}

	if got := env.remainingFiles(); got != limit {
		t.Errorf("%d files left after the deaccess, want %d", got, limit)
	}

	// $DASSGN gives the file back too.
	access(ch)
	wantR0(t, callLNM(t, env, serviceSysDassgn, ch), ssNormal)

	if got := env.remainingFiles(); got != limit {
		t.Errorf("%d files left after $DASSGN, want %d", got, limit)
	}
}

// TestCPULimitEndsAnyProcess: a process that has used its CPU limit is
// ended with SS$_EXCPUTIM whether or not it runs a batch job, and one
// with no limit runs on. Process 1, the console's, isn't ended.
func TestCPULimitEndsAnyProcess(t *testing.T) {
	parent, run, _ := meteredFixture()
	withScheduler(parent)

	sys := parent.System
	child := newProcess(t, parent)

	sys.SetCurrent(child)
	run(500)
	sys.accountTime()
	sys.checkCPULimit()

	if child.deletePending {
		t.Fatal("a process with no CPU limit was ended")
	}

	child.Process.CPULimit = 600
	sys.checkCPULimit()

	if child.deletePending {
		t.Fatalf("the process was ended at %d of its 600", child.cpuTime/cpuQuotaUnit)
	}

	run(100)
	sys.accountTime()
	sys.checkCPULimit()

	if !child.deletePending || child.Process.ExitStatus != ssExcpuTim {
		t.Errorf("at its limit: delete pending %v, final status %#x; want it ended with SS$_EXCPUTIM",
			child.deletePending, child.Process.ExitStatus)
	}

	// Process 1 runs on.
	sys.SetCurrent(parent)
	parent.Process.CPULimit = 10
	run(50)
	sys.accountTime()
	sys.checkCPULimit()

	if parent.deletePending {
		t.Error("process 1 was ended at its CPU limit")
	}
}

// TestJobTableQuota: a job's logical name table has the job's JTQUOTA.
// The names in it are charged, and one past the quota is
// SS$_EXLNMQUOTA.
func TestJobTableQuota(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)

	env.Process.Job.Pooled.JTQUOTA = 256
	env.setJobTableQuota()

	define := func(name, value string) uint32 {
		t.Helper()

		list := a.items(item{code: lnmString, buflen: uint16(len(value)), buf: a.str(value)})

		return callLNM(t, env, serviceSysCrelnm, 0, a.desc("LNM$JOB"), a.desc(name), 0, list)
	}

	// Each of these is 64 bytes by govax's count: three fit, and a
	// fourth, with the 64 that are left, does too. A fifth doesn't.
	for _, name := range []string{"QUOTA_A", "QUOTA_B", "QUOTA_C", "QUOTA_D"} {
		wantR0(t, define(name, "DUA0:[DIRECTORY]"), ssNormal)
	}

	wantR0(t, define("QUOTA_E", "DUA0:[DIRECTORY]"), vmsdef.Symbols["SS$_EXLNMQUOTA"])

	// A name deleted gives its bytes back.
	wantR0(t, callLNM(t, env, serviceSysDellnm, a.desc("LNM$JOB"), a.desc("QUOTA_A"), 0), ssNormal)
	wantR0(t, define("QUOTA_E", "DUA0:[DIRECTORY]"), ssNormal)
}

// TestLoginCPULimit: a login gives its process the account's CPU time
// limit, and a batch job's is its own or its queue's, held to the
// queue's maximum, or else to the account's.
func TestLoginCPULimit(t *testing.T) {
	env, _ := fixture()

	acct := SystemAccount()
	acct.CPUTIME = 6000
	env.System.Sysgen.LoginQuotas(env.Process, acct)

	if got := env.Process.CPULimit; got != 6000 {
		t.Errorf("a login's CPU limit is %d, want the account's 6000", got)
	}

	const infinite = jobqueue.CPUInfinite

	for _, tt := range []struct {
		job, def, maximum jobqueue.CPUTime
		account, want     uint32
	}{
		{0, 0, 0, 0, 0},              // nobody names a limit
		{0, 0, 0, 6000, 6000},        // the account's
		{500, 0, 0, 6000, 500},       // the job's, the smaller
		{9000, 0, 0, 6000, 6000},     // the account's, the smaller
		{infinite, 0, 0, 6000, 6000}, // INFINITE is still the account's
		{0, 300, 0, 6000, 300},       // the queue's default
		{9000, 0, 1000, 6000, 1000},  // the queue's maximum
		{0, 0, 1000, 0, 1000},
		{infinite, 0, 1000, 6000, 1000},
		{200, 0, 1000, 100, 200}, // a queue with a maximum decides
	} {
		j := &jobqueue.Job{CPUTime: tt.job}
		q := &jobqueue.Queue{CPUDefault: tt.def, CPUMaximum: tt.maximum}

		if got := batchCPULimit(j, q, tt.account); got != tt.want {
			t.Errorf("job %d, default %d, maximum %d, account %d: limit %d, want %d",
				tt.job, tt.def, tt.maximum, tt.account, got, tt.want)
		}
	}
}
