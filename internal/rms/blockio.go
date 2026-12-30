package rms

import "github.com/tucats/ods2/ondisk"

// Block I/O (Phase 81): $READ and $WRITE transfer a file's virtual blocks
// with no records. A stream does it when the FAB asked for FAB$V_BIO, or for
// FAB$V_BRO with RAB$V_BIO in the $CONNECT. RAB$L_BKT names the first block,
// 0 meaning the block after the last transfer; the transfer is RAB$W_USZ bytes
// into RAB$L_UBF ($READ) or RAB$W_RSZ bytes from RAB$L_RBF ($WRITE). The RMS
// manual gives the rules.
//
// VMS 7.1 refused a block I/O $OPEN that lets others write, without FAB$V_UPI,
// with RMS$_UPI (testdata/for81, FOR81R's first run). VMS 7.1's $READ
// transferred whole blocks, to the end of the one holding the end of file
// (testdata/idx88's dumps show its zeros), but its RAB$W_RSZ counted the bytes
// up to the end of file alone: a file of 20 bytes read as 20. It gave RMS$_FAC
// to a stream opened with FAB$V_BIO alone, without FAB$V_GET, and its RFA named
// the block a read at the end of file tried (testdata/pli137's BLK137).
// Unconfirmed: which status a record operation on a block stream gets, and a
// block operation on a record stream (RMS$_IOP here; VMS 7.1 gave it for
// $READ of a process-permanent file's stream, testdata/rms213's IB).

var (
	facBIO = byte(vmsConst("FAB$M_BIO"))
	facBRO = byte(vmsConst("FAB$M_BRO"))
	ropBIO = vmsConst("RAB$M_BIO")
	ropUIF = vmsConst("RAB$M_UIF")

	rabBKT = rabOffset("BKT")

	rmsNeedsUPI     = vmsConst("RMS$_UPI")
	rmsBadUserSize  = vmsConst("RMS$_USZ")
	rmsBadUserBuf   = vmsConst("RMS$_UBF")
	rmsBadRecordBuf = vmsConst("RMS$_RBF")
)

// blockSharing is the status for block I/O access fac with sharing shr: others
// can't write while this file is read by block unless FAB$V_UPI says the
// program looks after that.
func blockSharing(fac, shr byte) uint32 {
	if fac&(facBIO|facBRO) != 0 && shr&(shrPut|shrUpd|shrDel) != 0 && shr&shrUPI == 0 {
		return rmsNeedsUPI
	}

	return 0
}

// blockStream reports whether a stream with access fac, connected with options
// rop, transfers blocks.
func blockStream(fac byte, rop uint32) bool {
	return fac&facBIO != 0 || fac&facBRO != 0 && rop&ropBIO != 0
}

// blockHandle is what $READ and $WRITE share: the RAB's stream, if it can
// transfer blocks, and the first block to use. A nonzero status has been stored.
func (ctx *Context) blockHandle(rabAddr uint32) (*FileHandle, uint32, uint32, error) {
	h, sts, err := ctx.streamOf(rabAddr)
	if err != nil || sts != 0 {
		return nil, 0, sts, err
	}

	fail := func(status uint32) (*FileHandle, uint32, uint32, error) {
		sts, err := storeStatus(ctx, rabAddr, rabSTS, rabSTV, status)

		return nil, 0, sts, err
	}

	if h.IsTape() {
		return h, 0, 0, nil
	}

	if h.IsConsole() || h.IsRecordDevice() {
		return fail(rmsIOP)
	}

	if !h.stream.blocks {
		return fail(rmsIOP)
	}

	vbn, err := ctx.loadLongword(rabAddr + rabBKT)
	if err != nil {
		return nil, 0, 0, err
	}

	if vbn == 0 {
		vbn = max(h.stream.nextBlock, 1)
	}

	return h, vbn, 0, nil
}

// lastDataBlock is the last block of h's file that holds data. An indexed
// file's are all its blocks: its header's end of file is 0 until RMS first
// extends it, and VMS 7.1's $READ read every allocated block all the same
// (testdata/idx88's S2, S64, and S65, whose ends of file were 0; and where it
// isn't 0, it's the block after the allocation).
func (h *FileHandle) lastDataBlock() uint32 {
	if isIndexed(h.File) {
		return h.File.Blocks()
	}

	ra := h.File.Header.RecordAttributes
	if ra.FirstFreeByte == 0 && ra.EndOfFileBlock > 0 {
		return ra.EndOfFileBlock - 1
	}

	return ra.EndOfFileBlock
}

