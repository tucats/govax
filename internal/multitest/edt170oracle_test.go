package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The keypad probe's oracle (docs/planning/PHASE-170 - EDT keypad
// mode.md, Decision 11). testdata/edt170's four scripts typed their keys
// at VMS 7.1 on simh, taking a picture of the screen after each key in
// keypad mode. TestEDT170Oracle types the same keys at govax's driven
// console, each when the terminal reads, and holds govax to VMS two ways:
// the cases at line mode and DCL (SHOW KEY's and DEFINE KEY's) by their
// text, as TestEDT166Oracle holds edt166's, and every case by its
// pictures, as TestEDT169Oracle holds edt169's.
//
// edt170c's run stopped at K03's Ctrl/E, simh's WRU character
// (testdata/edt170/README.md), so its script is typed only to that key,
// and only K03's pictures before it are compared. edt170d runs the rest.
//
// GOVAX_EDT170_DUMP names a directory to write both sides of each case
// that differs to, as <case>.vms and <case>.govax, and the whole run's
// capture as govax.capture.

// edt170Scripts are the probe's scripts, in the order they ran.
var edt170Scripts = []string{"edt170", "edt170b", "edt170c", "edt170d"}

// edt170Stop is the statement edt170c's run stopped at: the script is
// typed to it, and K03's pictures compared up to it.
const edt170Stop = "KEY CTRL/E"

// edt170Text are the cases held to VMS by their text: those at DCL and
// line mode, which take no pictures but at their end.
var edt170Text = map[string]bool{
	"edt170 S01": true, "edt170 S02": true, "edt170 K01": true, "edt170 K02": true,
	"edt170 X01": true, "edt170b S03": true, "edt170b X02": true, "edt170c S04": true,
	"edt170d S05": true, "edt170d X04": true,
}

// edt170Skip are the statements whose steps the text comparison leaves
// out, as edt167Skip: SET TERMINAL's sequence on the VAX, and the files'
// allocation (the VAX's cluster), aren't EDT's.
var edt170Skip = []string{`TYPE "SET TERMINAL/DEVICE_TYPE`, `TYPE "DIRECTORY/SIZE`}

// edt170Unskipped is steps without those edt170Skip leaves out.
func edt170Unskipped(steps []edt166Step) []edt166Step {
	var kept []edt166Step

	for _, st := range steps {
		drop := false

		for _, prefix := range edt170Skip {
			drop = drop || strings.HasPrefix(st.statement, prefix)
		}

		if !drop {
			kept = append(kept, st)
		}
	}

	return kept
}

// edt170Pending are the cases a later subtask of the phase finishes, by
// the subtask: the oracle reports their differences and doesn't fail.
// Each subtask takes its cases out.
var edt170Pending = map[string]string{
	"edt170b R02": "COMMAND, subtask 5", "edt170b C01": "FIND, subtask 5",
	"edt170b G01": "COMMAND, subtask 5", "edt170b F01": "FIND, subtask 5",
	"edt170b F02": "FIND, subtask 5", "edt170b P01": "COMMAND, subtask 5",
	"edt170b X02": "P01's SAVE.TXT, subtask 5", "edt170c S04": "P01's SAVE.TXT, subtask 5",
	"edt170c K03": "Ctrl/K, subtask 7",
	"edt170d S05": "P01's SAVE.TXT, subtask 5", "edt170d K04": "Ctrl/K, subtask 7",
	"edt170d E01": "prompts, subtask 5", "edt170d H01": "HELP, subtask 8",
	"edt170d T01": "COMMAND, subtask 5", "edt170d Z01": "COMMAND, subtask 5",
	"edt170d X04": "P01's SAVE.TXT, subtask 5",
}

// edt170Theirs are the cases whose pictures differ from VMS's for a
// reason, with the reason, by picture (0 for any), as edt169Theirs.
var edt170Theirs = map[string]map[int]string{
	// After Ctrl/Z, VMS's line mode prompt came as LF and * with no CR
	// (its driver's count of the columns, escape sequences counted), and
	// QUIT then left the page a row further up than govax's.
	"edt170 I01":  {12: noPromptCR, 49: noPromptCR},
	"edt170 I02":  {16: noPromptCR},
	"edt170d Z01": {14: cancelNotice, 15: cancelRedraw, 21: noPromptCR},
	"edt170d Z02": {2: ctrlTLine, 3: ctrlTLine, 5: noPromptCR},
}

