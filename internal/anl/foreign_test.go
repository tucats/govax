package anl

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// pagedReport is lines laid out on pages as a terminal shows them, the
// page headers' times fixed, and the closing command line left out when
// noCommand says so.
func pagedReport(t *testing.T, title string, lines []Line, noCommand bool) string {
	t.Helper()

	var b bytes.Buffer

	p := NewPager(&b, title, "DUA1:[MSG157]T.TXT;1", "ANALYZE")
	p.Now = func() time.Time { return time.Date(2026, time.December, 8, 9, 8, 7, 0, time.UTC) }

	if err := p.Write(lines); err != nil {
		t.Fatal(err)
	}

	if !noCommand {
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
	}

	return b.String()
}

// TestNotVAXObject checks ANALYZE/OBJECT's report of a text file, as
// VMS 7.1's ANALYZE wrote it (testdata/msg157's K04): each record an
// invalid type code with its dump, and a summary of the Alpha's record
// types that counts none of them.
func TestNotVAXObject(t *testing.T) {
	rep := AnalyzeObject([][]byte{[]byte("hello"), []byte("world")}, ObjectOptions{})

	if rep.Errors != 2 {
		t.Errorf("got %d errors, want 2", rep.Errors)
	}

	got := pagedReport(t, TitleObject, rep.Lines, false)

	for _, want := range []string{
		"ANALYZ V07-04\n\n***  Object record 1 contains invalid type code 104:\n" +
			"\t" + dumpHeading + "\n\t" + dumpUnderline + "\n" +
			"\t          6F 6C 6C 65 68|  0000  |hello   |\n\n\n" +
			"***  Object record 2 contains invalid type code 119:\n",
		"Record Type\tCount\tTotal Bytes\n\nOBJ$C_DBG\t    0\t     0\nOBJ$C_TBT\t    0\t     0\n" +
			"EOBJ$C_EMH\t    0\t     0\nEOBJ$C_EEOM\t    0\t     0\nEOBJ$C_EGSD\t    0\t     0\n" +
			"EOBJ$C_ETIR\t    0\t     0\nEOBJ$C_EDBG\t    0\t     0\nEOBJ$C_ETBT\t    0\t     0\n\n" +
			"Totals\t\t    0\t     0\n\n\nThe analysis uncovered 2 errors.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the report lacks\n%s\ngot:\n%s", want, got)
		}
	}

	if strings.Contains(got, "This is an OpenVMS VAX object file") {
		t.Errorf("a text file is called an object file:\n%s", got)
	}
}

// TestEmptyObject checks the report of an empty file: an empty first
// page, the summary on the second, and no errors.
func TestEmptyObject(t *testing.T) {
	rep := AnalyzeObject(nil, ObjectOptions{})

	if rep.Errors != 0 {
		t.Errorf("got %d errors, want 0", rep.Errors)
	}

	got := pagedReport(t, TitleObject, rep.Lines, false)

	if n := strings.Count(got, "\f"); n != 2 {
		t.Errorf("got %d pages, want 2:\n%s", n, got)
	}

	if !strings.Contains(got, "EOBJ$C_EMH") || !strings.Contains(got, "The analysis uncovered NO errors.") {
		t.Errorf("the summary isn't the Alpha's, or has errors:\n%s", got)
	}
}

// TestNotImage checks ANALYZE/IMAGE's report of a file that isn't an
// image, as VMS 7.1's ANALYZE wrote it (testdata/msg157's K04): one
// error, and no closing command line.
func TestNotImage(t *testing.T) {
	rep := NotImage()

	if rep.Errors != 1 || !rep.NoCommand {
		t.Errorf("got %d errors, NoCommand %v; want 1, true", rep.Errors, rep.NoCommand)
	}

	got := pagedReport(t, TitleImage, rep.Lines, rep.NoCommand)

	want := "ANALYZ V07-04\n\n***  This file is not a VMS native image.\nThe analysis uncovered 1 error.\n\n\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("got:\n%q\nwant it to end:\n%q", got, want)
	}
}
