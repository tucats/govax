package rms

import "testing"

// recordGet runs SYS$GET on a terminal RAB with a user buffer of usz
// bytes, its record rec (ReadTerminal's), and returns the status,
// RAB$W_RSZ, RAB$L_STV, the buffer's first n bytes, and the read
// ReadTerminal was asked for.
func recordGet(t *testing.T, rop uint32, usz uint16, width int, rec TerminalRecord, n int) (sts uint32, rsz uint16, stv uint32, buf string, asked TerminalRead) {
	t.Helper()

	f, _ := consoleGetFixture(t, "", "", usz)
	putLongwordAt(t, f.ctx, testRabAddr+rabROP, rop)
	putByte(t, f.ctx, testRabAddr+rabTMO, 4)

	f.ctx.ReadTerminal = func(read TerminalRead) (TerminalRecord, bool, error) {
		asked = read

		return rec, true, nil
	}

	if width > 0 {
		f.ctx.TerminalWidth = func() int { return width }
	}

	r0, err := SysGet(f.ctx, []uint32{testRabAddr})
	if err != nil {
		t.Fatalf("SysGet: %v", err)
	}

	b := make([]byte, n)
	for i := range b {
		b[i] = readByte(t, f.ctx, testUserBufAddr+uint32(i))
	}

	return r0, readWord(t, f.ctx, testRabAddr+rabRSZ), readLongword(t, f.ctx, testRabAddr+rabSTV), string(b), asked
}

// TestTerminalRecord_options: the RAB's terminal options go with the
// read, its buffer the larger of RAB$W_USZ and the terminal's width.
func TestTerminalRecord_options(t *testing.T) {
	rop := ropTMO | ropRNE | ropCVT | ropRNF | ropPTA | ropCCO

	_, _, _, _, asked := recordGet(t, rop, 5, 132, TerminalRecord{Data: []byte("a"), Terminator: []byte("\r")}, 0)

	want := TerminalRead{MaxLen: 132, Timed: true, TimeLimit: 4, NoEcho: true, Upcase: true, NoFilter: true,
		Purge: true, CancelCtrlO: true}
	if asked != want {
		t.Errorf("asked for %+v, want %+v", asked, want)
	}
}

// TestTerminalRecord_store: how each kind of record is stored, as VMS
// 7.1's RMS stored it (testdata/get190).
func TestTerminalRecord_store(t *testing.T) {
	for _, c := range []struct {
		name string
		usz  uint16
		rec  TerminalRecord
		sts  uint32
		rsz  uint16
		stv  uint32
		buf  string
	}{
		{"Return, the terminator not stored (G03)", 80, TerminalRecord{Data: []byte("ABC"), Terminator: []byte("\r")},
			rmsNormal, 3, 0x0001000D, "ABC\x00"},
		{"Ctrl/Z after text (G14)", 80, TerminalRecord{Data: []byte("AB"), Terminator: []byte{ctrlZ}},
			rmsNormal, 2, 0x0001001A, "AB\x00"},
		{"an escape sequence, stored after (G22)", 80,
			TerminalRecord{Data: []byte("AB"), Terminator: []byte("\x1bOP")}, rmsNormal, 2, 0x0003001B, "AB\x1bOP"},
		{"longer than the buffer (G15)", 5, TerminalRecord{Data: []byte("ABCDEFG"), Terminator: []byte("\r")},
			rmsRecordTruncated, 5, 7, "ABCDE"},
		{"an escape sequence past the buffer (G23)", 5,
			TerminalRecord{Data: []byte("ABCD"), Terminator: []byte("\x1bOP")}, rmsRecordTruncated, 5, 7, "ABCD\x1b"},
		{"end of file (G13)", 80, TerminalRecord{Status: TerminalEndOfFile}, rmsEOF, 0, 0, ""},
		{"timed out (G02)", 80, TerminalRecord{Data: []byte("AB"), Status: TerminalTimedOut}, rmsTimedOut, 2, 0, "AB"},
		{"RMS's buffer full (FOR81T)", 80, TerminalRecord{Data: []byte("XY"), Status: TerminalFull},
			rmsTerminatorNotStandard, 2, 0, "XY"},
		{"a partial escape sequence", 80,
			TerminalRecord{Data: []byte("A"), Terminator: []byte("\x1b["), Status: TerminalPartEscape},
			rmsPartialEscape, 1, 0x0002001B, "A\x1b["},
		{"a bad escape sequence", 80,
			TerminalRecord{Data: []byte("A"), Terminator: []byte("\x1b[\x01"), Status: TerminalBadEscape},
			rmsReadError, 1, ssBadEscape, "A"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sts, rsz, stv, buf, _ := recordGet(t, 0, c.usz, 0, c.rec, len(c.buf))
			if sts != c.sts || rsz != c.rsz || stv != c.stv || buf != c.buf {
				t.Errorf("STS %#x RSZ %d STV %#x buffer %q; want %#x %d %#x %q", sts, rsz, stv, buf,
					c.sts, c.rsz, c.stv, c.buf)
			}
		})
	}
}
