package rms

import (
	"bytes"
	"testing"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// writeStreamLFFile writes text to a new Stream_LF file named name in the
// MFD of the fixture's DUA0, block by block, as a host program would.
func writeStreamLFFile(t *testing.T, f *createFixture, name string, text []byte) {
	t.Helper()

	vol, _ := f.ctx.Mounts.Lookup("DUA0")

	mfd, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		t.Fatalf("OpenDirectory(MFD): %v", err)
	}

	bm, err := mfd.Device.Bitmap()
	if err != nil {
		t.Fatalf("Bitmap: %v", err)
	}

	ib, err := mfd.Device.IndexBitmap()
	if err != nil {
		t.Fatalf("IndexBitmap: %v", err)
	}

	file, err := vol.CreateFile(mfd, name, ondisk.RecAttr{Format: ondisk.RecordFormatStreamLF}, bm, ib)
	if err != nil {
		t.Fatalf("CreateFile(%s): %v", name, err)
	}

	writeBlocks(t, file, text)
}

// writeBlocks writes text to file from its first block and closes it with
// its end where text's is.
func writeBlocks(t *testing.T, file *volume.File, text []byte) {
	t.Helper()

	for vbn := uint32(1); int(vbn-1)*ondisk.BlockSize < len(text); vbn++ {
		block := make([]byte, ondisk.BlockSize)
		copy(block, text[int(vbn-1)*ondisk.BlockSize:])

		if err := file.WriteBlock(vbn, block); err != nil {
			t.Fatalf("WriteBlock(%d): %v", vbn, err)
		}
	}

	if err := file.CloseWithFinalByte(uint16(len(text) % ondisk.BlockSize)); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// TestSysGet_streamRecordLimit: a Stream_LF record longer than the largest
// buffer $GET can be given (maxStreamRecord) is cut there, not read whole into
// memory (SECURITY.md, S2-9). $GET gives what fits in the buffer with
// RMS$_RTB and RAB$L_STV the length it was cut to; the next $GET reads the
// record after it; one of exactly the limit is read whole.
func TestSysGet_streamRecordLimit(t *testing.T) {
	f := newCreateFixture(t, true)

	exact := bytes.Repeat([]byte{'E'}, maxStreamRecord)
	text := []byte("SHORT\n")
	text = append(text, bytes.Repeat([]byte{'L'}, 70000)...)
	text = append(text, "\nNEXT\n"...)
	text = append(text, exact...)
	text = append(text, "\nLAST\n"...)
	writeStreamLFFile(t, f, "LONG.TXT", text)

	openAndConnectForRead(t, f.ctx, "LONG.TXT")

	putByte(t, f.ctx, testRabAddr+rabRAC, racSeq)
	putLongwordAt(t, f.ctx, testRabAddr+rabUBF, testRecordAddr)

	get := func(usz uint16) (uint32, uint32, []byte) {
		t.Helper()

		putWord(t, f.ctx, testRabAddr+rabUSZ, usz)

		r0, err := SysGet(f.ctx, []uint32{testRabAddr})
		if err != nil {
			t.Fatalf("SysGet: %v", err)
		}

		rsz := readWord(t, f.ctx, testRabAddr+rabRSZ)
		got := make([]byte, rsz)

		for i := range got {
			got[i] = readByte(t, f.ctx, testRecordAddr+uint32(i))
		}

		return r0, readLongword(t, f.ctx, testRabAddr+rabSTV), got
	}

	if r0, _, got := get(512); r0 != rmsNormal || string(got) != "SHORT" {
		t.Errorf("first $GET: %#x %q, want RMS$_NORMAL SHORT", r0, got)
	}

	// A buffer as large as a record can be: the cut record fills
	// maxStreamRecord of it, with RMS$_RTB.
	if r0, stv, got := get(0xFFFF); r0 != rmsRecordTruncated || stv != maxStreamRecord || len(got) != maxStreamRecord || got[0] != 'L' {
		t.Errorf("long record's $GET: %#x, STV %d, %d bytes; want RMS$_RTB, %d, %d", r0, stv, len(got), maxStreamRecord, maxStreamRecord)
	}

	if r0, _, got := get(512); r0 != rmsNormal || string(got) != "NEXT" {
		t.Errorf("$GET after the long record: %#x %q, want RMS$_NORMAL NEXT", r0, got)
	}

	if r0, _, got := get(0xFFFF); r0 != rmsNormal || !bytes.Equal(got, exact) {
		t.Errorf("record of exactly the limit: %#x, %d bytes; want RMS$_NORMAL, %d", r0, len(got), maxStreamRecord)
	}

	if r0, _, got := get(512); r0 != rmsNormal || string(got) != "LAST" {
		t.Errorf("last $GET: %#x %q, want RMS$_NORMAL LAST", r0, got)
	}
}
