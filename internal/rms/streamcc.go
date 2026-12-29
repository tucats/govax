package rms

import "github.com/tucats/ods2/ondisk"

// streamAttributes is the record attributes RMS reports for a file of
// record format format whose header holds rat: a stream file with none
// of carriage return, FORTRAN, or print carriage control has carriage
// return carriage control, and any other file has its own.
//
// VMS 7.1 showed the rule by its two views of one file
// (testdata/fil211's A01 and A02, testdata/dcl211's files): a Stream_LF
// file whose header has no carriage control is "Record attributes:
// None" to DIRECTORY/FULL, which reads the header, and "CR" to
// F$FILE_ATTRIBUTES, which opens the file. What follows from it:
//
//   - COPY's output has carriage return carriage control, since COPY
//     gives its output what RMS told it of the input, and APPEND finds
//     such an input compatible with an output that has it.
//   - A file that was open for writing has it in its header afterward
//     (OPEN/APPEND and CLOSE, with nothing written, is enough), since
//     RMS writes the attributes it holds back when it closes the file.
//
// The probe's files were Stream_LF. The Stream and Stream_CR formats are
// treated alike (the RMS Reference Manual's FAB$B_RFM: "If you intend to
// use stream record format, then specify the FAB$V_CR record
// attribute"), unconfirmed.
func streamAttributes(format ondisk.RecordFormat, rat uint8) uint8 {
	const control = ondisk.AttrFortranCC | ondisk.AttrImpliedCC | ondisk.AttrPrintCC

	if isStreamFormat(format) && rat&control == 0 {
		return rat | ondisk.AttrImpliedCC
	}

	return rat
}

// holdStreamAttributes gives h's file, which is open for writing, the
// record attributes RMS reports for it (streamAttributes), so that the
// header written when the file is closed has them.
func (h *FileHandle) holdStreamAttributes() {
	if h.File == nil {
		return
	}

	ra := &h.File.Header.RecordAttributes
	ra.Attributes = streamAttributes(ra.Format, ra.Attributes)
}
