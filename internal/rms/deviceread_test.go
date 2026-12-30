package rms

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

// openTerminalForBlocks opens TTA0:, with typed as its input, the way a
// program opens whatever file it is given: for records or blocks
// (FAB$M_GET and FAB$M_BRO). The FAB's file attributes hold values that
// no terminal has, so the test sees which of them $OPEN stores.
func openTerminalForBlocks(t *testing.T, typed string) *createFixture {
	t.Helper()

	f := newCreateFixture(t, true)
	f.ctx.Console = &bytes.Buffer{}
	f.ctx.ConsoleIn = bufio.NewReader(strings.NewReader(typed))

	newFAB(t, f.ctx, "TTA0:")
	putByte(t, f.ctx, testFabAddr+fabFAC, facGet|facBRO)
	putByte(t, f.ctx, testFabAddr+fabRFM, 1)
	putByte(t, f.ctx, testFabAddr+fabRAT, 1)
	putByte(t, f.ctx, testFabAddr+fabORG, 0x10)
	putWord(t, f.ctx, testFabAddr+fabMRS, 77)
	putByte(t, f.ctx, testFabAddr+fabOffset("FSZ"), 9)

	if r0, err := SysOpen(f.ctx, []uint32{testFabAddr}); err != nil || r0 != rmsNormal {
		t.Fatalf("$OPEN of TTA0: = %#x, %v; want RMS$_NORMAL", r0, err)
	}

	return f
}

// connectForRead connects a RAB to the FAB with the options rop and a
// user buffer of 80 bytes.
func connectForRead(t *testing.T, ctx *Context, rop uint32) {
	t.Helper()

	putRAB(t, ctx, testFabAddr)
	putLongwordAt(t, ctx, testRabAddr+rabROP, rop)
	putLongwordAt(t, ctx, testRabAddr+rabUBF, testUserBufAddr)
	putWord(t, ctx, testRabAddr+rabUSZ, 80)

	if r0, err := SysConnect(ctx, []uint32{testRabAddr}); err != nil || r0 != rmsNormal {
		t.Fatalf("$CONNECT = %#x, %v; want RMS$_NORMAL", r0, err)
	}
}

// deviceRead runs $READ on the test's RAB and returns its status, its
// RAB$L_STV, and the bytes that it read.
func deviceRead(t *testing.T, ctx *Context) (sts, stv uint32, data string) {
	t.Helper()

	r0, err := SysRead(ctx, []uint32{testRabAddr})
	if err != nil {
		t.Fatalf("SysRead: %v", err)
	}

	got := make([]byte, readWord(t, ctx, testRabAddr+rabRSZ))
	for i := range got {
		got[i] = readByte(t, ctx, testUserBufAddr+uint32(i))
	}

	return r0, readLongword(t, ctx, testRabAddr+rabSTV), string(got)
}

// TestSysOpen_terminalFormat: $OPEN of a terminal reports a sequential
// file of variable-length records with no maximum record size and no
// fixed control area, and leaves the record attributes as they were
// given (VMS 7.1, testdata/rms213's TG).
func TestSysOpen_terminalFormat(t *testing.T) {
	f := openTerminalForBlocks(t, "")

	for _, c := range []struct {
		name      string
		got, want uint32
	}{
		{"FAB$B_RFM", uint32(readByte(t, f.ctx, testFabAddr+fabRFM)), uint32(rfmVAR)},
		{"FAB$B_RAT", uint32(readByte(t, f.ctx, testFabAddr+fabRAT)), 1},
		{"FAB$B_ORG", uint32(readByte(t, f.ctx, testFabAddr+fabORG)), uint32(orgSeq)},
		{"FAB$W_MRS", uint32(readWord(t, f.ctx, testFabAddr+fabMRS)), 0},
		{"FAB$B_FSZ", uint32(readByte(t, f.ctx, testFabAddr+fabOffset("FSZ"))), 0},
		{"FAB$L_DEV", readLongword(t, f.ctx, testFabAddr+fabDEV), terminalDevChar},
		{"FAB$L_SDC", readLongword(t, f.ctx, testFabAddr+fabSDC), terminalDevChar},
	} {
		if c.got != c.want {
			t.Errorf("%s = %#x, want %#x", c.name, c.got, c.want)
		}
	}
}

