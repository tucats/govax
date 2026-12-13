package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// The EDT program's milestone (docs/planning/PHASE-172 - EDT
// milestone.md, Part A.5). testdata/edt172/edt172.script is one keypad
// session (K01) and one line mode session (L01) on a FORTRAN source file.
// TestEDT172Milestone types its keys at govax's driven console, each when
// the terminal reads, as the probes' oracles do, and checks the files the
// two sessions leave (edt172Sorted, edt172New), worked out by hand from
// the keys.
//
// Once the author has run the script on the simh VAX (its README), its
// capture, vax/edt172.capture, holds govax to VMS as TestEDT170Oracle
// does: K01 by its pictures, the rest by their text. Until then the test
// checks govax's run alone.
//
// GOVAX_EDT172_DUMP names a directory to write govax's capture to, as
// govax.capture, and both sides of each case that differs, as
// <case>.vms and <case>.govax.

// edt172Text are the cases held to VMS by their text; K01 is held by its
// pictures (its line mode and DCL steps at the end are in the pictures
// too).
var edt172Text = map[string]bool{"S01": true, "S02": true, "L01": true}

// edt172Skip are the steps the text comparison leaves out, as edt170Skip.
var edt172Skip = map[string]edtSkip{
	"*": {[]string{`TYPE "SET TERMINAL/DEVICE_TYPE`, `TYPE "DIRECTORY"`, `TYPE "CREATE/DIRECTORY`, `TYPE "DELETE SYS$SYSDEVICE`},
		"SET TERMINAL's sequence on the VAX, the directory's listing (its device), and the directory made and emptied (there already on the VAX, new at govax) aren't EDT's"},
}

// edt172Theirs are the cases that differ from VMS's for a reason, with
// the reason, as edt166Theirs; edt172PicturesTheirs the pictures, as
// edt170Theirs.
var (
	edt172Theirs         = map[string]string{}
	edt172PicturesTheirs = map[string]map[int]string{}
)

// TestEDT172Milestone runs the milestone's script at govax.
func TestEDT172Milestone(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join("..", "..", "testdata", "edt172")

	src, err := os.ReadFile(filepath.Join(dir, "edt172.script"))
	if err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	r := s.RunScript("SET FAILURE CONTINUE\n" + edt169Convert("edt172", string(src)))
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	dump := os.Getenv("GOVAX_EDT172_DUMP")
	if dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "govax.capture"), []byte(r.Capture), 0o644)
	}

	// The files the sessions left, as the script's TYPE commands show
	// them.
	for _, f := range []struct{ name, want string }{
		{"SORT.FOR;2", edt172Sorted}, {"SORT.NEW", edt172New}, {"PART.FOR", edt172Part}, {"SORT.LIS", edt172Listing},
	} {
		if got := edt172Typed(t, r.Capture, f.name); got != f.want {
			t.Errorf("%s:\n%s\nwant\n%s", f.name, got, f.want)
		}
	}

	vax, err := os.ReadFile(filepath.Join(dir, "vax", "edt172.capture"))
	if os.IsNotExist(err) {
		t.Log("no capture from the VAX yet: govax's run checked alone")

		return
	} else if err != nil {
		t.Fatal(err)
	}

	edt172Compare(t, string(vax), edt166Parts(r.Capture)["edt172"], dump, edt172Cases{
		text: edt172Text, theirs: edt172Theirs, pictures: edt172PicturesTheirs, formFeeds: true,
	})
}

// edt172Cases is how a capture's cases are compared: those held by their
// text, the rest by their pictures, and those that differ for a reason
// (theirs by text, pictures by picture).
type edt172Cases struct {
	text     map[string]bool
	theirs   map[string]string
	pictures map[string]map[int]string

	// formFeeds takes the form feeds out of govax's text before it is
	// compared (edt172FormFeeds).
	formFeeds bool
}

// edt172Typed is what DCL's TYPE of name wrote in the capture: the lines
// after the command's echo, up to DCL's next prompt, each ended by "\n".
func edt172Typed(t *testing.T, capture, name string) string {
	t.Helper()

	statement := `TYPE "TYPE ` + name + `"`

	var part []string

	in := false

	for _, line := range strings.Split(capture, "\n") {
		switch {
		case strings.HasPrefix(line, "# ") && strings.HasSuffix(line, statement):
			in = true
		case in && strings.HasPrefix(line, "# "):
			if len(part) > 0 {
				in = false
			}
		case in && (strings.HasPrefix(line, "|") || strings.HasPrefix(line, ":")):
			part = append(part, line)
		}
	}

	raw, err := termscript.DecodeCapture(strings.Join(part, "\n") + "\n")
	if err != nil {
		t.Fatalf("the capture of TYPE %s: %v", name, err)
	}

	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	_, text, _ = strings.Cut(text, "TYPE "+name+"\n")

	return strings.TrimSuffix(text, "$ ")
}

