package rms

import "testing"

// timedGetFixture is consoleGetFixture's RAB with RAB$V_TMO and a
// RAB$B_TMO of seconds, its terminal waits the stand-ins a test gives:
// await sees each read the $GET asks for, and expire answers whether
// its time ran out.
func timedGetFixture(t *testing.T, typed string, seconds byte, expire func(maxLen int) ([]byte, bool)) (*createFixture, *[]TerminalRead) {
	t.Helper()

	f, _ := consoleGetFixture(t, typed, "> ", 80)
	putLongwordAt(t, f.ctx, testRabAddr+rabROP, ropPMT|ropTMO)
	putByte(t, f.ctx, testRabAddr+rabTMO, seconds)

	reads := &[]TerminalRead{}
	f.ctx.AwaitTerminal = func(read TerminalRead) error {
		*reads = append(*reads, read)

		return nil
	}
	f.ctx.TerminalDone = func() {}
	f.ctx.ExpireTerminal = expire

	return f, reads
}

// TestSysGet_timedOut: a terminal $GET with RAB$V_TMO asks for a read
// timed by RAB$B_TMO's seconds, and when its time ran out returns
// RMS$_TMO with what was typed as its record: RAB$W_RSZ "always reports
// the amount of data returned" (RMS Reference, $GET).
func TestSysGet_timedOut(t *testing.T) {
	f, reads := timedGetFixture(t, "", 7, func(maxLen int) ([]byte, bool) {
		return []byte("ab"), true
	})

	r0, err := SysGet(f.ctx, []uint32{testRabAddr})
	if err != nil || r0 != rmsTimedOut {
		t.Fatalf("SYS$GET = %#x, %v; want RMS$_TMO", r0, err)
	}

	want := TerminalRead{MaxLen: 80, Prompt: "> ", Timed: true, TimeLimit: 7}
	if len(*reads) != 1 || (*reads)[0] != want {
		t.Errorf("reads asked for %+v, want [%+v]", *reads, want)
	}

	if got := readLongword(t, f.ctx, testRabAddr+rabSTS); got != rmsTimedOut {
		t.Errorf("RAB$L_STS = %#x, want RMS$_TMO", got)
	}

	if n := readWord(t, f.ctx, testRabAddr+rabRSZ); n != 2 {
		t.Fatalf("RAB$W_RSZ = %d, want 2", n)
	}

	got := string([]byte{readByte(t, f.ctx, testUserBufAddr), readByte(t, f.ctx, testUserBufAddr+1)})
	if got != "ab" {
		t.Errorf("the buffer %q, want ab", got)
	}
}

// TestSysGet_timedInTime: a timed $GET whose line came in time reads it
// as any other.
func TestSysGet_timedInTime(t *testing.T) {
	f, _ := timedGetFixture(t, "line\r", 3, func(int) ([]byte, bool) { return nil, false })

	if r0, got := consoleGet(t, f); r0 != rmsNormal || got != "line" {
		t.Errorf("SYS$GET = %#x, %q; want RMS$_NORMAL, line", r0, got)
	}
}

// TestSysGet_tmoWithoutBit: RAB$B_TMO without RAB$V_TMO is no limit.
func TestSysGet_tmoWithoutBit(t *testing.T) {
	f, reads := timedGetFixture(t, "line\r", 3, func(int) ([]byte, bool) {
		t.Error("an untimed read was asked whether it expired")

		return nil, false
	})
	putLongwordAt(t, f.ctx, testRabAddr+rabROP, ropPMT)

	if r0, got := consoleGet(t, f); r0 != rmsNormal || got != "line" {
		t.Errorf("SYS$GET = %#x, %q; want RMS$_NORMAL, line", r0, got)
	}

	if len(*reads) != 1 || (*reads)[0].Timed {
		t.Errorf("reads asked for %+v, want one untimed", *reads)
	}
}

