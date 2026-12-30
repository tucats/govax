package corevms

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/registers"
)

// quotaCheckCall matches a service's check of a quota in the sources:
// env.chargeAST("SYS$NAME"), and the other quotas' functions.
var quotaCheckCall = regexp.MustCompile(`\.(chargeAST|chargeTimer)\("(SYS\$[A-Z_]+)"\)`)

// checkQuota is the quota that each check function asks about.
var checkQuota = map[string]quota{"chargeAST": quotaASTLM, "chargeTimer": quotaTQELM}

// quotaLeft sets what is left of a quota in env's process to n, 0 or 1,
// by holding one of the resource and setting the limit beside it.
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
	}

	for _, c := range quotaCharges {
		call, ok := calls[c.quota][c.service]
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
