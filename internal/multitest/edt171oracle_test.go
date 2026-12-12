package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The startup, macro, journal, and HELP probe's oracle
// (docs/planning/PHASE-171 - EDT startup macros journal help.md, subtask
// 7). testdata/edt171's four scripts typed their keys at VMS 7.1 on simh;
// vax/*.capture is what VMS sent, with pictures of the screen.
// TestEDT171Oracle types the same keys at govax's driven console, each
// when the terminal reads, and holds govax to VMS as TestEDT170Oracle
// does: the cases at DCL and line mode by their text, the cases on the
// screen by their pictures.
//
// HELP's text is VMS's on the VAX and govax's own here (Phase 166's
// Decision 11), so HELP's cases are held by their layout alone
// (edt171Layout): where the names, the lists, the empty lines, and the
// prompts fall, each run of the text a single mark.
//
// GOVAX_EDT171_DUMP names a directory to write both sides of each case
// that differs to, as <case>.vms and <case>.govax, and the whole run's
// capture as govax.capture.

// edt171Scripts are the probe's scripts, in the order they ran: the
// fourth part went second (testdata/edt171/README.md).
var edt171Scripts = []string{"edt171", "edt171d", "edt171b", "edt171c"}

// edt171Screen are the cases held to VMS by their pictures: those on the
// screen, whose bytes are govax's own way of drawing it (Phase 166's
// Decision 7).
var edt171Screen = map[string]bool{
	"edt171 C11": true, "edt171 M07": true, "edt171d M10": true,
	"edt171b R06": true, "edt171c H06": true, "edt171c H07": true,
}

// edt171Help are the cases held to VMS by HELP's layout (edt171Layout).
var edt171Help = map[string]bool{
	"edt171c H01": true, "edt171c H02": true, "edt171c H03": true,
	"edt171c H04": true, "edt171c H05": true, "edt171c H08": true,
}

// edt171Skip are the steps the oracle compares cases without, as
// edt167Skip.
var edt171Skip = map[string]edtSkip{
	"*": {[]string{`TYPE "DUMP`, `TYPE "SET TERMINAL/DEVICE_TYPE`, `TYPE "DIRECTORY/SIZE`},
		"DUMP's layout and the files' allocation, and SET TERMINAL's sequence on the VAX, aren't EDT's"},
	"edt171 S01": {[]string{`TYPE "DIRECTORY/DATE SYS$`},
		"the system's own files: the oracle's console has no SYS$LOGIN, and " + edt167SysCommon},
	"edt171c H05": {[]string{`TYPE "HELP"`, `TYPE "HELP JOURNAL"`},
		"HELP in DCL's HELPLIB: its topics are each system's own"},
}

// edt171Theirs are the cases whose output differs from VMS's for a
// reason, with the reason.
var edt171Theirs = map[string]string{
	"edt171 C14": "a startup file that names itself: VMS's EDT looped until Ctrl/Y, govax's stops after 64 transfers " +
		"with CMDLOOP (Decision 3), so the Ctrl/Y and EXIT after it come at DCL",
	"edt171 M08":  "a macro that calls itself: VMS's EDT faulted, govax's stops at a depth of 64 with MACRODEPTH (Decision 5)",
	"edt171d M11": "a macro that calls itself: VMS's EDT faulted (OPCDEC), govax's stops with MACRODEPTH (Decision 5)",
	"edt171 X01":  "the journals that C14's and M08's lost sessions left on the VAX: govax's EDT ended those sessions by QUIT",
}

// edt171Pending are the cases a later subtask of the phase finishes, as
// edt170Pending.
var edt171Pending = map[string]string{}

// edt171PicturesTheirs are the screen cases whose pictures differ from
// VMS's for a reason, by picture (0 for any), as edt170Theirs.
var edt171PicturesTheirs = map[string]map[int]string{
	// After Ctrl/Z, VMS's line mode prompt came as LF and * with no CR, the
	// page then a row further up than govax's (as edt170's).
	"edt171 C11": {2: noPromptCR},

	// govax's journal holds every key read, where VMS's held the last keys
	// back in a 20-byte record (Decision 6): the recovery replayed R06's
	// UP too, so the cursor is a row higher, and the text typed after it
	// goes in there.
	"edt171b R06": {3: journalAll, 4: journalAll},
}

// journalAll is why a recovered keypad session differs: Decision 6's
// journal of every key.
const journalAll = "govax's journal held the session's last key (UP), which VMS's 20-byte records hadn't written (Decision 6)"