// TestSysRead_terminal: $READ on a terminal's stream that was connected
// for blocks reads a line, with RAB$L_STV 0. Ctrl/Z ends a line of no
// characters and is not the end of the file (VMS 7.1, testdata/rms213's
// TB). The end of the host's input is the end, which is govax's choice.
func TestSysRead_terminal(t *testing.T) {
	f := openTerminalForBlocks(t, "one\r\n\x1atwo\n")
	connectForRead(t, f.ctx, ropBIO)

	for _, want := range []string{"one", "", "two"} {
		if sts, stv, got := deviceRead(t, f.ctx); sts != rmsNormal || stv != 0 || got != want {
			t.Errorf("$READ = %#x, STV %#x, %q; want RMS$_NORMAL, 0, %q", sts, stv, got, want)
		}
	}

	if rbf := readLongword(t, f.ctx, testRabAddr+rabRBF); rbf != testUserBufAddr {
		t.Errorf("RAB$L_RBF = %08X, want the user buffer %08X", rbf, testUserBufAddr)
	}

	if sts, _, _ := deviceRead(t, f.ctx); sts != rmsEOF {
		t.Errorf("$READ at the end of the host's input = %#x, want RMS$_EOF", sts)
	}
}

// TestSysRead_terminalRefused: $READ needs a stream connected for
// blocks, a buffer, and read access, at a terminal as at a file.
func TestSysRead_terminalRefused(t *testing.T) {
	f := openTerminalForBlocks(t, "one\n")
	connectForRead(t, f.ctx, 0)

	if sts, _, _ := deviceRead(t, f.ctx); sts != rmsIOP {
		t.Errorf("$READ on a record stream = %#x, want RMS$_IOP", sts)
	}

	f = openTerminalForBlocks(t, "one\n")
	connectForRead(t, f.ctx, ropBIO)
	putWord(t, f.ctx, testRabAddr+rabUSZ, 0)

	if sts, _, _ := deviceRead(t, f.ctx); sts != rmsBadUserSize {
		t.Errorf("$READ with RAB$W_USZ 0 = %#x, want RMS$_USZ", sts)
	}

	putWord(t, f.ctx, testRabAddr+rabUSZ, 80)
	putLongwordAt(t, f.ctx, testRabAddr+rabUBF, 0)

	if sts, _, _ := deviceRead(t, f.ctx); sts != rmsBadUserBuf {
		t.Errorf("$READ with RAB$L_UBF 0 = %#x, want RMS$_UBF", sts)
	}

	// A line typed is still there for a $GET: the refused $READs read
	// nothing.
	putLongwordAt(t, f.ctx, testRabAddr+rabUBF, testUserBufAddr)
	putByte(t, f.ctx, testRabAddr+rabRAC, racSeq)

	if sts, got := consoleGet(t, f); sts != rmsNormal || got != "one" {
		t.Errorf("$GET afterwards = %#x, %q; want the line typed", sts, got)
	}
}

// testMailbox is a record device for the tests: messages that Get
// returns in turn, then the end of the file, each written by the process
// whose PID is 0x42. limit is its largest message.
type testMailbox struct {
	messages []string
	limit    int
}

func (m *testMailbox) Characteristics() uint32 { return 0x0C150001 }

func (m *testMailbox) Put([]byte, bool) (uint32, bool, error) { return ssNormal, false, nil }

func (m *testMailbox) WaitPut() (uint32, error) { return ssNormal, nil }

func (m *testMailbox) Close() {}

func (m *testMailbox) MaxRecord() int { return m.limit }

func (m *testMailbox) Sender() uint32 { return 0x42 }

func (m *testMailbox) Get() ([]byte, uint32, error) {
	if len(m.messages) == 0 {
		return nil, ssEndOfFile, nil
	}

	next := m.messages[0]
	m.messages = m.messages[1:]

	return []byte(next), ssNormal, nil
}

// testMailboxes opens its one mailbox for any device name.
type testMailboxes struct{ mbx *testMailbox }

func (d testMailboxes) OpenRecordDevice(string, byte) (RecordDevice, bool, uint32) {
	return d.mbx, true, ssNormal
}

// openMailboxForBlocks opens MBA1:, the test's mailbox mbx, for records
// or blocks, as openTerminalForBlocks opens the terminal.
func openMailboxForBlocks(t *testing.T, mbx *testMailbox) *createFixture {
	t.Helper()

	f := newCreateFixture(t, true)
	f.ctx.Devices = testMailboxes{mbx}

	newFAB(t, f.ctx, "MBA1:")
	putByte(t, f.ctx, testFabAddr+fabFAC, facGet|facBRO)
	putByte(t, f.ctx, testFabAddr+fabRFM, 1)
	putByte(t, f.ctx, testFabAddr+fabRAT, 1)
	putByte(t, f.ctx, testFabAddr+fabORG, 0x10)
	putWord(t, f.ctx, testFabAddr+fabMRS, 77)
	putByte(t, f.ctx, testFabAddr+fabOffset("FSZ"), 9)

	if r0, err := SysOpen(f.ctx, []uint32{testFabAddr}); err != nil || r0 != rmsNormal {
		t.Fatalf("$OPEN of MBA1: = %#x, %v; want RMS$_NORMAL", r0, err)
	}

	return f
}

