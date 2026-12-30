package corevms

import (
	"strings"
	"testing"
)

// TestMessageMask checks the mask itself: all four fields for a new
// process, only the four bits kept, and an Environment with no process.
func TestMessageMask(t *testing.T) {
	env, _ := fixture()

	if got := env.MessageMask(); got != 15 {
		t.Errorf("a new process's mask is %d, want 15", got)
	}

	env.SetMessageMask(0xFFFFFFF5)

	if got := env.MessageMask(); got != 5 {
		t.Errorf("the mask is %d, want 5", got)
	}

	env.SetMessageMask(0)

	if got := env.MessageMask(); got != 0 {
		t.Errorf("the mask is %d, want 0", got)
	}

	var none *Environment

	none.SetMessageMask(1)

	if got := none.MessageMask(); got != 15 {
		t.Errorf("with no Environment the mask is %d, want 15", got)
	}

	if got, want := none.ShapeMessage("%A-E-B, c\n"), "%A-E-B, c\n"; got != want {
		t.Errorf("with no Environment ShapeMessage gave %q", got)
	}
}

// TestGetmsgMessageMask checks that $GETMSG with flags of 0 returns the
// fields of the process's mask, and with flags of its own those fields,
// as VMS 7.1 did (testdata/msg214b's Q01 to Q08, the G lines).
func TestGetmsgMessageMask(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)

	for _, c := range []struct {
		mask uint32
		want string
	}{
		{15, "%SYSTEM-F-DUPLNAM, duplicate name"},
		{7, "%F-DUPLNAM, duplicate name"},
		{11, "%SYSTEM-DUPLNAM, duplicate name"},
		{13, "%SYSTEM-F, duplicate name"},
		{14, "%SYSTEM-F-DUPLNAM"},
		{1, "duplicate name"}, // $GETMSG returns the text as it is written
		{0, ""},
		{5, "%F, duplicate name"},
		{2, "%DUPLNAM"},
	} {
		env.SetMessageMask(c.mask)

		got, _, r0 := getmsg(t, env, a, testSSDuplnam, 0)
		if got != c.want || r0 != ssNormal {
			t.Errorf("mask %d: $GETMSG with no flags = %q, %#x; want %q", c.mask, got, r0, c.want)
		}

		got, _, r0 = getmsg(t, env, a, testSSDuplnam, 15)
		if want := "%SYSTEM-F-DUPLNAM, duplicate name"; got != want || r0 != ssNormal {
			t.Errorf("mask %d: $GETMSG with flags 15 = %q, %#x; want %q", c.mask, got, r0, want)
		}
	}
}

// TestPutmsgMessageMask checks $PUTMSG's lines under each mask: a vector
// with no flags has the mask's fields, a later line begins with "-" only
// beside its facility, the text alone has a capital, and a line with no
// field is not written (testdata/msg214b's Q01 to Q08).
func TestPutmsgMessageMask(t *testing.T) {
	env, out := fixture()
	a := newArena(t, env)

	for _, c := range []struct {
		mask uint32
		want string
	}{
		{15, "%SYSTEM-F-ABORT, abort\n-RMS-E-FNF, file not found\n"},
		{7, "%F-ABORT, abort\n%E-FNF, file not found\n"},
		{11, "%SYSTEM-ABORT, abort\n-RMS-FNF, file not found\n"},
		{13, "%SYSTEM-F, abort\n-RMS-E, file not found\n"},
		{14, "%SYSTEM-F-ABORT\n-RMS-E-FNF\n"},
		{1, "Abort\nFile not found\n"},
		{0, ""},
		{5, "%F, abort\n%E, file not found\n"},
		{2, "%ABORT\n%FNF\n"},
		{8, "%SYSTEM\n-RMS\n"},
	} {
		env.SetMessageMask(c.mask)
		out.Reset()

		wantR0(t, callLNM(t, env, serviceSysPutmsg, a.msgvec(0, testSSAbort, testRMSFnf, 0), 0, 0, 0), ssNormal)

		if got := out.String(); got != c.want {
			t.Errorf("mask %d: $PUTMSG wrote %q, want %q", c.mask, got, c.want)
		}

		// A vector with flags of its own is written with those.
		out.Reset()

		wantR0(t, callLNM(t, env, serviceSysPutmsg, a.msgvec(15, testSSAbort, testRMSFnf, 0), 0, 0, 0), ssNormal)

		if got, want := out.String(), "%SYSTEM-F-ABORT, abort\n-RMS-E-FNF, file not found\n"; got != want {
			t.Errorf("mask %d: $PUTMSG with flags 15 wrote %q, want %q", c.mask, got, want)
		}
	}

	// A zero condition value after the first message is still passed
	// over when the first message's line was not written.
	env.SetMessageMask(0)
	out.Reset()

	wantR0(t, callLNM(t, env, serviceSysPutmsg, a.msgvec(0, testSSAbort, 0, 0), 0, 0, 0), ssNormal)

	if got := out.String(); got != "" {
		t.Errorf("with no field $PUTMSG wrote %q", got)
	}
}

// TestSignalMessageMask checks that the message of a signal, and the
// first line of a traceback, have the mask's fields, and that StatusText
// has every field whatever the mask.
func TestSignalMessageMask(t *testing.T) {
	env, _ := fixture()

	env.SetMessageMask(7)

	// A signal array: the condition, then the PC and the PSL.
	lines := env.signalMessage([]uint32{testSSDuplnam, 0x200, 0x03C00000})
	if got, want := strings.Join(lines, "|"), "%F-DUPLNAM, duplicate name"; got != want {
		t.Errorf("the signal's message is %q, want %q", got, want)
	}

	if got, want := env.StatusText(testSSDuplnam), "%SYSTEM-F-DUPLNAM, duplicate name"; got != want {
		t.Errorf("StatusText is %q, want %q", got, want)
	}

	if got, want := env.ShapeMessage("%TRACE-F-TRACEBACK, symbolic stack dump follows"),
		"%F-TRACEBACK, symbolic stack dump follows"; got != want {
		t.Errorf("the traceback's line is %q, want %q", got, want)
	}
}
