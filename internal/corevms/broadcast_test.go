package corevms

import (
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
)

// brkthruIOSB is a $BRKTHRU I/O status block: its status, the terminals
// sent to, the terminals timed out, and the terminals that refused it.
func brkthruIOSB(a *arena, iosb uint32) (status, sent, timedOut, refused uint16) {
	first, second := a.readLong(iosb), a.readLong(iosb+4)

	return uint16(first), uint16(first >> 16), uint16(second), uint16(second >> 16)
}

// TestBroadcast_midLine: a broadcast that comes while a line is being
// typed at a driven terminal goes out at once, on a row of its own, and
// the prompt and the line are written again after it (IO$M_REFRESH), as
// the probe's B09 showed; with BRK$M_NOREFRESH the line isn't.
func TestBroadcast_midLine(t *testing.T) {
	f := newOutputFixture(t)
	iosb := f.a.alloc(8)

	f.read(t, "$ ")
	f.line.Feed(`W "half`)
	f.line.TakeOutput()

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, f.a.desc("news"), 0, 0, iosb), ssNormal)

	if got := f.line.TakeOutput(); got != "\r\nnews\r\n$ W \"half" {
		t.Errorf("output %q, want the message on its own row and the line again", got)
	}

	if st, sent, _, refused := brkthruIOSB(f.a, iosb); st != uint16(ssNormal) || sent != 1 || refused != 0 {
		t.Errorf("IOSB %d, sent %d, refused %d", st, sent, refused)
	}

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, f.a.desc("quiet"), 0, 0, iosb, 0, brkNoRefresh), ssNormal)

	if got := f.line.TakeOutput(); got != "\r\nquiet\r" {
		t.Errorf("BRK$M_NOREFRESH: output %q, want no line again", got)
	}
}

// TestBroadcast_refused: a terminal set NOBROADCAST refuses every
// broadcast, and one whose class SET BROADCAST disabled refuses that
// class; each is counted in the IOSB's fourth word and nothing is
// written. Other classes still go out.
func TestBroadcast_refused(t *testing.T) {
	f := newOutputFixture(t)
	iosb := f.a.alloc(8)
	msg := f.a.desc("news")

	if !f.env.SetBroadcastDisabled(1 << BroadcastMail) {
		t.Fatal("the terminal's classes can't be set")
	}

	// reqid BRK$C_MAIL is refused; BRK$C_GENERAL is not.
	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb, 0, 0, BroadcastMail), ssNormal)

	if _, sent, _, refused := brkthruIOSB(f.a, iosb); sent != 0 || refused != 1 {
		t.Errorf("MAIL disabled: sent %d, refused %d", sent, refused)
	}

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)

	if _, sent, _, refused := brkthruIOSB(f.a, iosb); sent != 1 || refused != 0 {
		t.Errorf("GENERAL: sent %d, refused %d", sent, refused)
	}

	if got := f.line.TakeOutput(); strings.Count(got, "news") != 1 {
		t.Errorf("output %q, want one message", got)
	}

	// SET TERMINAL/NOBROADCAST: every class refused.
	d, _ := f.env.Devices.Find("TTA0")
	d.DevDepend |= ttNoBrdcst

	if disabled, nobrd, ok := f.env.BroadcastSettings(); !ok || !nobrd || disabled != 1<<BroadcastMail {
		t.Errorf("BroadcastSettings %#x, %v, %v", disabled, nobrd, ok)
	}

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)

	if _, sent, _, refused := brkthruIOSB(f.a, iosb); sent != 0 || refused != 1 {
		t.Errorf("NOBROADCAST: sent %d, refused %d", sent, refused)
	}

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("NOBROADCAST: output %q", got)
	}
}

