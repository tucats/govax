package link

import (
	"fmt"

	"github.com/tucats/govax/internal/obj"
)

// What LINK says about an input file whose records aren't an object
// module's, as VMS 7.1's LINK said it (testdata/msg157's K01). An object
// file is a sequence of records, each starting with its type code: a
// module begins with a header record (type 0, its subtype the main
// header, 0) and ends with an end of module record (type 3, or 7 for the
// word form). LINK's first pass reads the records in order:
//
//   - a type code past the last one the object language has (7) is
//     RECTYP, "file F record N is illegal (T.)";
//   - a record of a good type that no main header has begun a module
//     for is SEQNCE, "illegal record sequence" (a header record of zeros,
//     as an image's later blocks are, names no module and begins none);
//   - a file that ends inside a module, or without one, is NOEOM, and the
//     module is then one with ERRORS.
//
// The link then makes no image (NOIMGFIL), and LINK's second pass, which
// reads the records again for their text, reports each record of a type
// it doesn't know once more, as ILLRECTYP. A file with no records is
// EMPTYFILE, a warning: the link goes on without a module from it.

// maxRecordType is the last record type code of the VAX object language
// (OBJ$C_MAXRECTYP: EOMW, 7).
const maxRecordType = 7

// BadObject is what LINK's two passes said about an input file whose
// records aren't an object module's (ScanObject). Pass1 are the first
// pass's messages, NOEOM and ERRORS last; Pass2 the second pass's.
type BadObject struct {
	Pass1, Pass2 []Message
}

// BadObjects is the failure of a link some of whose input files were bad
// objects (bad, in the order the link read them): each one's first
// pass's messages, NOIMGFIL, the messages about symbols left undefined
// by the link of the other modules (undefined: NUDFSYMS and its UDFSYMs),
// then each one's second pass's, with NOIMGFIL's status, as VMS 7.1's
// LINK said it for an image named as an object (testdata/link68's E3).
// That several bad files' first passes come before the second passes of
// any is govax's reading of LINK's two passes (unconfirmed).
func BadObjects(bad []*BadObject, undefined []Message) *FatalError {
	var messages []Message

	for _, b := range bad {
		messages = append(messages, b.Pass1...)
	}

	messages = append(messages, Message{'E', "NOIMGFIL", "image file not created"})
	messages = append(messages, undefined...)

	for _, b := range bad {
		messages = append(messages, b.Pass2...)
	}

	return &FatalError{Messages: messages}
}

// Undefined are the messages of messages, a link's, that say which
// symbols it left undefined: NUDFSYMS and each UDFSYM.
func Undefined(messages []Message) []Message {
	var out []Message

	for _, m := range messages {
		if m.Ident == "NUDFSYMS" || m.Ident == "UDFSYM" {
			out = append(out, m)
		}
	}

	return out
}

// ScanObject reads records, the records of the input file named file, as
// LINK's first pass reads an object file's (this file's opening
// comment). It returns nil if they have the form of object modules, for
// the decoder and obj.Check to read; EmptyFile says when there are none.
func ScanObject(records [][]byte, file string) *BadObject {
	var (
		b        BadObject
		inModule bool
		ended    bool
	)

	inModuleText := "\n\tin module  file " + file

	for i, rec := range records {
		if len(rec) == 0 {
			continue
		}

		t := rec[0]

		switch {
		case t > maxRecordType:
			b.Pass1 = append(b.Pass1, Message{'W', "RECTYP", fmt.Sprintf("file %s record %d is illegal (%d.)", file, i+1, t)})
			b.Pass2 = append(b.Pass2, Message{'W', "ILLRECTYP", fmt.Sprintf("illegal record type (%d.)\n\tin module  record %d file %s", t, i+1, file)})

		case !inModule && moduleStart(rec):
			inModule = true

		case !inModule:
			b.Pass1 = append(b.Pass1, Message{'W', "SEQNCE", "illegal record sequence" + inModuleText})

		case obj.RecordType(t) == obj.RecEOM || obj.RecordType(t) == obj.RecEOMW:
			inModule, ended = false, true
		}
	}

	if len(b.Pass1) == 0 {
		return nil
	}

	if inModule || !ended {
		b.Pass1 = append(b.Pass1, Message{'W', "NOEOM", "no end-of-module record found" + inModuleText})
	}

	b.Pass1 = append(b.Pass1, Message{'E', "ERRORS", "compilation errors" + inModuleText})

	return &b
}

// EmptyFile is LINK's warning for an input file with no records, which
// gives the link no module (testdata/msg157's K01: EMPTY.OBJ, and an empty
// directory file).
func EmptyFile(file string) Message {
	return Message{'W', "EMPTYFILE", "no modules found in file " + file}
}

// mhdStructureLevel and mhdNameOffset are where a main header record's
// structure level and module name (a counted string) are: after the
// record type and the header type, and after the structure level and the
// maximum record size (a word).
const (
	mhdStructureLevel = 2
	mhdNameOffset     = 5
)

// moduleStart says rec is a main header that begins a module: a header
// record (type 0) of type MHD, of the object language's structure level
// (0), with a module name of 1 to 31 characters. An image's second block,
// which starts with two zeros, is not one: VMS 7.1's LINK said SEQNCE of
// it (testdata/msg157's K01, X.EXE's record 2).
func moduleStart(rec []byte) bool {
	if len(rec) <= mhdNameOffset || obj.RecordType(rec[0]) != obj.RecHDR || obj.HeaderType(rec[1]) != obj.HdrMHD ||
		rec[mhdStructureLevel] != obj.StructureLevel {
		return false
	}

	n := int(rec[mhdNameOffset])

	return n >= 1 && n <= obj.MaxNameLength && mhdNameOffset+1+n <= len(rec)
}
