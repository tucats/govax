package corevms

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
)

// jpiByCode asks $GETJPI for the longword item called name, by its code.
func jpiByCode(t *testing.T, env *Environment, a *arena, name string) uint32 {
	t.Helper()

	buf := a.alloc(4)
	wantR0(t, getjpi(t, env, 0, 0, 0, a.items(item{code: jpiCode(t, name), buflen: 4, buf: buf}), 0), ssNormal)

	return a.readLong(buf)
}

// TestQuotaCounts: $GETJPI's count items are each quota's limit less
// what is outstanding (quotause.go), and a quiet process has all of each.
func TestQuotaCounts(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	p := env.Process

	counts := func() map[string]uint32 {
		t.Helper()

		got := map[string]uint32{}
		for _, name := range []string{"ASTCNT", "BIOCNT", "DIOCNT", "BYTCNT", "BYTLM", "FILCNT", "TQCNT"} {
			got[name] = jpiByCode(t, env, a, "JPI$_"+name)
		}

		return got
	}

	quiet := map[string]uint32{
		"ASTCNT": p.ASTLimit, "BIOCNT": p.BufferedIOLimit, "DIOCNT": p.DirectIOLimit,
		"BYTCNT": p.Job.Pooled.BYTLM, "BYTLM": p.Job.Pooled.BYTLM,
		"FILCNT": p.Job.Pooled.FILLM, "TQCNT": p.Job.Pooled.TQELM,
	}

	check := func(what string, used map[string]uint32) {
		t.Helper()

		got := counts()
		for name, limit := range quiet {
			if want := limit - used[name]; got[name] != want {
				t.Errorf("%s: JPI$_%s = %d, want %d", what, name, got[name], want)
			}
		}
	}

	check("a quiet process", nil)

	// An AST that the system queues isn't charged; one a service queues
	// is, until it is delivered.
	env.queueSystemAST(0x4000, 0, uint32(registers.Supervisor))
	check("a system AST queued", nil)

	env.queueAST(0x4000, 0, uint32(registers.User))
	check("a program's AST queued", map[string]uint32{"ASTCNT": 1})

	p.ast.queue = nil

	// Timers: each $SETIMR request is a timer queue entry, and one with
	// an AST is an AST too. A scheduled wakeup is neither here.
	env.timers = append(env.timers,
		&timerRequest{expiry: ^uint64(0), astadr: 0x5000},
		&timerRequest{expiry: ^uint64(0)},
		&timerRequest{expiry: ^uint64(0), wake: true},
	)
	check("three timer requests", map[string]uint32{"ASTCNT": 1, "TQCNT": 2})

	env.timers = nil

	// A temporary mailbox takes its bytes from the limit and the count.
	// A read of the empty mailbox pends: a buffered request, and its
	// AST, and no bytes.
	_, ch := crembx(t, env, a, 0, 0, 0, "")
	iosb, buf := a.alloc(8), a.alloc(32)
	mbx := mailboxCharge(defaultMailboxBufQuo)

	check("a temporary mailbox", map[string]uint32{"BYTCNT": mbx, "BYTLM": mbx})

	wantR0(t, mbxQIO(t, env, 5, ch, fnReadVBlk, iosb, 0x4000, buf, 32), ssNormal)
	check("a pending read with an AST", map[string]uint32{"ASTCNT": 1, "BIOCNT": 1, "BYTCNT": mbx, "BYTLM": mbx})

	// The write that completes it queues the read's AST: still charged,
	// and the request is no longer outstanding.
	wantR0(t, mbxQIO(t, env, 6, ch, fnWriteNow, 0, 0, a.str("hi"), 2), ssNormal)
	check("the read completed, its AST queued", map[string]uint32{"ASTCNT": 1, "BYTCNT": mbx, "BYTLM": mbx})

	p.ast.queue = nil

	// The mailbox's deletion gives its bytes back.
	wantR0(t, callLNM(t, env, serviceSysDassgn, ch), ssNormal)
	check("the mailbox deleted", nil)

	// Files: each of an image's files counts, and takes its window's
	// bytes; the terminal doesn't. (rms's TestOpenFiles has the
	// process-permanent ones.)
	env.files.Alloc(&rms.FileHandle{})
	env.files.Alloc(&rms.FileHandle{})
	env.files.Alloc(&rms.FileHandle{Console: &bytes.Buffer{}})

	check("two files and the terminal open", map[string]uint32{
		"FILCNT": 2, "BYTCNT": 2 * openFileBytes, "BYTLM": 2 * openFileBytes,
	})
}

// TestQuotaCountsOfAJob: the pooled counts are the job's. A subprocess's
// timers and files count against what its creator has left, and a file
// that both have open (a borrowed stream) is one file.
func TestQuotaCountsOfAJob(t *testing.T) {
	env, _ := fixture()
	child := newSubprocess(t, env)

	shared := &rms.FileHandle{}
	env.files.Alloc(shared)
	child.files.Alloc(shared)
	child.files.Alloc(&rms.FileHandle{})

	child.timers = append(child.timers, &timerRequest{expiry: ^uint64(0)})

	job := env.Process.Job.Pooled

	for _, e := range []*Environment{env, child} {
		if got, want := e.remainingFiles(), job.FILLM-2; got != want {
			t.Errorf("process %X: %d files left, want %d", e.Process.PID, got, want)
		}

		if got, want := e.remainingTimers(), job.TQELM-1; got != want {
			t.Errorf("process %X: %d timer entries left, want %d", e.Process.PID, got, want)
		}
	}

	// The I/O and AST limits are each process's own.
	child.queueAST(0x4000, 0, uint32(registers.User))

	if got := env.remainingASTs(); got != env.Process.ASTLimit {
		t.Errorf("the creator has %d ASTs left, want all %d", got, env.Process.ASTLimit)
	}

	if got := child.remainingASTs(); got != child.Process.ASTLimit-1 {
		t.Errorf("the subprocess has %d ASTs left, want %d", got, child.Process.ASTLimit-1)
	}
}