// edt171Self is a line of C14's loop: SHOW COMMAND in the file that names
// itself, which VMS wrote about 58,000 times before Ctrl/Y.
var edt171Self = regexp.MustCompile(`(SELF\n){3,}`)

// edt171Header is LIBRARY/LIST's header (S04), the library's dates,
// creator, and format: the librarian's, not EDT's. The modules' names
// after it are compared.
var edt171Header = regexp.MustCompile(`(?s)Directory of HELP library .*?Library history records: *\d+\n(Library is in DCX data reduced format\n)?`)

// edt171Cut is a case's output with C14's run of SELF lines cut to three,
// the few passes the comparison needs, and LIBRARY/LIST's header to a
// mark. The run goes on through the keys typed during it, its lines split
// among their steps, so a case that holds one is compared as one step.
func edt171Cut(steps []edt166Step) []edt166Step {
	var joined strings.Builder

	for _, st := range steps {
		joined.WriteString(st.output)
	}

	if text := edt166Normalize(joined.String()); edt171Self.MatchString(text) {
		return []edt166Step{{
			statement: steps[0].statement + " and the keys after it",
			output:    edt171Self.ReplaceAllString(text, "SELF\nSELF\nSELF\n"),
		}}
	}

	out := make([]edt166Step, len(steps))

	for i, st := range steps {
		st.output = edt171Header.ReplaceAllString(edt166Normalize(st.output), "<header>\n")
		out[i] = st
	}

	return out
}

// edt171Layout is a case's steps with HELP's text taken out: each line
// that is a name (no small letters: a topic's heading, a list's row), an
// empty line, a prompt and its command, `Additional information
// available:`, or a `Sorry` is kept, and each run of other lines (and the
// empty lines within it) is one `<text>`. The names are VMS's (EDTHELP's
// topics are), the words between them each system's own.
func edt171Layout(steps []edt166Step) []edt166Step {
	out := make([]edt166Step, len(steps))

	for i, st := range steps {
		st.output = edt171LayoutText(edt166Normalize(st.output))
		out[i] = st
	}

	return out
}

// edt171TextRun is a run of <text> lines with empty lines among them.
var edt171TextRun = regexp.MustCompile(`<text>(\n+<text>)+`)

// edt171Name is a line edt171Layout keeps as a name: a topic's heading
// or a list's row, upper case, not indented, and not a sentence (ending
// in a period, as VMS's "HELP JOURNAL." in H02's text).
var edt171Name = regexp.MustCompile(`^[A-Z/()^][A-Z0-9_$/()^\[\]:. -]*[^.]$|^[A-Z^]$`)

// edt171LayoutText is one step's output as edt171Layout keeps it. A line
// of blanks is an empty line (VMS's text has them, govax's doesn't).
func edt171LayoutText(s string) string {
	lines := strings.Split(s, "\n")

	for i, line := range lines {
		switch {
		case strings.TrimSpace(line) == "":
			lines[i] = ""
		case strings.HasPrefix(line, "*"),
			strings.HasPrefix(line, "$ "),
			line == "Additional information available:",
			strings.HasPrefix(line, "Sorry, no documentation on "),
			edt171Name.MatchString(line):
		default:
			lines[i] = "<text>"
		}
	}

	return edt171TextRun.ReplaceAllString(strings.Join(lines, "\n"), "<text>")
}

// edt171HelpScreen is H06's pictures with HELP's text taken out: a
// picture of HELP's output at "Press return to continue" becomes its
// header, its last row and that row's rendition, the rows that are names
// (edt171Name, a topic's heading or a list's row) in order, and whether
// any row but the command's and the last is in reverse video. Where the
// rows fall isn't compared: VMS's text and govax's are of different
// lengths, so the page scrolls by different counts. Any other picture
// is kept.
func edt171HelpScreen(shots []edt169Shot) []edt169Shot {
	out := make([]edt169Shot, len(shots))

	for i, shot := range shots {
		out[i] = edt169Shot{after: shot.after, picture: edt171HelpPicture(shot.picture)}
	}

	return out
}

// edt171HelpPicture masks one picture (edt171HelpScreen).
func edt171HelpPicture(pic []string) []string {
	if len(pic) < 2 || !strings.Contains(strings.Join(pic, "\n"), "|Press return to continue") {
		return pic
	}

	var (
		names   []string
		last    []string
		command = map[int]bool{}
		reverse []int
	)

	for _, line := range pic[1:] {
		if m := edt169Row.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])

			text := strings.TrimRight(m[2], " ")

			switch {
			case n == 24:
				last = append(last, line)
			case strings.HasPrefix(text, "Command: "), strings.HasPrefix(text, "EXT "):
				command[n] = true
			case edt171Name.MatchString(text):
				names = append(names, text)
			}

			continue
		}

		if m := edt169Reverse.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[2])

			if n == 24 {
				last = append(last, line)
			} else {
				reverse = append(reverse, n)
			}
		}
	}

	plain := "the help lines in normal video"

	for _, n := range reverse {
		if !command[n] {
			plain = "a help line in reverse video"
		}
	}

	return append(append(append([]string{pic[0]}, last...), names...), plain)
}