// dataEnd is how many bytes of h's file a block read can reach: up to its
// end of file's byte, or an indexed file's every block (see lastDataBlock).
func (h *FileHandle) dataEnd() int64 {
	if isIndexed(h.File) {
		return int64(h.File.Blocks()) * ondisk.BlockSize
	}

	ra := h.File.Header.RecordAttributes
	if ra.EndOfFileBlock == 0 {
		return 0
	}

	return int64(ra.EndOfFileBlock-1)*ondisk.BlockSize + int64(ra.FirstFreeByte)
}

// SysRead implements SYS$READ (RAB at argv[0]): whole blocks from the file into
// the user's buffer, RAB$W_RSZ saying how many bytes of the file came and
// RAB$L_RBF where. The read stops at the end of the block holding the end of
// file, RAB$W_RSZ at the end of file's byte, and starting there or past it is
// RMS$_EOF, the RFA naming the block tried.
//
// A terminal, a mailbox, and the null device have no blocks, and a stream
// connected for blocks on one reads from the device (deviceread.go).
func SysRead(ctx *Context, argv []uint32) (uint32, error) {
	rabAddr := argv[0]

	if sts, handled, err := ctx.readDevice(rabAddr); handled || err != nil {
		return sts, err
	}

	h, vbn, sts, err := ctx.blockHandle(rabAddr)
	if err != nil || h == nil {
		return sts, err
	}

	if h.IsTape() {
		return ctx.tapeRAB("READ", rabAddr, h)
	}

	if h.stream.fac&facGet == 0 {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsFACNotAllowed)
	}

	usz, err := ctx.loadWord(rabAddr + rabUSZ)
	if err != nil {
		return 0, err
	}

	ubf, err := ctx.loadLongword(rabAddr + rabUBF)
	if err != nil {
		return 0, err
	}

	switch {
	case usz == 0:
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsBadUserSize)
	case ubf == 0:
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsBadUserBuf)
	}

	if err := h.flushWriter(); err != nil {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsDeviceError)
	}

	left := h.dataEnd() - int64(vbn-1)*ondisk.BlockSize
	if left <= 0 {
		if err := ctx.storeWord(rabAddr+rabRSZ, 0); err != nil {
			return 0, err
		}

		if err := ctx.storeRFA(rabAddr, rfa{vbn: vbn}); err != nil {
			return 0, err
		}

		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsEOF)
	}

	// The transfer is whole blocks, as far as the block holding the end of
	// file, but RAB$W_RSZ counts the bytes up to the end of file alone.
	last := h.lastDataBlock()
	want := min(int64(usz), int64(last-vbn+1)*ondisk.BlockSize)
	rsz := min(want, left)
	data := make([]byte, 0, want)
	block := make([]byte, ondisk.BlockSize)

	for b := vbn; int64(len(data)) < want; b++ {
		if err := h.File.ReadBlock(b, block); err != nil {
			return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsDeviceError)
		}

		data = append(data, block[:min(want-int64(len(data)), ondisk.BlockSize)]...)
	}

	for i, b := range data {
		if err := ctx.storeByte(ubf+uint32(i), b); err != nil {
			return 0, err
		}
	}

	h.stream.nextBlock = vbn + uint32((want+ondisk.BlockSize-1)/ondisk.BlockSize)
	ctx.countIO(0, 1)

	for _, store := range []func() error{
		func() error { return ctx.storeWord(rabAddr+rabRSZ, uint16(rsz)) },
		func() error { return ctx.storeLongword(rabAddr+rabRBF, ubf) },
		func() error { return ctx.storeRFA(rabAddr, rfa{vbn: vbn}) },
	} {
		if err := store(); err != nil {
			return 0, err
		}
	}

	return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsNormal)
}

