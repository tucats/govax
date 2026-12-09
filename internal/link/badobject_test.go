package link

import (
	"strings"
	"testing"
)

// TestScanObjectText checks what LINK says of a text file named as an
// object, as VMS 7.1's LINK said it of T.TXT (testdata/msg157's K01):
// each line a record of a type past the object language's, RECTYP in
// the first pass and ILLRECTYP in the second, and a module never begun,
// NOEOM and ERRORS.
func TestScanObjectText(t *testing.T) {
	const file = "DUA1:[MSG157]T.TXT;1"

	bad := ScanObject([][]byte{[]byte("hello"), []byte("world")}, file)
	if bad == nil {
		t.Fatal("a text file is an object file")
	}

	got := BadObjects([]*BadObject{bad}, nil).Error()

	want := strings.Join([]string{
		"%LINK-W-RECTYP, file DUA1:[MSG157]T.TXT;1 record 1 is illegal (104.)",
		"%LINK-W-RECTYP, file DUA1:[MSG157]T.TXT;1 record 2 is illegal (119.)",
		"%LINK-W-NOEOM, no end-of-module record found",
		"\tin module  file DUA1:[MSG157]T.TXT;1",
		"%LINK-E-ERRORS, compilation errors",
		"\tin module  file DUA1:[MSG157]T.TXT;1",
		"%LINK-E-NOIMGFIL, image file not created",
		"%LINK-W-ILLRECTYP, illegal record type (104.)",
		"\tin module  record 1 file DUA1:[MSG157]T.TXT;1",
		"%LINK-W-ILLRECTYP, illegal record type (119.)",
		"\tin module  record 2 file DUA1:[MSG157]T.TXT;1",
	}, "\n")

	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestScanObjectSequence checks a record of a good type outside a
// module: SEQNCE, for a header record that begins none (an image's
// block of zeros), and nil for a real module.
func TestScanObjectSequence(t *testing.T) {
	zeros := make([]byte, 8)

	bad := ScanObject([][]byte{zeros}, "F")
	if bad == nil || len(bad.Pass1) == 0 || bad.Pass1[0].Ident != "SEQNCE" {
		t.Fatalf("a block of zeros: got %+v, want SEQNCE first", bad)
	}

	// A main header for module "M" (structure level 0, maximum record
	// size 512), then an end of module record of success.
	mhd := []byte{0, 0, 0, 0x00, 0x02, 1, 'M', 1, '1'}
	eom := []byte{3, 0}

	if bad := ScanObject([][]byte{mhd, eom}, "F"); bad != nil {
		t.Errorf("a module: got %+v, want nil", bad)
	}
}

// TestBadObjectsUndefined checks where the other modules' undefined
// symbols go: after NOIMGFIL, before the second pass's messages, as
// VMS's LINK put them (testdata/link68's E3).
func TestBadObjectsUndefined(t *testing.T) {
	bad := ScanObject([][]byte{{176}}, "F")

	undefined := Undefined([]Message{
		{'W', "NUDFSYMS", "1 undefined symbol:"},
		{'I', "UDFSYM", "\tX "},
		{'W', "USRTFR", "image has no user transfer address"},
	})

	var idents []string
	for _, m := range BadObjects([]*BadObject{bad}, undefined).Messages {
		idents = append(idents, m.Ident)
	}

	want := "RECTYP NOEOM ERRORS NOIMGFIL NUDFSYMS UDFSYM ILLRECTYP"
	if got := strings.Join(idents, " "); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