// TestSysOpen_mailboxFormat: $OPEN of a mailbox reports the same file
// attributes as a terminal's (VMS 7.1, testdata/rms213's MG).
func TestSysOpen_mailboxFormat(t *testing.T) {
	f := openMailboxForBlocks(t, &testMailbox{})

	for _, c := range []struct {
		name      string
		got, want uint32
	}{
		{"FAB$B_RFM", uint32(readByte(t, f.ctx, testFabAddr+fabRFM)), uint32(rfmVAR)},
		{"FAB$B_RAT", uint32(readByte(t, f.ctx, testFabAddr+fabRAT)), 1},
		{"FAB$B_ORG", uint32(readByte(t, f.ctx, testFabAddr+fabORG)), uint32(orgSeq)},
		{"FAB$W_MRS", uint32(readWord(t, f.ctx, testFabAddr+fabMRS)), 0},
		{"FAB$B_FSZ", uint32(readByte(t, f.ctx, testFabAddr+fabOffset("FSZ"))), 0},
		{"FAB$L_DEV", readLongword(t, f.ctx, testFabAddr+fabDEV), 0x0C150001},
	} {
		if c.got != c.want {
			t.Errorf("%s = %#x, want %#x", c.name, c.got, c.want)
		}
	}
}

// TestSysGet_mailboxSender: $GET of a mailbox's message stores the PID
// of the process that wrote it in RAB$L_STV (VMS 7.1, testdata/rms213's
// MG), and the end of the file stores 0.
func TestSysGet_mailboxSender(t *testing.T) {
	f := openMailboxForBlocks(t, &testMailbox{messages: []string{"FIRST"}})
	connectForRead(t, f.ctx, 0)
	putByte(t, f.ctx, testRabAddr+rabRAC, racSeq)

	if sts, got := consoleGet(t, f); sts != rmsNormal || got != "FIRST" {
		t.Fatalf("$GET = %#x, %q; want the message", sts, got)
	}

	if stv := readLongword(t, f.ctx, testRabAddr+rabSTV); stv != 0x42 {
		t.Errorf("RAB$L_STV = %#x, want the writer's PID, 0x42", stv)
	}

	if sts, _ := consoleGet(t, f); sts != rmsEOF {
		t.Errorf("$GET at the end = %#x, want RMS$_EOF", sts)
	}

	if stv := readLongword(t, f.ctx, testRabAddr+rabSTV); stv != 0 {
		t.Errorf("RAB$L_STV at the end = %#x, want 0", stv)
	}
}

// TestSysRead_mailbox: $READ on a mailbox's stream that was connected
// for blocks is one read of RAB$W_USZ bytes. The driver refuses a read
// longer than the mailbox's largest message, which is RMS$_SYS with
// SS$_MBTOOSML in RAB$L_STV (VMS 7.1, testdata/rms213's MB). A read that
// the mailbox allows returns a message, and the end-of-file message is
// RMS$_EOF (govax's choices, as NL:'s RMS$_EOF is VMS's).
func TestSysRead_mailbox(t *testing.T) {
	f := openMailboxForBlocks(t, &testMailbox{messages: []string{"FIRST"}, limit: 40})
	connectForRead(t, f.ctx, ropBIO)

	if sts, stv, _ := deviceRead(t, f.ctx); sts != rmsSystemError || stv != ssMbTooSml {
		t.Errorf("$READ of 80 bytes = %#x, STV %#x; want RMS$_SYS, SS$_MBTOOSML", sts, stv)
	}

	putWord(t, f.ctx, testRabAddr+rabUSZ, 40)

	if sts, stv, got := deviceRead(t, f.ctx); sts != rmsNormal || stv != 0 || got != "FIRST" {
		t.Errorf("$READ of 40 bytes = %#x, STV %#x, %q; want the message", sts, stv, got)
	}

	if sts, stv, got := deviceRead(t, f.ctx); sts != rmsEOF || stv != 0 || got != "" {
		t.Errorf("$READ at the end = %#x, STV %#x, %q; want RMS$_EOF", sts, stv, got)
	}
}
