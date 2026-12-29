package symbiont

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// testdata/prt211 is VMS 7.1's answer to one question: how the symbiont
// fills the paragraphs of its flag and trailer pages, the Qualifiers
// lines above all. Each of its cases defines a form, of a width from 40
// to 132 columns, and prints three short lines on it with a trailer
// page, most with a flag page too; a marker job before each divides the
// printer's output, as testdata/prt161's does. This test prints the same
// jobs on the same forms and holds each case's bytes to VMS's.

// prt211Case is one of the probe's cases, as its terminal record gives
// it: the form's name, kind, and width, the job's kind, and the job's
// entry number.
type prt211Case struct {
	id, form, kind, job string
	width, entry        int
}

// prt211Cases reads the cases from the probe's capture: C00, SETUP's
// stock check, which is a trailer page at 80 columns, and each case's
// "== ID form NAME (n characters) kind K width W job J" line, with the
// entry number that PRINT then gave its job.
func prt211Cases(t *testing.T) []prt211Case {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "prt211", "vax", "prt211.capture"))
	if err != nil {
		t.Fatal(err)
	}

	entries := map[string]int{}

	for _, m := range regexp.MustCompile(`Job (\S+) \(queue PRT211_Q, entry (\d+)\)`).FindAllSubmatch(b, -1) {
		n, err := strconv.Atoi(string(m[2]))
		if err != nil {
			t.Fatal(err)
		}

		entries[string(m[1])] = n
	}

	cases := []prt211Case{{id: "C00", form: "P211S0", kind: "D", job: "T", width: 80, entry: entries["C00"]}}

	lines := regexp.MustCompile(`== (\S+) form (\S+) \(\d+ characters\) kind (\S) width (\d+) job (\S+)`)

	for _, m := range lines.FindAllSubmatch(b, -1) {
		width, err := strconv.Atoi(string(m[4]))
		if err != nil {
			t.Fatal(err)
		}

		id := string(m[1])
		cases = append(cases, prt211Case{
			id: id, form: string(m[2]), kind: string(m[3]), job: string(m[5]), width: width, entry: entries[id],
		})
	}

	return cases
}

// TestSymbiontPrt211 holds the symbiont to every case of
// testdata/prt211: the pages of 71 jobs, byte for byte but for the
// minutes of their times.
func TestSymbiontPrt211(t *testing.T) {
	t.Parallel()

	vms, err := os.ReadFile(filepath.Join("..", "..", "testdata", "prt211", "vax", "prt211.lpt"))
	if err != nil {
		t.Fatal(err)
	}

	list := prt211Cases(t)
	if len(list) != 71 {
		t.Fatalf("the capture has %d cases, want 71", len(list))
	}

	when := time.Date(2026, 12, 29, 10, 17, 0, 0, time.UTC)

	printer := &Printer{
		Device:      Device{Name: "_SIMVAX$LPA0:", Driver: Driver{Width: 132}},
		Banner:      "Digital Equipment Corporation - OpenVMS VAX Version V7.1",
		ShortBanner: "DEC - OpenVMS VAX Version V7.1",
		Queue:       Queue{Name: "PRT211_Q"},
	}

	info := FileInfo{
		Name: "_SIMVAX$DUA1:[PRT211]PRT211S.TXT;1", FID: "(13,1,0)", Revised: when, Blocks: 1,
		Organization: "sequential", Owner: "[SYSTEM]", Longest: 31,
		Records: "variable length with a fixed control size of 2 bytes and print file (PRN) carriage control",
	}

	var out []byte

	for _, c := range list {
		job := func(name string, entry int, form Form, file File) Job {
			return Job{
				Name: name, Entry: entry, User: "SYSTEM", UIC: "[SYSTEM]", Account: "SYSTEM", Priority: 100,
				Queue: "PRT211_Q", Queued: when, Started: when, End: when, Form: form, Files: []File{file},
			}
		}

		// The marker: one line, no page of its own, no form feed.
		mark := job("MARK", c.entry-1, defaultForm, File{
			Control: ControlPrint, NameType: "PRT211M.TXT;1", Copies: 1,
			Open: func() (Reader, error) { return &sliceReader{records: prn("#### CASE " + c.id)}, nil },
		})
		mark.Flag, mark.Burst, mark.Trailer, mark.Feed = PagesNone, PagesNone, PagesNone, SwitchOff

		pieces, _ := printer.Print(&mark)
		out = append(out, printer.Stream(pieces)...)

		// The case's form and job.
		form := Form{Name: c.form, Width: c.width, Length: 66, Bottom: 6, Truncate: true}
		if c.kind == "M" {
			form = Form{Name: c.form, Width: c.width, Length: 20, Top: 1, Bottom: 2, Left: 3, Right: 4, Wrap: true}
		}

		file := File{
			Control: ControlPrint, Info: info, NameType: "PRT211S.TXT;1", Copies: 1, Trailer: SwitchOn,
			Open: func() (Reader, error) {
				return &sliceReader{records: prn("PRT211 short line 1", "PRT211 short line 2, Mixed Case",
					"PRT211 short line 3")}, nil
			},
		}

		j := job(c.id, c.entry, form, file)
		j.Trailer = PagesAll

		if c.job == "FT" || c.job == "L" {
			j.Flag, j.Files[0].Flag = PagesAll, SwitchOn
		}

		if c.job == "L" {
			j.Burst, j.Files[0].Burst = PagesAll, SwitchOn
			j.Files[0].Header, j.Files[0].Space = true, true
		}

		pieces, _ = printer.Print(&j)
		out = append(out, printer.Stream(pieces)...)
	}

	want, have := cases(vms), cases(out)

	for _, c := range list {
		w, g := prt211Masked(want[c.id]), prt211Masked(have[c.id])

		// GOVAX_PRT211_PAGES names a directory to leave each case's two
		// streams in, ID.vms and ID.govax, to read side by side.
		if dir := os.Getenv("GOVAX_PRT211_PAGES"); dir != "" {
			_ = os.WriteFile(filepath.Join(dir, c.id+".vms"), w, 0o600)
			_ = os.WriteFile(filepath.Join(dir, c.id+".govax"), g, 0o600)
		}

		if len(w) == 0 || len(g) == 0 {
			t.Errorf("%s: no output (VMS %d bytes, govax %d)", c.id, len(w), len(g))

			continue
		}

		if !bytes.Equal(g, w) {
			t.Errorf("%s (width %d, kind %s, job %s): %s", c.id, c.width, c.kind, c.job, firstDifference(g, w))
		}
	}
}

// prt211Time is a time on a page, after its date: "-2026 10:19". A
// paragraph may break anywhere in the two, at the blank between them or,
// on a narrow form, inside either: "29-DEC-2026 10:", then "19" on the
// next line. The pattern allows a line's end before each character.
var prt211Time = regexp.MustCompile(`-\n?2\n?0\n?2\n?6\n? ?\n?\d\n?\d\n?:\n?\d\n?\d`)

// prt211Masked is a case's bytes with the digits of its times masked:
// the jobs ran at VMS over four minutes, and here in none.
func prt211Masked(b []byte) []byte {
	return prt211Time.ReplaceAllFunc(b, func(m []byte) []byte {
		out := bytes.Clone(m)

		// The time is the match's last four digits; the year's come
		// before them.
		for i, digits := len(out)-1, 0; i >= 0 && digits < 4; i-- {
			if out[i] >= '0' && out[i] <= '9' {
				out[i], digits = '#', digits+1
			}
		}

		return out
	})
}
