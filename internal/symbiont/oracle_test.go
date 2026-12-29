package symbiont

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The oracle: testdata/prt161's printer output, every byte VMS 7.1's
// symbiont sent LPA0: in the probe's runs (its README says how they were
// made). Each printing case first printed a one-line marker job, "####
// CASE id", so the output divides at the markers; these tests print the
// same jobs, markers and queue restarts included, and hold each case's
// bytes to VMS's.

// sliceReader reads records from a slice.
type sliceReader struct {
	records []Record
}

func (r *sliceReader) Next() (Record, error) {
	if len(r.records) == 0 {
		return Record{}, io.EOF
	}

	rec := r.records[0]
	r.records = r.records[1:]

	return rec, nil
}

// prn is a print file's records, each with DCL's control: a line feed
// before, a carriage return after.
func prn(lines ...string) []Record {
	out := make([]Record, len(lines))
	for i, l := range lines {
		out[i] = Record{Data: []byte(l), Prefix: 1, Post: 0x8D, HasControlVFC: true}
	}

	return out
}

// plain is a carriage-return file's records.
func plain(lines ...string) []Record {
	out := make([]Record, len(lines))
	for i, l := range lines {
		out[i] = Record{Data: []byte(l)}
	}

	return out
}

// probeFile is one of the probe's files.
type probeFile struct {
	control Control
	records []Record
	info    FileInfo
	missing error
}

// The probe's files (testdata/prt161/prt161.com's SETUP).
func probeFiles(run int) map[string]probeFile {
	plainLines := make([]string, 150)
	for i := range plainLines {
		plainLines[i] = fmt.Sprintf("PRT161 plain line %03d: The quick brown fox jumps over the lazy dog.", i+1)
	}

	ruler := strings.Repeat("1234567890", 25) + "12345"
	wide := []string{"W080:" + ruler[:75], "W132:" + ruler[:127], "W133:" + ruler[:128], "W200:" + ruler[:195],
		"W255:" + ruler[:250], "after the wide lines"}
	ff := []string{"line before a form feed", "\fa form feed at the start of this line", "\f",
		"after a line that is only a form feed", "tab\tseparated\twords", "",
		"   three leading spaces, and three trailing   ", "an escape \x1b[1m here",
		"a carriage return\rinside", "form feed in the \fmiddle", "last line"}

	revised := time.Date(2026, 12, 9, 17, 30, 0, 0, time.UTC)
	short := FileInfo{
		Name: "_SIMVAX$DUA1:[PRT161SCR]PRT161S.TXT;1", FID: "(19,2,0)", Revised: revised, Blocks: 1,
		Organization: "sequential", Owner: "[SYSTEM]", Longest: 31,
		Records: "variable length with a fixed control size of 2 bytes and print file (PRN) carriage control",
	}

	if run == 2 {
		short.FID = "(21,1,0)"
		short.Revised = time.Date(2026, 12, 9, 18, 31, 0, 0, time.UTC)
	}

	short2 := short
	short2.Name, short2.FID, short2.Longest = "_SIMVAX$DUA1:[PRT161SCR]PRT161S2.TXT;1", "(20,2,0)", 32

	files := map[string]probeFile{
		"PRT161P.TXT":  {control: ControlPrint, records: prn(plainLines...)},
		"PRT161PC.TXT": {control: ControlCR, records: plain(plainLines...)},
		"PRT161PL.TXT": {control: ControlCR, records: plain(plainLines...)},
		"PRT161S.TXT": {control: ControlPrint, info: short,
			records: prn("PRT161 short line 1", "PRT161 short line 2, Mixed Case", "PRT161 short line 3")},
		"PRT161S2.TXT": {control: ControlPrint, info: short2,
			records: prn("PRT161 second short file, line 1", "PRT161 second short file, line 2",
				"PRT161 second short file, line 3")},
		"PRT161W.TXT":  {control: ControlPrint, records: prn(wide...)},
		"PRT161FF.TXT": {control: ControlPrint, records: prn(ff...)},
		"PRT161FC.TXT": {control: ControlCR, records: plain(ff...)},
		"PRT161V.LIS": {control: ControlPrint, records: prn(
			"$ ! PRT161O.COM - its output, @PRT161O/OUTPUT=..., is the probe's VFC file.",
			"$ ! Written by testdata/prt161/gen.go.",
			`$ WRITE SYS$OUTPUT "PRT161 VFC line 1"`, "PRT161 VFC line 1",
			`$ WRITE SYS$OUTPUT "PRT161 VFC line 2, Mixed Case"`, "PRT161 VFC line 2, Mixed Case",
			`$ WRITE SYS$OUTPUT ""`, "",
			`$ WRITE SYS$OUTPUT "PRT161 VFC line 4, after an empty line"`, "PRT161 VFC line 4, after an empty line",
			"$ EXIT 1")},
		"PRT161G.TXT": {missing: errors.New("-RMS-E-FNF, file not found")},
	}

	fortran := []string{" FORTRAN line 1, blank control", " FORTRAN line 2, blank control",
		"0FORTRAN line 3, zero: double space", "1FORTRAN line 4, one: new page",
		"+FORTRAN line 5, plus: overprint", "$FORTRAN line 6, dollar: prompt",
		" FORTRAN line 7, after the dollar", "", "XFORTRAN line 9, X: unknown control",
		"\x00FORTRAN line 10, NUL control", "1", " FORTRAN line 12, after a 1 alone", "+", "0", "$",
		" FORTRAN line 16, after a $ alone", "0FORTRAN line 17, last, zero"}

	if run == 1 {
		// The first run's FORTRAN file was CONVERTed from DCL's file, so
		// every record's control is a blank, its text the line.
		first := []string{" FORTRAN line 1, blank control", " FORTRAN line 2, blank control",
			"0FORTRAN line 3, zero: double space", "1FORTRAN line 4, one: new page",
			"+FORTRAN line 5, plus: overprint", "$FORTRAN line 6, dollar: prompt",
			" FORTRAN line 7, after the dollar", "", "XFORTRAN line 9, X: unknown control",
			" FORTRAN line 10, last"}

		files["PRT161F.DAT"] = probeFile{control: ControlFortran, records: plain(blankControl(first)...)}
	} else {
		files["PRT161F.DAT"] = probeFile{control: ControlFortran, records: plain(fortran...)}
		files["PRT161F2.DAT"] = probeFile{control: ControlFortran, records: plain(blankControl(fortran)...)}
	}

	return files
}

