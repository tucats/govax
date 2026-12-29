package symbiont

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testdata/prt211b is VMS 7.1's answer to what testdata/prt211 left
// unconfirmed about the symbiont's separation pages: the banner and the
// big letters on forms of many widths, a page on forms of many lengths,
// a file's name of many lengths, the burst page's bars and heading, and
// the job's own pages. Each of its cases defines a form of a width and
// a length and prints three short lines on it; a marker job before each
// divides the printer's output. This test prints the same jobs on the
// same forms and holds each case's bytes to VMS's.

// prt211bCase is one of the probe's cases, as its terminal record gives
// it: the form's name, width, and length, the job's kind, the file
// printed, and the job's entry number.
type prt211bCase struct {
	id, form, job, file  string
	width, length, entry int
}

// prt211bFiles are the files that the probe prints.
var prt211bFiles = []string{
	"PRT211S.TXT", "ABCDEFGHI.TXT", "ABCDEFGHIJ.TXT", "ABCDEFGHIJKLMNOPQRSTUVWXYZ.TXT", "U$V_W-Z.CGH", "Q0123456789.TXT",
}

// prt211bCases reads the cases from the probe's capture: each case's
// "== ID form NAME width W length L job J file F" line, with the entry
// number that PRINT then gave its job.
func prt211bCases(t *testing.T) []prt211bCase {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "prt211b", "vax", "prt211b.capture"))
	if err != nil {
		t.Fatal(err)
	}

	number := func(text []byte) int {
		n, err := strconv.Atoi(string(text))
		if err != nil {
			t.Fatal(err)
		}

		return n
	}

	entries := map[string]int{}

	for _, m := range regexp.MustCompile(`Job (\S+) \(queue PRT211_Q, entry (\d+)\)`).FindAllSubmatch(b, -1) {
		entries[string(m[1])] = number(m[2])
	}

	var cases []prt211bCase

	// The capture has each line twice, as the command that was typed
	// and as the procedure's own line, which begins "== ".
	lines := regexp.MustCompile(`== (\S+) form (\S+) width (\d+) length (\d+) job (\S+) file (\S+)`)

	for _, m := range lines.FindAllSubmatch(b, -1) {
		id := string(m[1])

		// The terminal, 80 columns wide, wrapped the longest lines, so
		// a file's name may be short of its last characters.
		file := string(m[6])
		for _, whole := range prt211bFiles {
			if strings.HasPrefix(whole, file) {
				file = whole
			}
		}

		cases = append(cases, prt211bCase{
			id: id, form: string(m[2]), job: string(m[5]), file: file,
			width: number(m[3]), length: number(m[4]), entry: entries[id],
		})
	}

	return cases
}

// prt211bFileIDs finds each file's identification on VMS's pages, where
// a flag or trailer page's paragraph names the file and it: "FILE
// _SIMVAX$DUA1:[PRT211B]NAME;1 (16,1,0), LAST REVISED". A paragraph is
// cut at the form's width wherever that falls, so the line ends are
// taken out first.
func prt211bFileIDs(vms []byte) map[string]string {
	text := bytes.ReplaceAll(vms, []byte("\n"), nil)
	ids := map[string]string{}

	for _, m := range regexp.MustCompile(`\[PRT211B\]([A-Z0-9$_.-]+);1 (\(\d+,\d+,\d+\))`).FindAllSubmatch(text, -1) {
		if _, seen := ids[string(m[1])]; !seen {
			ids[string(m[1])] = string(m[2])
		}
	}

	return ids
}

// prt211bDifferences are the cases whose pages are known to differ from
// VMS 7.1's, each with the beginning of the line of govax's pages at
// which the difference starts: all before it is the same.
//
// J08 is a job on a form of 80 columns and 26 lines. Its job trailer
// page has no room for the operator's box and the job's number above
// the paragraph, and VMS wrote the number's seven rows over the
// paragraph and the border under it, which looks to be a defect of
// VMS's symbiont. govax leaves the number out.
var prt211bDifferences = map[string]string{
	"J08": "JOB J08 (",
}