// TestEDT171Oracle runs the probe's scripts at govax and compares.
func TestEDT171Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join("..", "..", "testdata", "edt171")
	// EXIT at DCL's command level 0 does nothing, as on VMS: the scripts
	// type it after Ctrl/Y, where a command that ran an image may already
	// have run EDT down (edt171b's J01 and J03), and after C14's and
	// M08's loops, which govax's EDT ends itself.
	s := multitest.New(t, multitest.Options{
		DrivenConsole: true, SystemVolume: true,
		Settings: map[string]string{"vax.console.exit": "false"},
	})

	script := "SET FAILURE CONTINUE\n"

	for _, name := range edt171Scripts {
		src, err := os.ReadFile(filepath.Join(dir, name+".script"))
		if err != nil {
			t.Fatal(err)
		}

		script += edt169Convert(name, string(src))
	}

	r := s.RunScript(script)
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	dump := os.Getenv("GOVAX_EDT171_DUMP")
	if dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "govax.capture"), []byte(r.Capture), 0o644)
	}

	parts := edt166Parts(r.Capture)
	o := edtOracle{skip: edt171Skip}

	var failed, reported, pending []string

	differing := map[string]bool{}

	// pictures is the pictures of each screen case that differs
	// (stalePictures).
	pictures := map[string][]int{}

	note := func(key, diff, why string) {
		if diff != "" {
			differing[key] = true
		}

		switch {
		case diff == "":
		case why != "":
			reported = append(reported, fmt.Sprintf("%s (%s):\n%s", key, why, diff))
		case edt171Pending[key] != "":
			pending = append(pending, fmt.Sprintf("%s (%s):\n%s", key, edt171Pending[key], diff))
		default:
			failed = append(failed, key+":\n"+diff)
		}
	}

	for _, name := range edt171Scripts {
		vax, err := os.ReadFile(filepath.Join(dir, "vax", name+".capture"))
		if err != nil {
			t.Fatal(err)
		}

		wantText, order := edt166Split(t, string(vax))
		gotText, _ := edt166Split(t, parts[name])
		want, _ := edt169Shots(string(vax))
		got, _ := edt169Shots(parts[name])

		for _, id := range order {
			key := name + " " + id

			if edt171Screen[key] {
				w, g := want[id], got[id]
				if key == "edt171c H06" {
					w, g = edt171HelpScreen(w), edt171HelpScreen(g)
				}

				diff, which := edt169Compare(w, g)
				if diff != "" {
					pictures[key] = differingPictures(which)
				}

				if diff != "" && dump != "" {
					_ = os.WriteFile(filepath.Join(dump, key+".vms"), []byte(edt169Join(w)), 0o644)
					_ = os.WriteFile(filepath.Join(dump, key+".govax"), []byte(edt169Join(g)), 0o644)
				}

				note(key, diff, edt171Why(key, which, len(w) == len(g)))

				continue
			}

			w, g := o.skipped(key, wantText[id]), o.skipped(key, gotText[id])
			if edt171Help[key] {
				w, g = edt171Layout(w), edt171Layout(g)
			} else {
				w, g = edt171Cut(w), edt171Cut(g)
			}

			diff := edt166Compare(w, g)
			if diff != "" && dump != "" {
				wj, _ := edt166Join(w)
				gj, _ := edt166Join(g)
				_ = os.WriteFile(filepath.Join(dump, key+".vms"), []byte(wj), 0o644)
				_ = os.WriteFile(filepath.Join(dump, key+".govax"), []byte(gj), 0o644)
			}

			note(key, diff, edt171Theirs[key])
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

	for key := range edt171Pending {
		if !differing[key] {
			t.Errorf("%s matches VMS: take it off edt171Pending", key)
		}
	}

	staleText(t, edt171Theirs, differing)
	stalePictures(t, edt171PicturesTheirs, pictures)
}

// edt171Why is the reason a screen case's pictures differ, as edt169Why
// gives it from edt171PicturesTheirs.
func edt171Why(key string, which []int, sameCount bool) string {
	reasons := edt171PicturesTheirs[key]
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