// blankControl gives each line a blank FORTRAN control, as CONVERT did.
func blankControl(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = " " + l
	}

	return out
}

// Forms of the probe.
var (
	defaultForm = Form{Name: "DEFAULT", Length: 66, Width: 132, Bottom: 6, Truncate: true}
	formF       = Form{Name: "PRT161_F", Length: 20, Width: 60, Top: 1, Bottom: 2, Left: 3, Right: 4, Wrap: true}
	formT       = Form{Name: "PRT161_T", Length: 20, Width: 60, Bottom: 6, Truncate: true}
	formN       = Form{Name: "PRT161_N", Length: 30, Width: 132, Bottom: 6, Truncate: true}
)

// step is one thing the probe did to the printer: a marker and its case's
// job, or a change to the queue (a restart).
type step struct {
	id      string               // the case's marker, "" for a change
	job     func(j *Job)         // the case's job, nil when it printed none
	files   []string             // the job's files
	setup   func(o *oracleState) // a change made before the case
	restart bool                 // the queue stopped and started again
	skip    bool                 // the case isn't compared (govax differs)
}

// oracleState is the printer and forms as the probe left them.
type oracleState struct {
	printer *Printer
	form    Form
	files   map[string]probeFile
	when    time.Time
	entries map[string]int
}

