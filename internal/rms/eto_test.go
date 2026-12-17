package rms

import "testing"

// The test XABTRM's address and its item list's (the list's contents are
// the TerminalItems stand-in's business).
const (
	testXABAddr   = 0x7800
	testItemsAddr = 0x7900
)

// etoGet runs SYS$GET with RAB$V_ETO and rop's other bits, the RAB's
// XAB chain starting with a block of type cod at testXABAddr (none for
// cod 0), and TerminalItems standing for the driver: it gives items, or
// refuses with status. It returns the status, RAB$L_STV, the read
// ReadTerminal was asked for, and the item list TerminalItems was given.
func etoGet(t *testing.T, rop uint32, cod byte, items TerminalRead, status uint32) (sts, stv uint32, asked TerminalRead, list [2]uint32) {
	t.Helper()

	f, _ := consoleGetFixture(t, "", "", 80)
	putLongwordAt(t, f.ctx, testRabAddr+rabROP, rop|ropETO)

	if cod != 0 {
		putLongwordAt(t, f.ctx, testRabAddr+rabXAB, testXABAddr)
		putByte(t, f.ctx, testXABAddr+xabCOD, cod)
		putByte(t, f.ctx, testXABAddr+xabBLN, byte(vmsConst("XAB$C_TRMLEN")))
		putLongwordAt(t, f.ctx, testXABAddr+xabItemList, testItemsAddr)
		putByte(t, f.ctx, testXABAddr+xabItemListLen, 24)
	}

	f.ctx.TerminalItems = func(addr, length uint32, maxLen int) (TerminalRead, uint32) {
		list = [2]uint32{addr, length}
		items.MaxLen = maxLen

		return items, status
	}

	f.ctx.ReadTerminal = func(read TerminalRead) (TerminalRecord, bool, error) {
		asked = read

		return TerminalRecord{Data: []byte("a"), Terminator: []byte("\r")}, true, nil
	}

	sts, err := SysGet(f.ctx, []uint32{testRabAddr})
	if err != nil {
		t.Fatalf("SysGet: %v", err)
	}

	return sts, readLongword(t, f.ctx, testRabAddr+rabSTV), asked, list
}

// TestETO_itemList: with RAB$V_ETO the XABTRM's item list is the read,
// RAB$L_ROP's terminal options set aside, RAB$V_PMT and RAB$V_TMO among
// them.
func TestETO_itemList(t *testing.T) {
	items := TerminalRead{Prompt: "X> ", Escape: true, Initial: "ab", EchoFrom: 1, EscapeRoom: 3}

	sts, _, asked, list := etoGet(t, ropPMT|ropTMO|ropCVT|ropRNE|ropPTA, xabTRM, items, 0)
	if sts != rmsNormal {
		t.Fatalf("STS %#x, want RMS$_NORMAL", sts)
	}

	if list != [2]uint32{testItemsAddr, 24} {
		t.Errorf("TerminalItems was given %#x, want the XABTRM's list and length", list)
	}

	want := items
	want.MaxLen, want.Extended = 80, true

	if asked != want {
		t.Errorf("asked for %+v, want %+v", asked, want)
	}
}

// TestETO_noXAB: RAB$V_ETO with no XABTRM is RMS$_XNF, nothing read, as
// VMS 7.1 refused it (testdata/get190b's E02).
func TestETO_noXAB(t *testing.T) {
	sts, stv, asked, _ := etoGet(t, ropPMT|ropCVT, 0, TerminalRead{}, 0)
	if sts != rmsXABNotFound || stv != 0 || asked != (TerminalRead{}) {
		t.Errorf("STS %#x STV %#x, asked for %+v; want RMS$_XNF, 0, no read", sts, stv, asked)
	}
}

// TestETO_refused: a list the driver refuses is RMS$_SYS with its
// status, as VMS 7.1's was (get190b's E03); a chain that isn't right is
// refused as a FAB's is.
func TestETO_refused(t *testing.T) {
	if sts, stv, _, _ := etoGet(t, 0, xabTRM, TerminalRead{}, 20); sts != rmsSystemError || stv != 20 {
		t.Errorf("a bad list: STS %#x STV %d, want RMS$_SYS, SS$_BADPARAM", sts, stv)
	}

	if sts, stv, _, _ := etoGet(t, 0, 0x77, TerminalRead{}, 0); sts != rmsInvalidXABCode || stv != testXABAddr {
		t.Errorf("a bad XAB: STS %#x STV %#x, want RMS$_COD and the XAB's address", sts, stv)
	}
}