// edt172Compare holds govax's part of the capture to VMS's, case by case.
func edt172Compare(t *testing.T, vax, govax, dump string, c edt172Cases) {
	t.Helper()

	o := edtOracle{skip: edt172Skip}
	wantText, order := edt166Split(t, vax)
	gotText, _ := edt166Split(t, govax)
	want, _ := edt169Shots(vax)
	got, _ := edt169Shots(govax)

	var failed, reported []string

	differing := map[string]bool{}
	pictures := map[string][]int{}

	note := func(key, diff, why string) {
		switch {
		case diff == "":
			return
		case why != "":
			reported = append(reported, fmt.Sprintf("%s (%s):\n%s", key, why, diff))
		default:
			failed = append(failed, key+":\n"+diff)
		}

		differing[key] = true
	}

	formFeeds := 0

	for _, id := range order {
		if c.text[id] {
			w, g := o.skipped("*", wantText[id]), o.skipped("*", gotText[id])
			if c.formFeeds {
				var n int
				g, n = edt172FormFeeds(g)
				formFeeds += n
			}

			diff := edt166Compare(w, g)

			if diff != "" && dump != "" {
				wj, _ := edt166Join(w)
				gj, _ := edt166Join(g)
				_ = os.WriteFile(filepath.Join(dump, id+".vms"), []byte(wj), 0o644)
				_ = os.WriteFile(filepath.Join(dump, id+".govax"), []byte(gj), 0o644)
			}

			note(id, diff, c.theirs[id])

			continue
		}

		w, g := edt172HelpMask(want[id]), edt172HelpMask(got[id])
		diff, which := edt169Compare(w, g)

		if diff != "" {
			pictures[id] = differingPictures(which)

			if dump != "" {
				_ = os.WriteFile(filepath.Join(dump, id+".vms"), []byte(edt169Join(w)), 0o644)
				_ = os.WriteFile(filepath.Join(dump, id+".govax"), []byte(edt169Join(g)), 0o644)
			}
		}

		note(id, diff, edt172Why(c.pictures, id, which, len(w) == len(g)))
	}

	sort.Strings(reported)

	for _, r := range reported {
		t.Logf("differs, as expected: %s", r)
	}

	for _, f := range failed {
		t.Errorf("differs from VMS: %s", f)
	}

	staleText(t, c.theirs, differing)
	stalePictures(t, c.pictures, pictures)

	if c.formFeeds && formFeeds == 0 {
		t.Error("no form feed of govax's left to take out: the driver now makes them line feeds, so formFeeds can go")
	}
}

// edt172FormFeeds is govax's steps with each form feed taken out of
// their output, and how many there were. VMS's terminal driver writes a
// form feed to a /NOFORM terminal (a VT100's default) as line feeds, by
// a rule edt172f.script is to settle; govax's sends the form feed. The
// milestone's L01 types PRINT's file, which begins with one, so L01's
// text is compared without them until the driver follows VMS. Not EDT's:
// the files are the same.
func edt172FormFeeds(steps []edt166Step) ([]edt166Step, int) {
	out := make([]edt166Step, len(steps))
	n := 0

	for i, st := range steps {
		n += strings.Count(st.output, "\f")
		st.output = strings.ReplaceAll(st.output, "\f\n", "")
		st.output = strings.ReplaceAll(st.output, "\f", "")
		out[i] = st
	}

	return out, n
}

// edt172HelpMask is a case's pictures with the keypad diagram's text in
// govax's own words masked (edt170HelpMaskPicture), in the pictures taken
// after the HELP key alone.
func edt172HelpMask(shots []edt169Shot) []edt169Shot {
	out := make([]edt169Shot, len(shots))

	for i, shot := range shots {
		out[i] = shot

		if shot.after == "KEY PF2" {
			out[i].picture = edt170HelpMaskPicture(shot.picture)
		}
	}

	return out
}

// edt172Why is the reason a case's pictures differ, as edt169Why gives
// it from theirs.
func edt172Why(theirs map[string]map[int]string, key string, which []int, sameCount bool) string {
	reasons := theirs[key]
	if reasons == nil {
		return ""
	}

	if why, ok := reasons[0]; ok {
		return why
	}

	if !sameCount {
		return ""
	}

	var whys []string

	for _, n := range which {
		why, ok := reasons[n]
		if !ok {
			return ""
		}

		whys = append(whys, fmt.Sprintf("%d: %s", n, why))
	}

	return strings.Join(whys, "; ")
}