// jobFor is a case's job: its files, entry, and the queue's form.
func (o *oracleState) jobFor(name string, entry int, names []string) Job {
	j := Job{
		Name: name, Entry: entry, User: "SYSTEM", UIC: "[SYSTEM]", Account: "SYSTEM", Priority: 100,
		Queue: "PRT161_A", Queued: o.when, Started: o.when, End: o.when, Form: o.form,
	}

	for _, n := range names {
		pf := o.files[n]
		info := pf.info
		if info.Name == "" {
			info.Name = "_SIMVAX$DUA1:[PRT161SCR]" + n + ";1"
		}

		// A heading's time is the file's. The probe's files were made the
		// day of its run, and the comparison masks the hour and minute.
		if info.Revised.IsZero() {
			info.Revised = o.when
		}

		f := File{Control: pf.control, Info: info, NameType: n + ";1", Copies: 1}
		f.Open = func() (Reader, error) {
			if pf.missing != nil {
				return nil, pf.missing
			}

			return &sliceReader{records: pf.records}, nil
		}
		f.Error = func(err error) []string {
			return []string{"%PSM-E-OPENIN, error opening _SIMVAX$DUA1:[PRT161SCR]" + n + ";1 as input", err.Error()}
		}

		j.Files = append(j.Files, f)
	}

	return j
}

// run prints the steps, and gives each case's bytes from its marker to
// the next one's, as the probe's output divides.
func (o *oracleState) run(steps []step) []byte {
	var out []byte

	for _, s := range steps {
		if s.setup != nil {
			s.setup(o)
		}

		if s.restart {
			out = append(out, o.printer.Start()...)
		}

		if s.id == "" {
			continue
		}

		entry := o.entries[s.id]

		mark := Job{Name: "MARK_" + s.id, Entry: entry - 1, User: "SYSTEM", UIC: "[SYSTEM]", Account: "SYSTEM",
			Priority: 100, Queue: "PRT161_A", Queued: o.when, Started: o.when, End: o.when, Form: o.form,
			Flag: PagesNone, Burst: PagesNone, Trailer: PagesNone, Feed: SwitchOff,
			Files: []File{{Control: ControlPrint, NameType: "MARK.TXT;1", Copies: 1, Open: func() (Reader, error) {
				return &sliceReader{records: prn("#### CASE " + s.id)}, nil
			}}},
		}

		pieces, _ := o.printer.Print(&mark)
		out = append(out, o.printer.Stream(pieces)...)

		if s.job == nil {
			continue
		}

		name := s.id
		j := o.jobFor(name, entry, s.files)
		s.job(&j)

		pieces, _ = o.printer.Print(&j)
		out = append(out, o.printer.Stream(pieces)...)
	}

	return out
}

// cases divides printer output at its markers.
func cases(b []byte) map[string][]byte {
	marker := regexp.MustCompile(`#### (?:CASE|DIRECT) (\w+)`)
	at := marker.FindAllSubmatchIndex(b, -1)
	out := map[string][]byte{}

	for i, m := range at {
		end := len(b)
		if i+1 < len(at) {
			end = at[i+1][0]
		}

		out[string(b[m[2]:m[3]])] = b[m[0]:end]
	}

	return out
}

// times masks the minutes in the pages' times, which differ case to case.
var times = regexp.MustCompile(`(\d-[A-Z][A-Za-z]{2}-\d{4} )\d\d:\d\d`)

// compare holds the steps' cases to VMS's.
func compare(t *testing.T, vms []byte, got []byte, steps []step) {
	t.Helper()

	want, have := cases(vms), cases(got)

	for _, s := range steps {
		if s.id == "" || s.skip {
			continue
		}

		if want[s.id] == nil || have[s.id] == nil {
			t.Errorf("%s: no output (VMS %d bytes, govax %d)", s.id, len(want[s.id]), len(have[s.id]))

			continue
		}

		w := times.ReplaceAll(want[s.id], []byte("${1}hh:mm"))
		g := times.ReplaceAll(have[s.id], []byte("${1}hh:mm"))

		if !bytes.Equal(g, w) {
			t.Errorf("%s: %s", s.id, firstDifference(g, w))
		}
	}
}

// firstDifference shows where two outputs part.
func firstDifference(got, want []byte) string {
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}

	from := max(i-120, 0)

	return fmt.Sprintf("differs at byte %d of %d (VMS %d)\n got ...%q\nwant ...%q", i, len(got), len(want),
		got[from:min(i+120, len(got))], want[from:min(i+120, len(want))])
}

// readProbe reads one of the probe's printer outputs.
func readProbe(t *testing.T, name string) []byte {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "prt161", "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	return b
}

