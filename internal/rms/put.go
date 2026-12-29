package rms

// SysPut implements SYS$PUT: given a RAB's VAX address (argv[0] — SYS$PUT
// takes exactly one argument, like SYS$CONNECT and unlike SYS$CREATE which
// also takes a FAB), writes one sequential record to whatever file the RAB
// is currently connected to (via SYS$CONNECT — see connect.go), reading
// the record's bytes out of emulated VAX memory at the address and length
// the calling program set in the RAB's own RAB$L_RBF/RAB$W_RSZ fields.
//
// # A quick Go note for readers new to the language
//
// argv is a slice (Go's dynamically-sized array type) of uint32 VAX
// memory addresses — every service handler in this emulator is called
// with the same "(argv []uint32) (uint32, error)" shape (see
// internal/corevms's ServiceTable), so argv[0] is simply "the first, and in
// SYS$PUT's case only, argument the calling VAX program passed". The
// (uint32, error) the function returns is Go's ordinary two-result
// convention for "here's the value, and here's whether producing it
// failed": the uint32 becomes register R0 back in the emulated VAX
// program (the real system-service return-status convention), and a
// non-nil error means something went wrong at the Go/emulator level
// (bad memory access) rather than an ordinary RMS-level failure the VAX
// program itself is expected to check for and handle — see status.go's
// storeStatus doc comment for how those two very different kinds of
// "failure" are kept distinct throughout this package.
//
// # Access modes
//
// RAB$B_RAC asks for sequential access, or keyed access by record number on a
// file of fixed-length records (keyedput.go). Anything else, keyed access to
// a terminal or mailbox among it, is RMS$_RAC.
func SysPut(ctx *Context, argv []uint32) (uint32, error) {
	rabAddr := argv[0]

	// A RAB only ever refers to a file through the IFI SYS$CONNECT
	// already copied into its RAB$W_ISI field (rab.go's rabISI) — SYS$PUT
	// itself never touches the RAB's related FAB directly, unlike
	// SYS$CONNECT which has to chase rabFAB to find it.
	ifi, err := ctx.loadWord(rabAddr + rabISI)
	if err != nil {
		return 0, err
	}

	handle, ok := ctx.Files.LookupStream(ifi)
	if !ok {
		// This RAB was never SYS$CONNECTed (or its $CONNECT failed): RMS$_ISI,
		// as VMS 7.1 gave a $PUT after a failed $CREATE (testdata/for81,
		// FOR81R's #15).
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsInvalidISI)
	}

	if sts, err := ctx.indirectAccess(rabAddr, facPut); err != nil || sts != 0 {
		return sts, err
	}

	rac, err := ctx.loadByte(rabAddr + rabRAC)
	if err != nil {
		return 0, err
	}

	onVolume := !handle.IsConsole() && !handle.IsRecordDevice()

	if rac != racSeq && (rac != racKey || !onVolume) {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsInvalidRAC)
	}

	if onVolume && handle.stream.blocks {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsIOP)
	}

	// A real ODS-2-backed file has to have been armed for writing by
	// SYS$CONNECT (connect.go's armForFAC) before SYS$PUT can use it: a
	// nil Writer here means the FAB never asked for FAB$V_PUT access (it
	// was opened to read, say), and a $PUT is RMS$_FAC, a record
	// operation the file access doesn't allow (RMS manual, FAB$B_FAC).
	// The console case needs no such check: a FileHandle's Console field
	// is ready to write to the moment SYS$CREATE allocates it (see
	// ifi.go's FileHandle doc comment).
	relative := onVolume && handle.relativeRecords()

	if !handle.IsConsole() && !handle.IsRecordDevice() && !handle.IsTape() && handle.Writer == nil && !relative && !handle.indexedRecords() {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsFACNotAllowed)
	}

	// RAB$W_RSZ/RAB$L_RBF (rab.go) are, on SYS$PUT, both set by the
	// calling program before the call: RSZ says how many bytes long the
	// outgoing record is, and RBF is the VAX-memory address the record's
	// actual bytes live at. loadFixedString reads exactly that many bytes
	// verbatim — record data is arbitrary binary content, not a
	// NUL-terminated C string, so nothing shorter or longer than the
	// declared length would be correct (same reasoning as fabFNS's own
	// doc comment for file-specification strings).
	rsz, err := ctx.loadWord(rabAddr + rabRSZ)
	if err != nil {
		return 0, err
	}

	rbf, err := ctx.loadLongword(rabAddr + rabRBF)
	if err != nil {
		return 0, err
	}

	recordString, err := ctx.loadFixedString(rbf, int(rsz))
	if err != nil {
		return 0, err
	}

	// A Go string's bytes are already exactly what loadFixedString read
	// from VAX memory (Go strings are just immutable byte sequences —
	// converting one to []byte, as done here, never re-interprets or
	// validates the bytes as text the way it might in a language with a
	// stricter string type). record is what both the console-write and
	// the ods2 Writer.Put paths below actually consume.
	record := []byte(recordString)

	// An indirect accessor's record to a VFC file takes the fixed
	// control its record attributes call for (ppfaccess.go); anyone
	// else's, the fixed control at RAB$L_RHB (vfcControl).
	//
	// A print file accessor (FAB$M_PRN) of a process-permanent file
	// gives each record its two control bytes at RAB$L_RHB
	// (printAccessorControl): they are the record's on a print file, and
	// its carriage control at the terminal.
	var control []byte

	if ifi&ppfIFI != 0 {
		if control, err = ctx.printAccessorControl(rabAddr, ifi); err != nil {
			return 0, err
		}

		record = ctx.indirectRecord(ifi, handle, record, control)
	} else if record, err = ctx.vfcControl(rabAddr, handle, record); err != nil {
		return 0, err
	}

	// A tape file's record goes on the tape (rmstape.go).
	if handle.IsTape() {
		return ctx.putTape(rabAddr, handle, record)
	}

	// An indexed file's record goes where its keys say (indexedrecords.go).
	if onVolume && handle.indexedRecords() {
		return ctx.indexedPut(rabAddr, handle, record)
	}

	// A relative file's record goes in its cell (relative.go).
	if relative {
		return ctx.relativePut(rabAddr, handle, record)
	}

	if rac == racKey {
		return ctx.putKeyed(rabAddr, handle, record)
	}

	if handle.IsRecordDevice() {
		return putRecordDevice(ctx, rabAddr, handle, record)
	}

	if handle.IsConsole() {
		if err := ctx.awaitTerminalOutput(); err != nil {
			return 0, err
		}

		// The terminal is written a line at a time: each SYS$PUT is
		// one line, the record and a newline, but for FORTRAN carriage
		// control (ftncc.go).
		text, over := ctx.terminalText(ifi, record, control)
		if _, err := writeTerminal(handle.Console, text, over); err != nil {
			return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsDeviceError)
		}

		ctx.countIO(1, 0)
	} else {
		if sts, err := ctx.putPosition(rabAddr, handle); err != nil || sts != 0 {
			return sts, err
		}

		handle.wrote(ctx, handle.endOfFile())

		if err := handle.Writer.Put(record); err != nil {
			// A record whose block its owner's disk quota refused isn't
			// written: RMS$_EXT, with SS$_EXDISKQUOTA its STV.
			if OverQuota(err) {
				sts, err := storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsExtendFailed)
				if err != nil {
					return 0, err
				}

				return sts, ctx.storeLongword(rabAddr+rabSTV, ssExDiskQuota)
			}

			// The sibling ods2 module's rms.Writer.Put only ever
			// fails this way for a record whose length doesn't fit
			// the file's own declared record format — exactly
			// matching real RMS's RMS$_RSZ ("record size is
			// invalid"): too long for a Fixed-format file's single
			// declared size, wrong length generally for one, or
			// over the 65535-byte length-prefix limit a
			// Variable/VFC-format file's framing can represent. See
			// status.go's own rmsRecordTooBig doc comment, which
			// anticipated exactly this SYS$PUT use.
			return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsRecordTooBig)
		}

		// A VFC record's fixed control isn't counted in its length.
		handle.noteLongest(max(len(record)-int(handle.File.Header.RecordAttributes.VfcSize), 0))

		if err := ctx.storeRFA(rabAddr, rfaAt(handle.Writer.RecordOffset())); err != nil {
			return 0, err
		}

		// A $PUT leaves no current record, and the next one at the end
		// of the file (stream.go).
		handle.stream.lost()
		handle.stream.atEnd = true
	}

	return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsNormal)
}