// The files the milestone's sessions leave, as DCL's TYPE shows them,
// each followed through the script's keys by hand (the phase doc's
// progress log, subtask 4): K01's SORT.FOR;2, and L01's SORT.NEW,
// PART.FOR (its WRITE), and SORT.LIS (its PRINT). The rules that the
// earlier probes held to VMS decide the details: FILL's line break and
// the blank it leaves at a line's end, TAB ADJUST's tabs.
var (
	edt172Sorted = strings.Join([]string{
		"      PROGRAM SORT C     Added in keypad mode ",
		"      INTEGER N, I, J, Typed text\t",
		"      PARAMETER (N = 10)",
		"      INTEGER ITEMS(N)",
		"      DATA ITEMS /42, 7, 19, 3, 88, 51, 26, 64, 15, 30/",
		"C",
		"C     Sort the ITEMS into ascending order",
		"      DO 20 I = 1, N - 1",
		"         DO 10 J = I + 1, N",
		"            IF (ITEMS(J) .LT. ITEMS(I)) THEN",
		"               T = ITEMS(I)",
		"               ITEMS(I) = ITEMS(J)",
		"               ITEMS(J) = T",
		"            END IF",
		"   10    CONTINUE",
		"   20 CONTINUE",
		"C",
		"C     Print the sorted ITEMS",
		"      PRINT *, 'Sorted:'",
		"      DO 30 I = 1, N",
		"         PRINT *, ITEMS(I)",
		"   30 CONTINUE",
		"      END",
		"\f",
		"C     SWAP - exchanges two integers",
		"      SUBROUTINE SWAP (A, B)",
		"      INTEGER A, B, T",
		"      T = A",
		"      A = B",
		"      B = T",
		"      RETURN",
		"      END",
		"C",
		"C     TOTAL - the sum of a ITEMS",
		"      INTEGER FUNCTION TOTAL (ITEMS, N)",
		"      INTEGER N, ITEMS(N), I",
		"      TOTAL = 0",
		"      DO 40 I = 1, N",
		"         TOTAL = TOTAL + ITEMS(I)",
		"   40 CONTINUE",
		"      RETURN",
		"      END",
		"C     A small program for the EDT milestone",
		"ITEMSC     SORT.FOR - sorts a ITEMS of numbers",
		"",
		"",
	}, "\n")

	edt172New = strings.Join([]string{
		"C     a comment of some length, to be filled with the next line",
		"C     SORT.FOR - sorts a TABLE of numbers C     A program for the EDT",
		"milestone, line mode ",
		"C     Inserted by line mode",
		"      INTEGER N, I, J, T",
		"      PARAMETER (N = 10)",
		"      INTEGER TABLE(N)",
		"      DATA TABLE /42, 7, 19, 3, 88, 51, 26, 64, 15, 30/",
		"C",
		"C     Sort the TABLE into ascending order",
		"      DO 20 I = 1, N - 1",
		"         DO 10 J = I + 1, N",
		"            IF (TABLE(J) .LT. TABLE(I)) THEN",
		"\t\t\t       T = TABLE(I)",
		"\t\t\t       TABLE(I) = TABLE(J)",
		"\t\t\t       TABLE(J) = T",
		"\t\t\t    END IF",
		"   10    CONTINUE",
		"   20 CONTINUE",
		"C",
		"C     Print the sorted TABLE",
		"      PRINT *, 'Sorted:'",
		"      DO 30 I = 1, N",
		"         PRINT *, TABLE(I)",
		"   30 CONTINUE",
		"      END",
		"C",
		"C     Sort the TABLE into ascending order",
		"C     SWAP - exchanges two integers",
		"      SUBROUTINE SWAP (A, B)",
		"      INTEGER A, B, T",
		"      T = A",
		"      A = B",
		"      B = T",
		"      RETURN",
		"      END",
		"      INTEGER FUNCTION TOTAL (LIST, N)",
		"      INTEGER N, LIST(N), I",
		"      TOTAL = 0",
		"      DO 40 I = 1, N",
		"         TOTAL = TOTAL + LIST(I)",
		"   40 CONTINUE",
		"      RETURN",
		"      END",
		"C",
		"C     TOTAL - the sum of a list",
		"",
	}, "\n")

	edt172Part = strings.Join([]string{
		"milestone, line mode ",
		"C     Inserted by line mode",
		"      INTEGER N, I, J, T",
		"      PARAMETER (N = 10)",
		"",
	}, "\n")

	edt172Listing = strings.Join([]string{
		"\f",
		"",
		"",
		"    1.2     milestone, line mode ",
		"    3       C     Inserted by line mode",
		"    4             INTEGER N, I, J, T",
		"    5             PARAMETER (N = 10)",
		"",
	}, "\n")
)