// probeEntries are the probe's jobs' entry numbers, from its terminal log.
func probeEntries(t *testing.T, raw string) map[string]int {
	t.Helper()

	b := readProbe(t, raw)
	out := map[string]int{}

	for _, m := range regexp.MustCompile(`Job (\S+) \(queue \S+, entry (\d+)\)`).FindAllSubmatch(b, -1) {
		n, err := strconv.Atoi(string(m[2]))
		if err != nil {
			t.Fatal(err)
		}

		if _, ok := out[string(m[1])]; !ok {
			out[string(m[1])] = n
		}
	}

	return out
}

// TestSymbiontFirstRun holds the first run's FORMAT, FLAGS, and OPTIONS
// cases (P01 to P77) to VMS's output.
func TestSymbiontFirstRun(t *testing.T) {
	t.Parallel()

	entries := probeEntries(t, "prt161.raw")
	entries["P02"] = entries["P01"] + 2
	entries["P21"] = entries["P20"] + 2
	entries["P34"] = entries["P33"] + 2
	entries["P39"] = entries["PRT161_A_JOB_NAME_OF_THIRTY_NINE_CHAR"]

	o := &oracleState{
		printer: &Printer{Device: Device{Name: "_SIMVAX$LPA0:", Driver: Driver{Width: 132}},
			Banner: "Digital Equipment Corporation - OpenVMS VAX Version V7.1",
			Queue:  Queue{Name: "PRT161_A"}},
		form: defaultForm, files: probeFiles(1), when: time.Date(2026, 12, 9, 17, 30, 0, 0, time.UTC),
		entries: entries,
	}

	none := func(*Job) {}
	named := func(name string) func(*Job) { return func(j *Job) { j.Name = name } }
	file := func(f func(*File)) func(*Job) {
		return func(j *Job) {
			for i := range j.Files {
				f(&j.Files[i])
			}
		}
	}
	queue := func(f func(q *Queue)) func(o *oracleState) { return func(o *oracleState) { f(&o.printer.Queue) } }
	form := func(f Form) func(o *oracleState) { return func(o *oracleState) { o.form = f } }
	one := func(f func(j *Job)) func(j *Job) {
		// A one-file job's job options are its file's too.
		return func(j *Job) {
			f(j)

			if len(j.Files) == 1 {
				fl := &j.Files[0]
				fl.Flag, fl.Burst, fl.Trailer = switchOf(j.Flag), switchOf(j.Burst), switchOf(j.Trailer)
				fl.Feed = j.Feed
			}
		}
	}

	steps := []step{
		{id: "P01", job: none, files: []string{"PRT161P.TXT"}},
		{id: "P02", job: named("PRT161P"), files: []string{"PRT161P.TXT"}},
		{id: "P02A", job: none, files: []string{"PRT161PC.TXT"}},
		{id: "P02B", job: none, files: []string{"PRT161PL.TXT"}},
		{id: "P03", job: one(func(j *Job) { j.Feed = SwitchOff }), files: []string{"PRT161P.TXT"}},
		{id: "P04", job: file(func(f *File) { f.Header = true }), files: []string{"PRT161P.TXT"}},
		{id: "P05", job: file(func(f *File) { f.Space = true }), files: []string{"PRT161P.TXT"}},
		{id: "P06", job: file(func(f *File) { f.FirstPage, f.LastPage = 2, 3 }), files: []string{"PRT161P.TXT"}},
		{id: "P07", job: file(func(f *File) { f.LastPage = 2 }), files: []string{"PRT161P.TXT"}},
		{id: "P08", job: file(func(f *File) { f.FirstPage = 3 }), files: []string{"PRT161P.TXT"}},
		{id: "P09", job: one(func(j *Job) {
			j.Feed = SwitchOff
			j.Files[0].Header = true
		}), files: []string{"PRT161P.TXT"}},
		{id: "P10", job: file(func(f *File) { f.Header, f.Space, f.FirstPage, f.LastPage = true, true, 2, 2 }),
			files: []string{"PRT161P.TXT"}},
		{id: "P11", job: file(func(f *File) { f.Copies = 2 }), files: []string{"PRT161S.TXT"}},
		{id: "P12", job: func(j *Job) { j.JobCount = 2 }, files: []string{"PRT161S.TXT"}},
		{id: "P13", job: func(j *Job) { j.Files[0].Copies = 2 }, files: []string{"PRT161S.TXT", "PRT161S2.TXT"}},
		{id: "P14", job: none, files: []string{"PRT161FF.TXT"}},
		{id: "P14A", job: none, files: []string{"PRT161FC.TXT"}},
		{id: "P15", job: file(func(f *File) { f.Passall = true }), files: []string{"PRT161FF.TXT"}},
		{id: "P16", job: one(func(j *Job) { j.Feed = SwitchOff }), files: []string{"PRT161FF.TXT"}},
		{id: "P17", job: none, files: []string{"PRT161F.DAT"}},
		{id: "P18", job: none, files: []string{"PRT161V.LIS"}},
		{id: "P19", job: none, files: []string{"PRT161W.TXT"}},
		{id: "P20", job: file(func(f *File) { f.Passall = true }), files: []string{"PRT161W.TXT"}},
		{id: "P21", job: func(j *Job) { j.Name, j.Files[0].Header = "PRT161P", true }, files: []string{"PRT161P.TXT"}},
		{id: "P22", job: file(func(f *File) { f.Header = true }), files: []string{"PRT161V.LIS"}},

		// The flag pages' border letter counts the files printed, its
		// digit the jobs: VMS's were at C and 0 for P30's marker.
		{setup: func(o *oracleState) { o.printer.files, o.printer.jobs = 2, 0 }},
		{id: "P30", job: one(func(j *Job) { j.Flag = PagesAll }), files: []string{"PRT161S.TXT"}},
		{id: "P31", job: one(func(j *Job) { j.Burst = PagesAll }), files: []string{"PRT161S.TXT"}},
		{id: "P32", job: one(func(j *Job) { j.Trailer = PagesAll }), files: []string{"PRT161S.TXT"}},
		{id: "P33", job: one(func(j *Job) { j.Flag, j.Note = PagesAll, "P33's note, on the flag page" }),
			files: []string{"PRT161S.TXT"}},
		{id: "P34", job: one(func(j *Job) { j.Flag, j.Name = PagesAll, "PRT161S" }), files: []string{"PRT161S.TXT"}},
		{id: "P35", job: func(j *Job) { j.Flag, j.Trailer = PagesAll, PagesAll },
			files: []string{"PRT161S.TXT", "PRT161S2.TXT"}},
		{id: "P36", job: func(j *Job) { j.Flag, j.Trailer = PagesOne, PagesOne },
			files: []string{"PRT161S.TXT", "PRT161S2.TXT"}},
		{id: "P37", job: func(j *Job) { j.Burst = PagesOne }, files: []string{"PRT161S.TXT", "PRT161S2.TXT"}},
		{id: "P38", job: func(j *Job) { j.Files[0].Flag = SwitchOn }, files: []string{"PRT161S.TXT", "PRT161S2.TXT"}},
		{id: "P39", job: one(func(j *Job) {
			j.Flag, j.Burst, j.Trailer, j.Name = PagesAll, PagesAll, PagesAll, "PRT161_A_JOB_NAME_OF_THIRTY_NINE_CHAR"
			j.Files[0].Header = true
		}), files: []string{"PRT161S.TXT"}},
		{id: "P40", job: one(func(j *Job) {
			j.Flag, j.User, j.UIC, j.Account = PagesAll, "TESTER", "[PROT93,TESTER]", ""
			j.Files[0].Open = func() (Reader, error) {
				return nil, errors.New("-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation")
			}
		}), files: []string{"PRT161S.TXT"}},
		{restart: true, setup: queue(func(q *Queue) { q.SeparateFlag = true })},
		{id: "P41", job: none, files: []string{"PRT161S.TXT"}},
		{restart: true, setup: queue(func(q *Queue) { q.SeparateFlag, q.SeparateTrailer = false, true })},
		{id: "P42", job: none, files: []string{"PRT161S.TXT"}},
		{restart: true, setup: queue(func(q *Queue) { q.SeparateTrailer, q.SeparateBurst = false, true })},
		{id: "P43", job: none, files: []string{"PRT161S.TXT"}},
		{restart: true, setup: queue(func(q *Queue) {
			q.SeparateBurst, q.SeparateFlag, q.SeparateTrailer = false, true, true
		})},
		{id: "P44", job: func(j *Job) { j.Flag, j.Trailer = PagesAll, PagesAll },
			files: []string{"PRT161S.TXT", "PRT161S2.TXT"}},
		{id: "P45", job: func(j *Job) { j.Note = "P45's note" }, files: []string{"PRT161S.TXT"}},
		{restart: true, setup: queue(func(q *Queue) {
			q.SeparateFlag, q.SeparateTrailer = false, false
			q.DefaultFlag, q.DefaultTrailer = PagesAll, PagesAll
		})},
		{id: "P46", job: none, files: []string{"PRT161S.TXT"}},
		{id: "P47", job: one(func(j *Job) { j.Flag, j.Trailer = PagesNone, PagesNone }), files: []string{"PRT161S.TXT"}},
		{restart: true, setup: queue(func(q *Queue) {
			q.DefaultTrailer, q.DefaultBurst, q.DefaultFlag = PagesNone, PagesOne, PagesOne
		})},
		{id: "P48", job: none, files: []string{"PRT161S.TXT", "PRT161S2.TXT"}},
		{restart: true, setup: queue(func(q *Queue) {
			q.DefaultBurst, q.DefaultFlag, q.DefaultNoFeed = PagesNone, PagesNone, true
		})},
		{id: "P49", job: none, files: []string{"PRT161P.TXT"}},
		{id: "P50", job: one(func(j *Job) { j.Feed = SwitchOn }), files: []string{"PRT161P.TXT"}},
		{restart: true, setup: queue(func(q *Queue) { *q = Queue{Name: q.Name} })},
		{restart: true, setup: form(formF)},
		{id: "P60", job: none, files: []string{"PRT161P.TXT"}},
		{id: "P61", job: none, files: []string{"PRT161W.TXT"}},
		{id: "P62", job: file(func(f *File) { f.Header, f.FirstPage, f.LastPage = true, 1, 3 }),
			files: []string{"PRT161P.TXT"}},
		{id: "P63", job: one(func(j *Job) { j.Flag, j.Trailer = PagesAll, PagesAll }), files: []string{"PRT161S.TXT"}},
		{id: "P64", job: none, files: []string{"PRT161F.DAT"}},
		{restart: true, setup: form(formT)},
		{id: "P66", job: none, files: []string{"PRT161W.TXT"}},
		{id: "P67", job: file(func(f *File) { f.FirstPage, f.LastPage = 1, 2 }), files: []string{"PRT161P.TXT"}},
		{restart: true, setup: form(formN)},
		{id: "P68", job: file(func(f *File) { f.FirstPage, f.LastPage = 1, 2 }), files: []string{"PRT161P.TXT"}},
		{restart: true, setup: form(defaultForm)},
		{id: "P70"},
		{id: "P71", skip: true},
		{id: "P72", job: none, files: []string{"PRT161S.TXT"}},
		{id: "P73", job: none, files: []string{"PRT161S.TXT"}},
		{id: "P74", job: none, files: []string{"PRT161S.TXT"}},
		{id: "P75", job: none, files: []string{"PRT161G.TXT"}},
		{id: "P76", job: none, files: []string{"PRT161S.TXT"}},
		{id: "P77", job: none, files: []string{"PRT161S.TXT"}},
	}

	vms := readProbe(t, "prt161.lpt")
	compare(t, vms, o.run(steps), steps)
}