// putPosition checks that a $PUT on a volume file may write where the
// stream is: at the end of the file, or, with RAB$V_TPT (truncate on
// put) and FAB$V_TRN access, at the next record, the file then being cut
// off there so the record ends it (RMS manual, RAB$L_ROP). It returns 0,
// or the status it stored in the RAB: RMS$_NEF away from the end without
// TPT, RMS$_FAC with TPT but without TRN.
func (ctx *Context) putPosition(rabAddr uint32, h *FileHandle) (uint32, error) {
	// A keyed $PUT left the stream's place where the end of the file was
	// (keyedput.go): the record goes there, and ends the file.
	if h.stream.heldEnd {
		h.stream.heldEnd = false
		h.truncateAt(h.stream.next)

		return 0, nil
	}

	if h.atEndOfFile() {
		return 0, nil
	}

	rop, err := ctx.loadLongword(rabAddr + rabROP)
	if err != nil {
		return 0, err
	}

	fail := func(sts uint32) (uint32, error) {
		h.stream.lost()

		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, sts)
	}

	switch {
	case rop&ropTPT == 0:
		return fail(rmsNotAtEOF)
	case h.stream.fac&facTrn == 0:
		return fail(rmsFACNotAllowed)
	}

	// The Writer is shared (a stream with TRN access changes the file in
	// place: connect.go), so its next Put starts at the new end.
	h.truncateAt(h.stream.next)

	return 0, nil
}

