package rms

// storeTerminalRecord stores rec, a terminal record terminalRecord read,
// in the RAB at rabAddr's user buffer of usz bytes, and returns its
// status, as VMS 7.1's RMS did (testdata/get190):
//
//   - A record ended by a terminator: its characters, RAB$W_RSZ their
//     number, and RAB$L_STV the read's IOSB's second longword, the
//     terminator's first character and, in the high word (RAB$W_STV2),
//     its size (G03: %X0001000D for Return; G14: %X0001001A for Ctrl/Z
//     after text). A terminator of one character isn't stored in the
//     buffer (G03's byte after the record untouched); an escape sequence
//     is, after the record, RAB$W_RSZ its offset (G22: AB, then ESC O P,
//     RSZ 2, STV %X0003001B).
//   - One longer than the buffer, escape sequence and all: RMS$_RTB, as
//     much as fits, RAB$W_RSZ the buffer's size and RAB$L_STV the whole
//     record's (G15: 7 characters into 5; G23: 4 and an escape sequence
//     of 3 into 5, STV 7). The rest is gone.
//   - One that filled RMS's own buffer, with no terminator: RMS$_TNS,
//     RAB$L_STV 0, the rest the next record's (testdata/for81's FOR81T).
//   - End of file: RMS$_EOF, RAB$W_RSZ 0 (G13, G14).
//   - A read whose time ran out: RMS$_TMO, what was typed the record,
//     RAB$L_STV 0 (G01, G02).
//   - A partial escape sequence: RMS$_PES (RMS Reference, $GET), stored
//     as an escape sequence is. A bad one: RMS$_RER with SS$_BADESCAPE in
//     RAB$L_STV, the record stored (govax's choice: RMS names no status
//     of its own for it; unconfirmed).
//   - A read-verify read (RAB$V_ETO's) a write broke into: RMS$_RER with
//     SS$_OPINCOMPL, the field stored (unconfirmed).
//   - A read RAB$V_ETO's XABTRM couldn't make: the status etoRead gave,
//     RAB$W_RSZ 0.
func storeTerminalRecord(ctx *Context, rabAddr uint32, usz int, rec TerminalRecord) (uint32, error) {
	switch rec.Status {
	case TerminalEndOfFile:
		if err := ctx.storeWord(rabAddr+rabRSZ, 0); err != nil {
			return 0, err
		}

		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsEOF)

	case TerminalTimedOut:
		if _, err := storeRecord(ctx, rabAddr, rec.Data[:min(len(rec.Data), usz)]); err != nil {
			return 0, err
		}

		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsTimedOut)

	case TerminalRefused:
		if err := ctx.storeWord(rabAddr+rabRSZ, 0); err != nil {
			return 0, err
		}

		return rabStatus(ctx, rabAddr, rec.Fault, rec.FaultSTV)
	}

	// An escape sequence is stored after the record; a terminator of one
	// character isn't.
	stored := rec.Data
	if len(rec.Terminator) > 1 {
		stored = append(append([]byte{}, rec.Data...), rec.Terminator...)
	}

	if len(stored) > usz {
		return storeCutRecord(ctx, rabAddr, stored)
	}

	if _, err := storeRecord(ctx, rabAddr, stored); err != nil {
		return 0, err
	}

	if err := ctx.storeWord(rabAddr+rabRSZ, uint16(len(rec.Data))); err != nil {
		return 0, err
	}

	stv := rec.Info
	if len(rec.Terminator) > 0 {
		stv |= uint32(rec.Terminator[0]) | uint32(len(rec.Terminator))<<16
	}

	status := rmsNormal

	switch rec.Status {
	case TerminalFull:
		status, stv = rmsTerminatorNotStandard, rec.Info
	case TerminalPartEscape:
		status = rmsPartialEscape
	case TerminalBadEscape:
		status, stv = rmsReadError, ssBadEscape
	case TerminalIncomplete:
		status, stv = rmsReadError, ssOpIncomplete
	}

	if err := ctx.storeLongword(rabAddr+rabSTS, status); err != nil {
		return 0, err
	}

	if err := ctx.storeLongword(rabAddr+rabSTV, stv); err != nil {
		return 0, err
	}

	return status, nil
}

// The statuses of a terminal record's escape sequence: rmsPartialEscape
// RMS$_PES, one that didn't fit; a bad one is rmsReadError, RMS$_RER
// (recdevice.go), with ssBadEscape, SS$_BADESCAPE, in RAB$L_STV; a
// read-verify read a write broke into is RMS$_RER with ssOpIncomplete,
// SS$_OPINCOMPL.
var (
	rmsPartialEscape = vmsConst("RMS$_PES")
	ssBadEscape      = vmsConst("SS$_BADESCAPE")
	ssOpIncomplete   = vmsConst("SS$_OPINCOMPL")
)