// SysWrite implements SYS$WRITE (RAB at argv[0]): RAB$W_RSZ bytes from
// RAB$L_RBF to the file from the block named, the last block's rest zeros. The
// file grows as it needs to, and the end of file follows a write past it.
func SysWrite(ctx *Context, argv []uint32) (uint32, error) {
	rabAddr := argv[0]

	h, vbn, sts, err := ctx.blockHandle(rabAddr)
	if err != nil || h == nil {
		return sts, err
	}

	if h.IsTape() {
		return ctx.tapeRAB("WRITE", rabAddr, h)
	}

	if h.stream.fac&facWrite == 0 {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsFACNotAllowed)
	}

	rsz, err := ctx.loadWord(rabAddr + rabRSZ)
	if err != nil {
		return 0, err
	}

	rbf, err := ctx.loadLongword(rabAddr + rabRBF)
	if err != nil {
		return 0, err
	}

	if rbf == 0 {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsBadRecordBuf)
	}

	text, err := ctx.loadFixedString(rbf, int(rsz))
	if err != nil {
		return 0, err
	}

	if err := h.flushWriter(); err != nil {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsDeviceError)
	}

	blocks := (uint32(rsz) + ondisk.BlockSize - 1) / ondisk.BlockSize
	data := make([]byte, int(blocks)*ondisk.BlockSize)
	copy(data, text)

	off := int64(vbn-1) * ondisk.BlockSize
	if err := h.writeInPlace(off, data); err != nil {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsDeviceError)
	}

	if end := off + int64(len(data)); end > h.endOfFile() {
		h.File.SetEndOfFile(uint32(end/ondisk.BlockSize)+1, 0)
	}

	h.written = true
	h.stream.nextBlock = vbn + blocks
	ctx.countIO(0, 1)

	if err := ctx.storeRFA(rabAddr, rfa{vbn: vbn}); err != nil {
		return 0, err
	}

	return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsNormal)
}

// flushWriter puts what h's Writer holds on the disk, for an operation that goes
// to the blocks itself, and has it start again from the end of file each time
// from here on.
func (h *FileHandle) flushWriter() error {
	if h.Writer == nil {
		return nil
	}

	if err := h.Writer.Flush(); err != nil {
		return err
	}

	h.Writer.SetShared(true)
	h.stream.fresh = true

	return nil
}

// SysDisconnect implements SYS$DISCONNECT (RAB at argv[0]): the stream ends and
// the file stays open, for another $CONNECT. What it holds goes to the disk, and
// its record locks are given up.
func SysDisconnect(ctx *Context, argv []uint32) (uint32, error) {
	rabAddr := argv[0]

	isi, err := ctx.loadWord(rabAddr + rabISI)
	if err != nil {
		return 0, err
	}

	if isIndirect(isi) {
		if err := ctx.storeWord(rabAddr+rabISI, 0); err != nil {
			return 0, err
		}

		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsNormal)
	}

	h, sts, err := ctx.streamOf(rabAddr)
	if err != nil || sts != 0 {
		return sts, err
	}

	if h.IsTape() {
		return ctx.tapeRAB("DISCONNECT", rabAddr, h)
	}

	if !h.IsConsole() && !h.IsRecordDevice() {
		h.locks.release()

		if err := h.flushWriter(); err != nil {
			return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsDeviceError)
		}
	}

	if err := ctx.storeWord(rabAddr+rabISI, 0); err != nil {
		return 0, err
	}

	return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsNormal)
}

// SysSpace implements SYS$SPACE (RAB at argv[0]; PHASE-129's A.17): a
// block stream's place moved RAB$L_BKT blocks, forward if positive and
// back if negative, from the block the next transfer would use; RAB$L_STV
// the blocks actually skipped, always positive. From the RMS manual: "The
// Space service is intended primarily for use with magnetic tape files ...
// For disk files, the next block pointer (NBP) is updated to reflect the
// new sequential operation position." A move back stops at the file's
// first block, and one forward at the block after its last data
// (unconfirmed: what VMS does past either end). A record stream's is
// RMS$_IOP, as $READ's.
func SysSpace(ctx *Context, argv []uint32) (uint32, error) {
	rabAddr := argv[0]

	h, sts, err := ctx.streamOf(rabAddr)
	if err != nil || sts != 0 {
		return sts, err
	}

	if h.IsTape() {
		return ctx.tapeRAB("SPACE", rabAddr, h)
	}

	if h.IsConsole() || h.IsRecordDevice() || !h.stream.blocks {
		return storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsIOP)
	}

	count, err := ctx.loadLongword(rabAddr + rabBKT)
	if err != nil {
		return 0, err
	}

	from := int64(max(h.stream.nextBlock, 1))
	to := from + int64(int32(count))
	to = max(to, 1)
	to = min(to, int64(h.lastDataBlock())+1)

	h.stream.nextBlock = uint32(to)

	skipped := to - from
	if skipped < 0 {
		skipped = -skipped
	}

	sts, err = storeStatus(ctx, rabAddr, rabSTS, rabSTV, rmsNormal)
	if err != nil {
		return 0, err
	}

	return sts, ctx.storeLongword(rabAddr+rabSTV, uint32(skipped))
}