// vfcControl is a record $PUT writes to a sequential file of
// variable-length records with fixed control (VFC) on a volume or a
// tape: the fixed control, FAB$B_FSZ bytes from RAB$L_RHB, then the
// record (the RMS Reference Manual's RAB$L_RHB: "the address of the
// buffer that contains the fixed-length control field ... written on a
// $PUT"). With RHB 0 the control is zeros: VMS 7.1's RMS200 put "VFC.TXT
// - variable with fixed control, print" with none, and its copy on a
// tape began with two zero bytes, its longest record the text's 44
// (testdata/rms200's C02). A process-permanent file keeps its own rules
// (ppfaccess.go).
func (ctx *Context) vfcControl(rabAddr uint32, h *FileHandle, record []byte) ([]byte, error) {
	size := h.seqVFCSize()
	if size == 0 {
		return record, nil
	}

	rhb, err := ctx.loadLongword(rabAddr + rabRHB)
	if err != nil {
		return nil, err
	}

	if rhb == 0 {
		return append(make([]byte, size), record...), nil
	}

	control, err := ctx.loadBytes(rhb, size)
	if err != nil {
		return nil, err
	}

	return append(control, record...), nil
}

// seqVFCSize is the fixed control's size of a sequential VFC file on a
// volume, 0 for any other handle (the terminal, a device, a relative or
// indexed file, which keep their own).
func (h *FileHandle) seqVFCSize() int {
	if h.tape != nil {
		return h.tape.vfcSize()
	}

	if h.File == nil || h.IsConsole() || h.IsRecordDevice() || h.relativeRecords() || h.indexedRecords() {
		return 0
	}

	return h.vfcSize()
}