// TestEDT172Sizes is the milestone's keypad session at 132 by 50 and at
// 100 by 30 (testdata/edt172/edt172s.script), its EXPECT lines worked out
// by hand from Phase 169's scaling rules: the script's failures are the
// test's. Each session leaves the file K01 leaves at 24 by 80.
func TestEDT172Sizes(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "edt172", "edt172s.script"))
	if err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	r := s.RunScript(string(src))
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	if dump := os.Getenv("GOVAX_EDT172_DUMP"); dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "sizes.capture"), []byte(r.Capture), 0o644)
	}

	for _, name := range []string{"SORT.FOR;2", "SORT.FOR;3"} {
		if got := edt172Typed(t, r.Capture, name); got != edt172Sorted {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, edt172Sorted)
		}
	}
}

// The probe's cases held by their text: those at DCL and line mode
// (P01's hardcopy change mode included); the rest are on the screen.
var edt172pText = map[string]bool{
	"S01": true, "P01": true, "P02": true, "P03": true, "P04": true, "P09": true,
}

// edt172pTheirs and edt172pPicturesTheirs are the probe's cases that
// differ from VMS's for a reason, as edt172Theirs.
var (
	edt172pTheirs         = map[string]string{}
	edt172pPicturesTheirs = map[string]map[int]string{
		// The driver's Cancel notice: VMS's began with CR, or with CR LF
		// once a command was typed on the screen, by no rule the cases
		// show, and VMS then redrew a row off (Phase 169's Decision 14).
		"P05": {15: cancelNotice},
		"P10": {2: cancelNotice, 3: cancelRedraw, 4: cancelRedraw, 5: cancelNotice, 6: cancelRedraw},

		// SHOW BUFFER's count of MAIN's lines read on the screen: VMS's
		// 44, 44, and 64 (at lines 1, 21, and 51, windows of 22) where
		// govax reads as the window needs (22, 22, 51); no rule fits
		// with 111 at line 111 and 199 at the end, both govax's too.
		"P07": {2: readAhead, 4: readAhead, 6: readAhead},
	}
)

// TestEDT172Probe types the probe of the unconfirmed rules
// (testdata/edt172/edt172p.script, the phase doc's Part A.4) at govax.
// Once vax/edt172p.capture is there, it holds each case to VMS: S01,
// P01 to P04 and P09 by their text, the others by their pictures.
func TestEDT172Probe(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	edt172Probe(t, "edt172p", edt172Cases{
		text: edt172pText, theirs: edt172pTheirs, pictures: edt172pPicturesTheirs,
	})
}

// TestEDT172FormFeeds types the probe of form feeds at a /NOFORM
// terminal (testdata/edt172/edt172f.script, Part A.4's F01) at govax.
// Once vax/edt172f.capture is there, it holds its cases to VMS by their
// text.
func TestEDT172FormFeeds(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	edt172Probe(t, "edt172f", edt172Cases{
		text: map[string]bool{"S01": true, "F01": true}, theirs: edt172fTheirs, pictures: map[string]map[int]string{},
	})
}

// edt172fTheirs are the form feed probe's cases that differ from VMS's
// for a reason, as edt172Theirs.
var edt172fTheirs = map[string]string{
	"F01": "VMS's driver writes a form feed to a /NOFORM terminal as line feeds with one CR among them, by a rule the run doesn't settle; govax's sends the form feed, as both do under /FORM (DEVIATIONS.md). VMS's SET TERMINAL also writes ESC > (DCL's)",
}

// edt172Probe types testdata/edt172's name.script at govax, and once
// vax/name.capture is there holds it to VMS's as c says.
func edt172Probe(t *testing.T, name string, c edt172Cases) {
	t.Helper()

	dir := filepath.Join("..", "..", "testdata", "edt172")

	src, err := os.ReadFile(filepath.Join(dir, name+".script"))
	if err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	r := s.RunScript("SET FAILURE CONTINUE\n" + edt169Convert(name, string(src)))
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	dump := os.Getenv("GOVAX_EDT172_DUMP")
	if dump != "" {
		_ = os.WriteFile(filepath.Join(dump, name+".capture"), []byte(r.Capture), 0o644)
	}

	vax, err := os.ReadFile(filepath.Join(dir, "vax", name+".capture"))
	if os.IsNotExist(err) {
		t.Log("no capture from the VAX yet: govax's run checked alone")

		return
	} else if err != nil {
		t.Fatal(err)
	}

	edt172Compare(t, string(vax), edt166Parts(r.Capture)[name], dump, c)
}