// TestBroadcast_ioCounts: as VMS 7.1 counted them (testdata/io162's
// second run): each terminal $BRKTHRU writes is one buffered I/O of the
// caller's, two calls two; a terminal that refuses the message is none,
// and the IOSB's status, sent to none, is SS$_DEVOFFLINE.
func TestBroadcast_ioCounts(t *testing.T) {
	f := newOutputFixture(t)
	iosb := f.a.alloc(8)
	msg := f.a.desc("news")

	counts := func() (uint32, uint32) { return f.env.Process.BufferedIO, f.env.Process.DirectIO }

	b0, d0 := counts()

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)

	if b, d := counts(); b-b0 != 1 || d != d0 {
		t.Errorf("one sent: buffered +%d, direct +%d; want +1, +0", b-b0, d-d0)
	}

	if st, sent, _, _ := brkthruIOSB(f.a, iosb); st != uint16(ssNormal) || sent != 1 {
		t.Errorf("one sent: IOSB %#x, sent %d", st, sent)
	}

	b0, _ = counts()

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)
	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)

	if b, _ := counts(); b-b0 != 2 {
		t.Errorf("two sent: buffered +%d, want +2", b-b0)
	}

	// The class refused (SET BROADCAST=NOGENERAL), then the terminal
	// (SET TERMINAL/NOBROADCAST).
	if !f.env.SetBroadcastDisabled(1 << BroadcastGeneral) {
		t.Fatal("the terminal's classes can't be set")
	}

	b0, _ = counts()

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)

	if b, _ := counts(); b != b0 {
		t.Errorf("class refused: buffered +%d, want +0", b-b0)
	}

	if st, sent, _, refused := brkthruIOSB(f.a, iosb); st != uint16(ssDevOffline) || sent != 0 || refused != 1 {
		t.Errorf("class refused: IOSB %#x, sent %d, refused %d; want SS$_DEVOFFLINE, 0, 1", st, sent, refused)
	}

	f.env.SetBroadcastDisabled(0)

	d, _ := f.env.Devices.Find("TTA0")
	d.DevDepend |= ttNoBrdcst

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)

	if b, _ := counts(); b != b0 {
		t.Errorf("NOBROADCAST: buffered +%d, want +0", b-b0)
	}

	if st, _, _, refused := brkthruIOSB(f.a, iosb); st != uint16(ssDevOffline) || refused != 1 {
		t.Errorf("NOBROADCAST: IOSB %#x, refused %d; want SS$_DEVOFFLINE, 1", st, refused)
	}
}

// TestBroadcast_targets: BRK$C_DEVICE to a terminal device with no line
// (an idle unit) counts it as sent; BRK$C_ALLTERMS counts it as refusing,
// as VMS 7.1 counted its idle lines; BRK$C_USERNAME reaches only the
// user's terminals, and finding none is SS$_DEVOFFLINE in the IOSB.
func TestBroadcast_targets(t *testing.T) {
	f := newOutputFixture(t)
	iosb := f.a.alloc(8)
	msg := f.a.desc("news")

	defineTestDevice(f.env, "TTA1", iodev.DeviceClassTT)

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, f.a.desc("TTA1:"), brkDevice, iosb), ssNormal)

	if _, sent, _, refused := brkthruIOSB(f.a, iosb); sent != 1 || refused != 0 {
		t.Errorf("an idle unit: sent %d, refused %d", sent, refused)
	}

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("an idle unit's message reached TTA0: %q", got)
	}

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, brkAllTerms, iosb), ssNormal)

	if _, sent, _, refused := brkthruIOSB(f.a, iosb); sent != 1 || refused != 1 {
		t.Errorf("every terminal: sent %d, refused %d; want TTA0 sent, TTA1 refused", sent, refused)
	}

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, f.a.desc("NOBODY"), brkUsername, iosb), ssNormal)

	if st, sent, _, _ := brkthruIOSB(f.a, iosb); uint32(st) != ssDevOffline&0xFFFF || sent != 0 {
		t.Errorf("a user not logged in: status %#x, sent %d", st, sent)
	}
}

// TestBroadcast_backlog: a terminal whose output doesn't drain (Ctrl/S
// held) takes broadcasts until its queue holds noticeBacklog bytes; the
// rest are refused, not queued in the host's memory without end. Ctrl/Q
// sends what was queued, and broadcasts are taken again.
func TestBroadcast_backlog(t *testing.T) {
	f := newOutputFixture(t)
	iosb := f.a.alloc(8)
	text := strings.Repeat("x", 70)
	msg := f.a.desc(text)

	f.line.Feed("\x13")

	const tries = 2000

	sent, refused := 0, 0

	for range tries {
		wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, msg, 0, 0, iosb), ssNormal)

		_, s, _, r := brkthruIOSB(f.a, iosb)
		sent += int(s)
		refused += int(r)
	}

	// Each message is its text and a row's ends, under 80 bytes.
	if sent+refused != tries || refused == 0 || sent > noticeBacklog/70+1 {
		t.Errorf("%d broadcasts at a held terminal: %d sent, %d refused, want at most %d sent",
			tries, sent, refused, noticeBacklog/70+1)
	}

	if got := f.line.TakeOutput(); got != "" {
		t.Fatalf("output while Ctrl/S held it: %d bytes", len(got))
	}

	f.line.Feed("\x11")

	if got := strings.Count(f.line.TakeOutput(), text); got != sent {
		t.Errorf("after Ctrl/Q: %d messages, want the %d taken", got, sent)
	}

	wantR0(t, callLNM(t, f.env, serviceSysBrkthru, 0, f.a.desc("again"), 0, 0, iosb), ssNormal)

	if _, s, _, _ := brkthruIOSB(f.a, iosb); s != 1 {
		t.Errorf("a broadcast once drained: sent %d, want 1", s)
	}
}
