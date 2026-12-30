package rms

import "strings"

// Indirect access to process-permanent files (ppf.go): what each RMS
// service does with a FAB or RAB whose IFI or ISI is an indirect
// accessor's, from the Guide to OpenVMS File Applications, 6.6, and VMS
// 7.1's answers to testdata/ppf71 (docs/planning/PHASE-71 - process-permanent
// files.md, Part A).

// openIndirect is $OPEN's and $CREATE's work once name processing has led
// to a process-permanent file (p.Permanent), the expanded string and FNB
// written: no file is opened. The FAB gets an indirect IFI, the file's
// attributes, and the device's characteristics; FAB$B_FAC and FAB$L_FOP
// stay as the program gave them. A NAM's resultant string is the
// expanded one, its DVI the logical name, its FID and DID zero. FOP's UFO
// and NFS are RMS$_FOP. A name whose file has been closed is RMS$_IFI
// (unconfirmed).
//
// opened says the service is $OPEN, which reports more of the file than
// $CREATE does (storeIndirectAttributes).
func (ctx *Context) openIndirect(fab, nam uint32, p parsedName, fop uint32, opened bool) (uint32, error) {
	if fop&(fopUFO|fopNFS) != 0 {
		return fabStatus(ctx, fab, rmsFileOptionError, 0)
	}

	e, ok := ctx.Files.Permanent(p.Permanent.IFI)
	if !ok {
		return fabStatus(ctx, fab, rmsInvalidIFI, 0)
	}

	// An indexed file isn't reached this way: VMS 7.1's TYPE of the
	// logical name of an indexed file DCL's OPEN held was OPENIN with
	// RMS$_ORG (testdata/idx88's round 4, D11), and so is an image's $OPEN
	// of it here. (A relative file's is unconfirmed; govax refuses it
	// too, the indirect accessor's operations being sequential ones.)
	if h := e.handle; h != nil && (h.indexedRecords() || h.relativeRecords()) {
		return fabStatus(ctx, fab, rmsInvalidOrg, 0)
	}

	// The program's own record attributes, before the file's replace
	// them, are the ones its $PUTs carry (FAB$V_PPF_RAT).
	rat, err := ctx.loadByte(fab + fabRAT)
	if err != nil {
		return 0, err
	}

	if nam != 0 {
		rss, err := ctx.loadByte(nam + namRSS)
		if err != nil {
			return 0, err
		}

		rsa, err := ctx.loadLongword(nam + namRSA)
		if err != nil {
			return 0, err
		}

		overflow, err := ctx.storeNameString(nam, rsa, rss, namRSL, p.fileName)
		if err != nil {
			return 0, err
		}

		if overflow {
			return fabStatus(ctx, fab, rmsRSSError, 0)
		}

		if err := ctx.storeDVI(nam, p.Lookup); err != nil {
			return 0, err
		}
	}

	report := indirectCreated
	if opened {
		report = indirectOpened
	}

	if err := ctx.storeIndirectAttributes(fab, e, report); err != nil {
		return 0, err
	}

	if err := ctx.storeWord(fab+fabIFI, indirectWord(e.index, rat)); err != nil {
		return 0, err
	}

	return fabStatus(ctx, fab, rmsNormal, 0)
}

// indirectReport is how much of a process-permanent file a service
// reports in the FAB of an indirect accessor (storeIndirectAttributes).
type indirectReport int

const (
	// indirectCreated is $CREATE's: the fixed control size alone.
	indirectCreated indirectReport = iota

	// indirectOpened is $OPEN's: the organization, a record format of
	// variable-length records, a maximum record size of 0, and the
	// fixed control size. The record attributes stay as given.
	indirectOpened

	// indirectDisplayed is $DISPLAY's: the stream's own record format
	// and record attributes with the rest.
	indirectDisplayed
)