// Reasons edt170Theirs gives more than once.
const (
	noPromptCR   = "VMS's line mode prompt after Ctrl/Z came without its CR, the page then a row further up (the driver's column count)"
	cancelRedraw = "VMS redrew from where it believed the cursor was, a row off after the Cancel notice (Phase 169's Decision 14)"
	ctrlTLine    = "the driver's Ctrl/T line: VMS's over the cursor's row, govax's on a row of its own, its values the system's (DEVIATIONS.md)"
)

// edt170Convert is a probe script as edt169Convert makes it, edt170c's
// cut at its stop: Ctrl/U then cancels Ctrl/K's prompt, and Ctrl/Z and
// QUIT leave EDT, so the scripts after it begin at DCL. Then an empty
// SHORT.JOU is made, as the stopped session left one on the VAX, for
// edt170d's S05 to list and delete.
func edt170Convert(name, src string) string {
	if name == "edt170c" {
		if i := strings.Index(src, edt170Stop+"\n"); i >= 0 {
			src = src[:i] + "KEY CTRL/U\nKEY CTRL/Z\nTYPE \"QUIT\"\n" +
				"TYPE \"CREATE SHORT.JOU\"\nKEY CTRL/Z\n"
		}
	}

	return edt169Convert(name, src)
}

// edt170Cut is a case's pictures up to its stop, for edt170c's K03.
func edt170Cut(shots []edt169Shot) []edt169Shot {
	for i, s := range shots {
		if s.after == edt170Stop {
			return shots[:i]
		}
	}

	return shots
}

// TestEDT170Oracle runs the probe's scripts at govax and compares.
func TestEDT170Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join("..", "..", "testdata", "edt170")
	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	script := "SET FAILURE CONTINUE\n"

	for _, name := range edt170Scripts {
		src, err := os.ReadFile(filepath.Join(dir, name+".script"))
		if err != nil {
			t.Fatal(err)
		}

		script += edt170Convert(name, string(src))
	}

	r := s.RunScript(script)
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	dump := os.Getenv("GOVAX_EDT170_DUMP")
	if dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "govax.capture"), []byte(r.Capture), 0o644)
	}

	parts := edt166Parts(r.Capture)

	var failed, reported, pending []string

	note := func(key, diff, why string) {
		switch {
		case diff == "":
		case why != "":
			reported = append(reported, fmt.Sprintf("%s (%s):\n%s", key, why, diff))
		case edt170Pending[key] != "":
			pending = append(pending, fmt.Sprintf("%s (%s):\n%s", key, edt170Pending[key], diff))
		default:
			failed = append(failed, key+":\n"+diff)
		}
	}

	for _, name := range edt170Scripts {
		vax, err := os.ReadFile(filepath.Join(dir, "vax", name+".capture"))
		if err != nil {
			t.Fatal(err)
		}

		wantText, _ := edt166Split(t, string(vax))
		gotText, _ := edt166Split(t, parts[name])
		want, order := edt169Shots(string(vax))
		got, _ := edt169Shots(parts[name])

		for _, id := range order {
			key := name + " " + id

			if name == "edt170c" && id != "S04" && id != "K03" {
				// Past the stop: nothing of VMS's to compare.
				continue
			}

			if edt170Text[key] {
				note(key, edt166Compare(edt170Unskipped(wantText[id]), edt170Unskipped(gotText[id])), "")
			}

			w, g := want[id], got[id]
			if key == "edt170c K03" {
				w, g = edt170Cut(w), edt170Cut(g)
			}

			diff, which := edt169Compare(w, g)
			if diff != "" && dump != "" {
				_ = os.WriteFile(filepath.Join(dump, key+".vms"), []byte(edt169Join(w)), 0o644)
				_ = os.WriteFile(filepath.Join(dump, key+".govax"), []byte(edt169Join(g)), 0o644)
			}

			note(key, diff, edt170Why(key, which, len(w) == len(g)))
		}
	}

	sort.Strings(reported)

	for _, r := range reported {
		t.Logf("differs, as expected: %s", r)
	}

	for _, p := range pending {
		t.Logf("differs, pending: %s", p)
	}

	for _, f := range failed {
		t.Errorf("differs from VMS: %s", f)
	}
}

// edt170Why is the reason a case's pictures differ, as edt169Why gives it
// from edt170Theirs.
func edt170Why(key string, which []int, sameCount bool) string {
	reasons := edt170Theirs[key]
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