// TestSymbiontPrt211b holds the symbiont to every case of
// testdata/prt211b: the pages of its jobs, byte for byte but for the
// minutes of their times.
func TestSymbiontPrt211b(t *testing.T) {
	t.Parallel()

	vms, err := os.ReadFile(filepath.Join("..", "..", "testdata", "prt211b", "vax", "prt211b.lpt"))
	if err != nil {
		t.Fatal(err)
	}

	list := prt211bCases(t)
	if len(list) != 104 {
		t.Fatalf("the capture has %d cases, want 104", len(list))
	}

	fileIDs := prt211bFileIDs(vms)
	when := time.Date(2026, 12, 29, 13, 12, 0, 0, time.UTC)

	printer := &Printer{
		Device:      Device{Name: "_SIMVAX$LPA0:", Driver: Driver{Width: 132}},
		Banner:      "Digital Equipment Corporation - OpenVMS VAX Version V7.1",
		ShortBanner: "DEC - OpenVMS VAX Version V7.1",
		Queue:       Queue{Name: "PRT211_Q"},
	}

	var out []byte

	// separate is the probe's SEPARATE: the queue stopped, its job
	// pages set, and the queue started again.
	separate := func(flag, burst, trailer bool) {
		printer.Queue.SeparateFlag, printer.Queue.SeparateBurst, printer.Queue.SeparateTrailer = flag, burst, trailer

		out = append(out, printer.Start()...)
	}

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
		form := Form{Name: c.form, Width: c.width, Length: c.length, Bottom: 6, Truncate: true}

		info := FileInfo{
			Name: "_SIMVAX$DUA1:[PRT211B]" + c.file + ";1", FID: fileIDs[c.file], Revised: when, Blocks: 1,
			Organization: "sequential", Owner: "[SYSTEM]", Longest: 31,
			Records: "variable length with a fixed control size of 2 bytes and print file (PRN) carriage control",
		}

		file := File{
			Control: ControlPrint, Info: info, NameType: c.file + ";1", Copies: 1,
			Open: func() (Reader, error) {
				return &sliceReader{records: prn("PRT211 short line 1", "PRT211 short line 2, Mixed Case",
					"PRT211 short line 3")}, nil
			},
		}

		j := job(c.id, c.entry, form, file)

		switch c.job {
		case "T", "FT", "L":
			j.Trailer, j.Files[0].Trailer = PagesAll, SwitchOn
		case "J":
			separate(true, false, true)
		case "JB":
			separate(false, true, true)
		default:
			t.Fatalf("%s: a job of kind %q", c.id, c.job)
		}

		if c.job == "FT" || c.job == "L" {
			j.Flag, j.Files[0].Flag = PagesAll, SwitchOn
		}

		if c.job == "L" {
			j.Burst, j.Files[0].Burst = PagesAll, SwitchOn
			j.Files[0].Header, j.Files[0].Space = true, true
		}

		pieces, _ = printer.Print(&j)
		out = append(out, printer.Stream(pieces)...)

		if c.job == "J" || c.job == "JB" {
			separate(false, false, false)
		}
	}

	want, have := cases(vms), cases(out)
	failed := map[string][]string{}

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

		// A case that is known to differ must still differ, and from
		// the line that is named and no sooner.
		if from, listed := prt211bDifferences[c.id]; listed {
			at := 0
			for at < len(g) && at < len(w) && g[at] == w[at] {
				at++
			}

			line := g[bytes.LastIndexByte(g[:at], '\n')+1:]

			switch {
			case bytes.Equal(g, w):
				t.Errorf("%s is listed in prt211bDifferences and matches VMS: take it out", c.id)
			case !bytes.HasPrefix(line, []byte(from)):
				t.Errorf("%s: differs before the line that begins %q: %s", c.id, from, firstDifference(g, w))
			}

			continue
		}

		if !bytes.Equal(g, w) {
			failed[c.id[:1]] = append(failed[c.id[:1]], c.id)

			t.Errorf("%s (width %d, length %d, job %s, file %s): %s", c.id, c.width, c.length, c.job, c.file,
				firstDifference(g, w))
		}
	}

	for group, ids := range failed {
		t.Logf("%s: %d differ: %s", group, len(ids), strings.Join(ids, " "))
	}
}