// storeIndirectAttributes writes an indirect accessor's FAB: the device's
// characteristics in FAB$L_SDC, and in FAB$L_DEV as a record device's
// (VMS 7.1: a disk's without RND, FOD, and DIR, with REC and CCL); then a
// volume file's attributes, or for another stream what report asks for.
//
// VMS 7.1's $OPEN of SYS$INPUT at a terminal stored FAB$B_ORG 0 over 16,
// FAB$B_RFM 2 (FAB$C_VAR) over 1 and over 0, FAB$W_MRS 0 over 77, and
// FAB$B_FSZ 2 over 9, and left FAB$B_RAT as given (testdata/rms213's IG):
// a format of variable-length records, where $DISPLAY of the same file
// reports VFC. What $CREATE stores beyond the fixed control size is
// unconfirmed, and govax stores nothing more there.
func (ctx *Context) storeIndirectAttributes(fab uint32, e *PermanentEntry, report indirectReport) error {
	sdc := e.characteristics
	dev := sdc&^(devRND|devFOD|devDIR) | devREC | devCCL

	if err := ctx.storeLongword(fab+fabDEV, dev); err != nil {
		return err
	}

	if err := ctx.storeLongword(fab+fabSDC, sdc); err != nil {
		return err
	}

	h := e.handle
	if h.File != nil {
		return ctx.fillFABAttributes(fab, h.File, xabOpen)
	}

	// The terminal's process-permanent files are VFC print files with
	// two bytes of fixed control (VMS 7.1's $DISPLAY); a record device's
	// govax reports as variable records with carriage return
	// (unconfirmed).
	rfm, rat, fsz := byte(rfmVFC), byte(ratPRN), byte(2)
	if h.IsRecordDevice() {
		rfm, rat, fsz = rfmVAR, ratCR, 0
	}

	switch report {
	case indirectCreated:
		return ctx.storeByte(fab+fabOffset("FSZ"), fsz)

	case indirectOpened:
		if err := ctx.storeDeviceFormat(fab, fsz); err != nil {
			return err
		}

		// A stream that is a file all the same (a procedure's data
		// lines) has a file's record attributes, a carriage return a
		// record, as $DISPLAY reports them. A device's stay as given.
		if h.streamFile {
			return ctx.storeByte(fab+fabRAT, rat)
		}

		return nil
	}

	for _, s := range []func() error{
		func() error { return ctx.storeLongword(fab+fabOffset("ALQ"), 0) },
		func() error { return ctx.storeByte(fab+fabORG, orgSeq) },
		func() error { return ctx.storeByte(fab+fabRFM, rfm) },
		func() error { return ctx.storeByte(fab+fabRAT, rat) },
		func() error { return ctx.storeWord(fab+fabMRS, 0) },
		func() error { return ctx.storeByte(fab+fabOffset("FSZ"), fsz) },
	} {
		if err := s(); err != nil {
			return err
		}
	}

	return nil
}

// displayIndirect is $DISPLAY of an indirect accessor's FAB: the file
// as the open that made it opened it. The FAB gets the attributes, that
// open's FAB$B_FAC, and in FAB$L_STV an address in P1 on VMS (VMS 7.1:
// ^X7FF9C000 plus the stream's number; govax writes the same, meaning
// nothing); a NAM the file's resultant string, FID, DID, and DVI, as for
// any open file. The terminal's NAM gets the device's DVI, and for an
// output file a resultant string of its own (storeTerminalResultant).
func (ctx *Context) displayIndirect(fab uint32, e *PermanentEntry) (uint32, error) {
	nam, sts, err := fabNAMBlock(ctx, fab)
	if err != nil {
		return 0, err
	}

	if sts != 0 {
		return fabStatus(ctx, fab, sts, 0)
	}

	h := e.handle

	if nam != 0 {
		if h.Found != nil {
			sts, err := ctx.fillNAM(fab, nam, *h.Found, namOutputs{Resultant: true})
			if err != nil {
				return 0, err
			}

			if sts != 0 {
				return fabStatus(ctx, fab, sts, 0)
			}
		} else {
			if err := ctx.storeDVI(nam, strings.TrimSuffix(e.options.Device, ":")); err != nil {
				return 0, err
			}

			if err := ctx.storeTerminalResultant(nam, e); err != nil {
				return 0, err
			}
		}
	}

	if err := ctx.storeIndirectAttributes(fab, e, indirectDisplayed); err != nil {
		return 0, err
	}

	if err := ctx.storeByte(fab+fabFAC, h.Access); err != nil {
		return 0, err
	}

	if h.File != nil {
		chain, sts, stv, err := ctx.xabChain(fab)
		if err != nil {
			return 0, err
		}

		if sts != 0 {
			return fabStatus(ctx, fab, sts, stv)
		}

		if err := ctx.fillXABs(chain, h.File, xabDisplay); err != nil {
			return 0, err
		}
	}

	return fabStatus(ctx, fab, rmsNormal, ppfDisplaySTV|uint32(e.stream))
}

// storeTerminalResultant is $DISPLAY's resultant string for a terminal
// that is a process-permanent output file: the device of the expanded
// string the accessor's open wrote (the logical name used), then "[].LOG;",
// as VMS 7.1 wrote "SYS$OUTPUT:[].LOG;" (testdata/ppf71's terminal run;
// the name and type left from LOGINOUT's open of the file, it seems). An
// input file's, or another stream's, is left as the open wrote it
// (unconfirmed).
func (ctx *Context) storeTerminalResultant(nam uint32, e *PermanentEntry) error {
	if !e.IsTerminal() || e.handle.Access&facPut == 0 {
		return nil
	}

	esa, err := ctx.loadLongword(nam + namESA)
	if err != nil {
		return err
	}

	esl, err := ctx.loadByte(nam + namESL)
	if err != nil {
		return err
	}

	expanded, err := ctx.loadFixedString(esa, int(esl))
	if err != nil {
		return err
	}

	device, _, found := strings.Cut(expanded, ":")
	if esa == 0 || !found {
		return nil
	}

	return ctx.storeResultant(nam, fileName{Dev: device + ":", Dir: "[]", Type: ".LOG", Ver: ";"})
}

