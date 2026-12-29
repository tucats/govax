package termscript

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Printer files in probes (docs/planning/PHASE-211 - deviations
// round.md, subtask 18a): a probe's PRINTER lines, the files made empty
// and brought back with its reels, <$PRINTER_name>, and the connections'
// PRINTER_LOAD and PRINTER_UNLOAD.

// TestParseProbePrinters: PRINTER name AS "host".
func TestParseProbePrinters(t *testing.T) {
	t.Parallel()

	src := `PROBE pr
    PRINTER pages AS "vax/pages.lpt"
    PRINTER More AS "vax/more.lpt"
END PROBE
`

	p, err := ParseProbe(ProbeFile{Name: "pr/pr.probe", Src: src})
	if err != nil {
		t.Fatal(err)
	}

	want := []ProbePrinter{
		{Name: "PAGES", As: "vax/pages.lpt", Line: 2},
		{Name: "MORE", As: "vax/more.lpt", Line: 3},
	}
	if !slices.Equal(p.Printers, want) {
		t.Errorf("Printers %+v,\n want %+v", p.Printers, want)
	}

	if p.Printer("more") != &p.Printers[1] || p.Printer("none") != nil {
		t.Error("Printer finds the wrong file")
	}
}

// TestParseProbePrinterErrors: each mistake in a PRINTER is a
// SyntaxError at its line.
func TestParseProbePrinterErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, src string
		line      int
		reason    string
	}{
		{"no path", "PROBE p\n  PRINTER a\nEND PROBE\n", 2, "PRINTER is written"},
		{"quoted", "PROBE p\n  PRINTER \"a\" AS \"x\"\nEND PROBE\n", 2, "PRINTER is written"},
		{"word", "PROBE p\n  PRINTER a FROM \"x\"\nEND PROBE\n", 2, "PRINTER is written"},
		{"path unquoted", "PROBE p\n  PRINTER a AS x\nEND PROBE\n", 2, "PRINTER is written"},
		{"empty path", "PROBE p\n  PRINTER a AS \" \"\nEND PROBE\n", 2, "PRINTER is written"},
		{"more", "PROBE p\n  PRINTER a AS \"x\" BLOCKS 4\nEND PROBE\n", 2, "PRINTER is written"},
		{"twice", "PROBE p\n  PRINTER a AS \"x\"\n  PRINTER A AS \"y\"\nEND PROBE\n", 3, "PRINTER A already, at line 2"},
	}

	for _, c := range cases {
		_, err := ParseProbe(ProbeFile{Name: "p.probe", Src: c.src})

		var se *SyntaxError
		if !errors.As(err, &se) || se.Line != c.line || !strings.Contains(se.Reason, c.reason) {
			t.Errorf("%s: %v (%+v), want line %d with %q", c.name, err, se, c.line, c.reason)
		}
	}
}

// TestProbePrinters: a printer file is named in the tape directory and is
// <$PRINTER_name> to the scripts; MakeReels makes it empty, one that an
// earlier run left made anew; FetchReels brings back what the printer
// wrote and removes the file.
func TestProbePrinters(t *testing.T) {
	t.Parallel()

	dir, work, fetch := filepath.Join(t.TempDir(), "lab"), t.TempDir(), t.TempDir()

	lp, err := loadTapeLab(t, dir, work, `PROBE lab
    PRINTER pages AS "vax/pages.lpt"
END PROBE
`, map[string]string{"lab.script": "TYPE \"<$PRINTER_PAGES>\"\n"})
	if err != nil {
		t.Fatal(err)
	}

	p := lp.Probe
	file := p.Printers[0].Work

	if want := filepath.Join(work, "lab-pages.lpt"); file != want {
		t.Errorf("the printer's file %s, want %s", file, want)
	}

	if p.WorkDir() != work {
		t.Errorf("WorkDir %s, want %s", p.WorkDir(), work)
	}

	if got := lp.Scripts[0].Statements[0].Strings[0]; got != file {
		t.Errorf("<$PRINTER_PAGES> is %q, want %q", got, file)
	}

	// An earlier run's file is in the way.
	if err := os.WriteFile(file, []byte("an earlier run's pages"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := p.MakeReels(); err != nil {
		t.Fatal(err)
	}

	if got, err := os.ReadFile(file); err != nil || len(got) != 0 {
		t.Errorf("the file starts with %d bytes, %v; want it empty", len(got), err)
	}

	// The printer writes; the run brings the file back.
	const pages = "#### CASE A01\r\n\fa trailer page\r\n"

	if err := os.WriteFile(file, []byte(pages), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := p.FetchReels(fetch)
	if err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(fetch, "vax", "pages.lpt")

	if !slices.Equal(got, []string{dest}) {
		t.Errorf("fetched %q, want %q", got, dest)
	}

	if text, err := os.ReadFile(dest); err != nil || string(text) != pages {
		t.Errorf("the copy holds %q, %v", text, err)
	}

	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the printer's file is still there: %v", err)
	}
}

// TestPrinterProcedures: each built-in connection that a probe can run
// through with a disk has the printer's two procedures too, so a script
// that calls them loads.
func TestPrinterProcedures(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"govax", "simh", "manual"} {
		cf, ok := LibraryConnection(name)
		if !ok {
			t.Fatalf("the library has no %s connection", name)
		}

		for _, proc := range []string{"PROCEDURE PRINTER_LOAD file\n", "PROCEDURE PRINTER_UNLOAD\n"} {
			if !strings.Contains(cf.Src, proc) {
				t.Errorf("%s.connection lacks %q", name, strings.TrimSpace(proc))
			}
		}
	}
}
