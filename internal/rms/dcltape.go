package rms

import (
	"errors"
	"strconv"
)

// DCL's OPEN, READ, WRITE, and CLOSE of a file on a labeled tape (Phase
// 200), as VMS 7.1's did them (testdata/rms200's C07): OPEN/WRITE makes
// a sequential file of VFC records with print-file carriage control, two
// bytes of it, in blocks of 512 bytes, as DCL's $CREATE asks for, and
// each WRITE is a record with DCL's fixed control; OPEN/READ reads the
// file from its start; OPEN/APPEND and OPEN/READ/WRITE open it to write
// after its end. The record stream is rmstape.go's.

// dclTapeBlockSize is the block size of a file DCL's OPEN makes on a tape
// (VMS 7.1's DCL.TXT: HDR2's block length 512, rms200's scratch.tap).
const dclTapeBlockSize = 512

// openDCLTape opens p, a name on the labeled tape key, as OPEN does with
// access a, and gives the file, or the RMS status for why not.
func (ctx *Context) openDCLTape(p parsedName, key string, a DCLAccess) (*DCLFile, uint32) {
	n := tapeNameOf(p, key)

	if n.Wild() {
		return nil, rmsWildcardError
	}

	// The job needs one left of its open file limit.
	if sts := ctx.fileQuota(); sts != 0 {
		return nil, sts
	}

	fac := a.fac()

	var (
		t       *tapeRecords
		name    string
		version int
		sts     uint32
	)

	if a.creates() {
		attr := a.recordAttributes()

		fat := tapeFAT(byte(attr.Format), attr.Attributes, attr.MaxRecordSize, attr.VfcSize)

		if n.HasVersion && n.Version != "" {
			if v, ok := parseOpenVersion(n.Version); ok {
				version = int(v)
			}
		}

		// The expiration date is the ACP's, the day it's made (VMS 7.1's
		// DCL.TXT, testdata/rms200's scratch.tap).
		c := TapeCreate{
			Name:             n.File() + ";" + strconv.Itoa(version),
			Attributes:       &ACPAttributes{RecordAttributes: fat},
			RecordAttributes: true,
			Today:            ctx.Session.Mounts.tapeToday(),
			BlockSize:        dclTapeBlockSize,
		}

		var info TapeFileInfo

		t, info, sts, _ = ctx.createTapeRecords(key, c)
		if sts != 0 {
			return nil, sts
		}

		name, version = info.Name, info.Version
	} else {
		files, err := ctx.Session.TapeFiles(n)

		var notFound *NotFoundError

		switch {
		case errors.As(err, &notFound) || err == nil && len(files) == 0:
			return nil, rmsFileNotFound
		case err != nil:
			sts, _ := tapeACPStatus(err)

			return nil, sts
		}

		t, sts, _, _ = ctx.openTapeRecords(n, files[0], fac&facPut != 0)
		if sts != 0 {
			return nil, sts
		}

		name, version = files[0].Name, files[0].Version
	}

	h := &FileHandle{tape: t, Access: fac}

	return &DCLFile{
		Name: n.Spec(name, version), Device: key, ctx: ctx, handle: h, ifi: ctx.Files.Alloc(h),
	}, 0
}

// getTape is DCLFile.Get of a tape file: its next record without its
// fixed control.
func (f *DCLFile) getTape() ([]byte, uint32) {
	t := f.handle.tape

	if f.handle.Access&facGet == 0 {
		return nil, rmsFACNotAllowed
	}

	// DCL's READ waits for no volume of a set: a need is a failure
	// (no Context, no AwaitTapeVolume).
	record, sts, _ := t.next(nil)
	if sts != 0 {
		return nil, sts
	}

	if n := t.vfcSize(); len(record) >= n {
		record = record[n:]
	}

	return record, rmsNormal
}

// putTape is DCLFile.Put of a tape file: record at its end, with DCL's
// fixed control for two bytes of it (zeros for any other size).
func (f *DCLFile) putTape(record []byte) uint32 {
	t := f.handle.tape

	control := make([]byte, t.vfcSize())
	if len(control) == len(dclRecordControl) {
		copy(control, dclRecordControl)
	}

	sts, _ := t.put(nil, f.handle.Access, append(control, record...))

	return sts
}

// TapeRecordFormat is the record format and record attributes of f, a
// file on a tape, as its labels give them, without the "no spanned
// records" the ACP adds (APPEND compares them with its inputs'); ok is
// false for a file not on a tape.
func (f *DCLFile) TapeRecordFormat() (format, attributes uint8, ok bool) {
	if f == nil || f.handle == nil || f.handle.tape == nil {
		return 0, 0, false
	}

	fat := f.handle.tape.attributes.RecordAttributes

	return fat[0] & 0x0F, fat[1] &^ fatNoSpan, true
}
