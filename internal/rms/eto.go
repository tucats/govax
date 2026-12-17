package rms

// RAB$V_ETO, the extended terminal option (RMS Reference, 7.19): "the
// XABTRM's item list describes the read", the item list a terminal
// driver's item-list read takes (IO$_READVBLK!IO$M_EXTEND, $TRMDEF's
// TRM$_ items), and "all other RAB$L_ROP options specific to terminal
// devices are ignored (including the RAB$V_TMO option)", RAB$V_PMT's
// prompt among them: TRM$_PROMPT is the prompt. The XABTRM is in the
// chain RAB$L_XAB starts:
//
//	XAB$B_COD  XAB$C_TRM          XAB$L_ITMLST      the item list
//	XAB$B_BLN  XAB$C_TRMLEN       XAB$W_ITMLST_LEN  its length in bytes
//
// RMS reads none of the items itself: the terminal's TerminalItems hook
// (corevms's, which the driver's own item-list reads share) turns them
// into the TerminalRead they describe.
//
// What the manual leaves open, decided here and unconfirmed until the
// second probe round: RAB$V_ETO with no XABTRM in the chain is a read
// with an empty item list (every ROP option still set aside); a chain
// that is wrong is refused as a FAB's is (RMS$_COD, RMS$_XAB, RMS$_IMX,
// the XAB's address in RAB$L_STV); an item list the driver refuses is
// RMS$_RER with the driver's status (SS$_BADPARAM, SS$_ACCVIO) in
// RAB$L_STV, as a bad escape sequence is.

// The XABTRM's fields.
var (
	xabItemList    = vmsConst("XAB$L_ITMLST")
	xabItemListLen = vmsConst("XAB$W_ITMLST_LEN")
	rabXAB         = vmsConst("RAB$L_XAB")
)

// etoRead is the read a RAB$V_ETO $GET makes, of at most capacity
// characters; or, when it can't be made, refused, its Status
// TerminalRefused, with what RMS returns.
func etoRead(ctx *Context, rabAddr uint32, capacity int) (read TerminalRead, refused TerminalRecord, err error) {
	read = TerminalRead{MaxLen: capacity}

	chain, sts, stv, err := ctx.xabChainAt(rabAddr + rabXAB)
	if err != nil {
		return read, refused, err
	}

	if sts != 0 {
		return read, TerminalRecord{Status: TerminalRefused, Fault: sts, FaultSTV: stv}, nil
	}

	for _, x := range chain {
		if x.Cod != xabTRM {
			continue
		}

		items, err := ctx.loadLongword(x.Addr + xabItemList)
		if err != nil {
			return read, refused, err
		}

		length, err := ctx.loadWord(x.Addr + xabItemListLen)
		if err != nil {
			return read, refused, err
		}

		if ctx.TerminalItems == nil {
			return read, refused, nil
		}

		read, status := ctx.TerminalItems(items, uint32(length), capacity)
		if status != 0 {
			return read, TerminalRecord{Status: TerminalRefused, Fault: rmsReadError, FaultSTV: status}, nil
		}

		return read, refused, nil
	}

	return read, refused, nil
}