// ppfDisplaySTV is the base of $DISPLAY's FAB$L_STV for an indirect
// accessor (see displayIndirect).
const ppfDisplaySTV = 0x7FF9C000

// parseIndirect is the rest of $PARSE once name processing has led to a
// process-permanent file: the NAM's DVI is the logical name, its DID
// zero, and FAB$L_DEV and FAB$L_SDC both the device's characteristics
// (VMS 7.1). A name whose file has been closed is RMS$_DEV, as a device
// that isn't there (unconfirmed).
func (ctx *Context) parseIndirect(fab, nam uint32, p parsedName) (sts, stv uint32, err error) {
	e, ok := ctx.Files.Permanent(p.Permanent.IFI)
	if !ok {
		return rmsDeviceError, ssNoSuchDevice, nil
	}

	if err := ctx.storeDVI(nam, p.Lookup); err != nil {
		return 0, 0, err
	}

	for _, off := range []uint32{fabDEV, fabSDC} {
		if err := ctx.storeLongword(fab+off, e.characteristics); err != nil {
			return 0, 0, err
		}
	}

	return rmsNormal, 0, nil
}

// indirectAccess checks an indirect accessor's record operation against
// the access of the open that made the file (FAB$B_FAC is ignored for
// an indirect accessor): need is the access the operation takes. It
// returns 0 when the operation may go on, which it always may on a
// stream that isn't indirect, or the RMS$_FAC it stored in the RAB.
func (ctx *Context) indirectAccess(rabAddr uint32, need byte) (uint32, error) {
	isi, err := ctx.loadWord(rabAddr + rabISI)
	if err != nil {
		return 0, err
	}

	e, ok := ctx.Files.indirectStream(isi)
	if !ok || e.handle.Access&need != 0 {
		return 0, nil
	}

	return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsFACNotAllowed)
}

// printAccessorControl is the two control bytes a print file accessor's
// $PUT gives its record, isi its RAB$W_ISI: the bytes at RAB$L_RHB, when
// the accessor's FAB had print file carriage control at $OPEN
// (FAB$M_PRN in FAB$V_PPF_RAT) and the RAB has a record header buffer;
// nil for any other accessor. It is how a program copies a print file's
// records to SYS$OUTPUT with their own carriage control, as VMS 7.1's
// TYPE does: each record of a print file typed into a procedure's log,
// itself a print file, had the control bytes it had in its own file
// (testdata/fil211's T02 and T03).
func (ctx *Context) printAccessorControl(rabAddr uint32, isi uint16) ([]byte, error) {
	if !isIndirect(isi) || wordRAT(isi)&ratPRN == 0 {
		return nil, nil
	}

	rhb, err := ctx.loadLongword(rabAddr + rabRHB)
	if err != nil || rhb == 0 {
		return nil, err
	}

	return ctx.loadBytes(rhb, 2)
}

// indirectRecord is the record an indirect accessor's $PUT writes to a
// VFC file, isi its RAB$W_ISI: the fixed control the record attributes
// the accessor's FAB had at $OPEN (FAB$V_PPF_RAT) call for, then the
// record. On a print file (two bytes of fixed control, RAT=PRN) a
// carriage return accessor's control is "a line feed before, a carriage
// return after" (01 8D, as DCL's own records), a FORTRAN accessor's
// record gives its first byte, its carriage control, to the fixed control
// (ftnPrintControl) instead of to the data, and a print file accessor's
// control is the two bytes it gave, own (printAccessorControl);
// otherwise the control is zeros (unconfirmed). A stream that isn't
// indirect, or a file without fixed control, gets the record as it is.
func (ctx *Context) indirectRecord(isi uint16, h *FileHandle, record, own []byte) []byte {
	if !isIndirect(isi) || h.File == nil {
		return record
	}

	ra := h.File.Header.RecordAttributes
	if ra.VfcSize == 0 {
		return record
	}

	control := make([]byte, ra.VfcSize)

	if ra.VfcSize == 2 && ra.Attributes&ratPRN != 0 {
		switch rat := wordRAT(isi); {
		case len(own) == 2:
			copy(control, own)
		case rat&ratFTN != 0:
			c := byte(' ')
			if len(record) > 0 {
				c, record = record[0], record[1:]
			}

			copy(control, ftnPrintControl(c))
		case rat&ratCR != 0:
			copy(control, dclRecordControl)
		}
	}

	return append(control, record...)
}