// switchOf is a job's choice as its one file's switch.
func switchOf(p Pages) Switch {
	switch p {
	case PagesNone:
		return SwitchOff
	case PagesAll, PagesOne:
		return SwitchOn
	}

	return SwitchUnset
}

// TestSymbiontSecondRun holds the second run's FORTRAN files (M13 to
// M15) and its lower-case printer's cases (M30 to M38) to VMS's output.
func TestSymbiontSecondRun(t *testing.T) {
	t.Parallel()

	o := &oracleState{
		printer: &Printer{Device: Device{Name: "_SIMVAX$LPA0:", Driver: Driver{Width: 132}},
			Banner: "Digital Equipment Corporation - OpenVMS VAX Version V7.1",
			Queue:  Queue{Name: "PRT161_A"}},
		form: defaultForm, files: probeFiles(2), when: time.Date(2026, 12, 9, 18, 31, 0, 0, time.UTC),
		entries: probeEntries(t, "prt161b.raw"),
	}

	none := func(*Job) {}
	lower := func(o *oracleState) { o.printer.Device.Driver.Lowercase = true }
	one := func(f func(j *Job)) func(j *Job) {
		return func(j *Job) {
			f(j)

			fl := &j.Files[0]
			fl.Flag, fl.Burst, fl.Trailer = switchOf(j.Flag), switchOf(j.Burst), switchOf(j.Trailer)
		}
	}

	steps := []step{
		{id: "M13", job: none, files: []string{"PRT161F.DAT"}},
		{id: "M14", job: none, files: []string{"PRT161F2.DAT"}},
		{id: "M15", job: func(j *Job) { j.Files[0].Header = true }, files: []string{"PRT161F.DAT"}},

		// M20 to M26 are jobs ended as they printed: their markers
		// only, to end M15's bytes where VMS's end.
		{id: "M20", skip: true}, {id: "M21", skip: true}, {id: "M22", skip: true}, {id: "M23", skip: true},
		{id: "M24", skip: true}, {id: "M25", skip: true}, {id: "M26", skip: true},
		{restart: true, setup: lower},
		{id: "M30", job: one(func(j *Job) { j.Flag, j.Burst, j.Trailer = PagesAll, PagesAll, PagesAll }),
			files: []string{"PRT161S.TXT"}},
		{id: "M31", job: one(func(j *Job) { j.Flag, j.Note = PagesAll, "M31's note, in Mixed Case" }),
			files: []string{"PRT161S.TXT"}},
		{id: "M32", job: func(j *Job) { j.Files[0].Header, j.Files[0].FirstPage, j.Files[0].LastPage = true, 1, 1 },
			files: []string{"PRT161P.TXT"}},
		{id: "M33", job: none, files: []string{"PRT161FF.TXT"}},
		{id: "M34", job: none, files: []string{"PRT161F.DAT"}},
		{id: "M35", job: none, files: []string{"PRT161S.TXT"}},
		{id: "M36", job: one(func(j *Job) {
			j.Flag, j.User, j.UIC, j.Account = PagesAll, "TESTER", "[PROT93,TESTER]", ""
			j.Files[0].Open = func() (Reader, error) {
				return nil, errors.New("-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation")
			}
		}), files: []string{"PRT161S.TXT"}},
		{id: "M37", job: func(j *Job) {
			j.Files[0].Open = func() (Reader, error) { return nil, errors.New("-RMS-E-FNF, file not found") }
			j.Files[0].Error = func(err error) []string {
				return []string{"%PSM-E-OPENIN, error opening SYS$LIBRARY:SYSDEVCTL.TLB as input", err.Error()}
			}
		}, files: []string{"PRT161S.TXT"}},
		{restart: true, setup: func(o *oracleState) {
			o.printer.Queue.SeparateFlag, o.printer.Queue.SeparateBurst, o.printer.Queue.SeparateTrailer = true, true, true
		}},
		{id: "M38", job: none, files: []string{"PRT161S.TXT"}},
	}

	vms := readProbe(t, "prt161b.lpt")
	compare(t, vms, o.run(steps), steps)
}

// TestDirectWrites holds the second run's direct writes to the printer,
// before its first marker, to VMS's: OPEN/WRITE's one record, then COPY
// of the FORTRAN file, twice (M01 and M01B).
func TestDirectWrites(t *testing.T) {
	t.Parallel()

	files := probeFiles(2)
	d := Device{Driver: Driver{Width: 132}}

	var got []byte
	for _, f := range []string{"PRT161F.DAT", "PRT161F2.DAT"} {
		id := map[string]string{"PRT161F.DAT": "M01", "PRT161F2.DAT": "M01B"}[f]
		got = append(got, d.Apply(Direct(ControlPrint, prn("#### DIRECT "+id)))...)
		got = append(got, d.Apply(Direct(ControlFortran, files[f].records))...)
	}

	vms := readProbe(t, "prt161b.lpt")
	// Up to the queue's start's form feed, which isn't a write's.
	want := vms[:bytes.Index(vms, []byte("\f#### CASE M13"))]

	if !bytes.Equal(got, want) {
		t.Errorf("direct writes: %s", firstDifference(got, want))
	}
}
