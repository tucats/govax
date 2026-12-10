package console_test

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// Phase 139's oracle (docs/planning/PHASE-139 - file selection
// qualifiers.md's Part B): govax's run of testdata/sel139's procedures,
// held case by case to VMS 7.1's (vax/sel139.log and vax/terminal.log).
// TestSel139Probe runs them; these helpers cut a log into its cases and
// make the two sides comparable.

// sel139Case matches a case's heading line, "#### CASE D01: title".
var sel139Case = regexp.MustCompile(`^#### CASE ([A-Z][0-9]+):`)

// sel139Normal are the rewrites that make govax's log and VMS's alike
// where they differ only by when and where they ran: a mark's time (each
// run's own), a STATUS line's hex (VMS's is $STATUS's string's address,
// F$FAO's !XL of a string; only the message after it says anything),
// SUBMIT's job lines (the queue's entry number, the time, the log's
// default directory, and the node, the VAX's and govax's own), and a
// file's ID (each volume's own).
var sel139Normal = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`"\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d"`), `"<time>"`},
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`), `<time>`},
	{regexp.MustCompile(`^STATUS %X[0-9A-F]{8} `), "STATUS "},
	{regexp.MustCompile(`entry \d+\)`), "entry n)"},
	{regexp.MustCompile(`^( +)\d+( +[A-Z0-9]+ +SYSTEM +Holding)$`), "${1}n$2"},
	{regexp.MustCompile(`^ *Submitted .*$`), "Submitted ..."},
	{regexp.MustCompile(`DELETE/ENTRY=\d*`), "DELETE/ENTRY=n"},
	{regexp.MustCompile(`_[A-Z0-9]+\$DUA1:`), "_NODE$DUA1:"},
	{regexp.MustCompile(`File ID:  \(\d+,\d+,\d+\) *`), "File ID:  (n)"},
}

// sel139Cases cuts log into its cases, each the lines after its heading
// up to the next case or section, normalized: the builds' output
// (SEL139B.COM's, between ######## BUILD and ######## BUILT, which holds
// each file's dates) left out, with the lines that run it, blank lines,
// the procedure's comments, and the bare prompt the pasted terminal log
// ends with.
func sel139Cases(log string) map[string][]string {
	cases := map[string][]string{}
	id := ""
	building := false

	for line := range strings.SplitSeq(strings.ReplaceAll(log, "\r", ""), "\n") {
		line = strings.TrimRight(line, " ")

		switch {
		case line == "######## BUILD":
			building = true

			continue
		case line == "######## BUILT":
			building = false

			continue
		case building:
			continue
		case strings.HasPrefix(line, "######## "):
			id = ""

			continue
		}

		if m := sel139Case.FindStringSubmatch(line); m != nil {
			id = m[1]
			cases[id] = []string{}

			continue
		}

		if id == "" || line == "" || line == "$" || strings.HasPrefix(line, "$ !") ||
			strings.HasPrefix(line, `$ WRITE SYS$OUTPUT "#### CASE`) ||
			strings.HasPrefix(line, `$ WRITE SYS$OUTPUT "ANSWER:`) ||
			strings.HasPrefix(line, "$ @SEL$TOP:[000000]SEL139B") ||
			strings.HasPrefix(line, "$ V = F$VERIFY(0)") || line == "$ EXIT" ||
			strings.HasPrefix(line, "$ !------") || strings.HasPrefix(line, "$ $ @") {
			continue
		}

		// A one-digit day's padding blank goes first (testproc.UnpadDay), so a
		// date's column is the same on any day of the month.
		line = testproc.UnpadDay(line)

		for _, n := range sel139Normal {
			line = n.re.ReplaceAllString(line, n.with)
		}

		cases[id] = append(cases[id], line)
	}

	return cases
}

// sel139Known are the cases where govax still answers otherwise than VMS
// 7.1, each with why: what govax lacks (docs/DEVIATIONS.md's Phase 139
// entry), or what differs by how the two ran. The test holds every other
// case to VMS's, and these to still differing, so that one govax comes to
// answer rightly is taken off the list.
var sel139Known = map[string]string{
	// COPY of several files to one output with an absolute /SINCE: VMS
	// 7.1 made an output each, where round 2's /SINCE=YESTERDAY
	// concatenated (docs/planning/PHASE-139 - file selection
	// qualifiers.md, C.1: not understood).
	"C07": "COPY to one output with an absolute /SINCE",
	// F$FILE_ATTRIBUTES(,"VERLIMIT"): VMS 7.1 hasn't the item.
	"E10": "VERLIMIT", "E11": "VERLIMIT", "E12": "VERLIMIT", "E13": "VERLIMIT", "E14": "VERLIMIT",
	// Ctrl/Z at a question: the terminal's echo (" Exit "); govax's
	// replay answers QUIT.
	"K05": "Ctrl/Z's echo", "K10": "Ctrl/Z's echo",
	// The privileges SHOW PROCESS lists are each system's.
	"U08": "SHOW PROCESS/PRIVILEGES",
}

// sel139cKnown are round 2's cases (vax/sel139c.log) where govax still
// answers otherwise than VMS 7.1, each with why, as sel139Known.
var sel139cKnown = map[string]string{
	// A directory file's revision count: VMS 7.1's was two more than
	// its own changes (creation, SET DIRECTORY) make it; which of its
	// entries' changes revise it isn't known (docs/DEVIATIONS.md).
	"G01": "directory revisions", "G02": "directory revisions", "G03": "directory revisions",
	"G04": "directory revisions", "G05": "directory revisions", "G06": "directory revisions",
	"G07": "directory revisions",
	// APPEND/NEW_VERSION's output: VMS 7.1 revised it once, made and
	// appended to; govax makes it by COPY and opens it again
	// (DEVIATIONS.md).
	"A02": "APPEND/NEW_VERSION's revision", "A03": "APPEND/NEW_VERSION's revision",
	// SEARCH/STATISTICS isn't done.
	"H26": "SEARCH/STATISTICS",
	// [SEL139C] held round 1's files on the VAX, so its first DELETE
	// found some.
	"Y01": "the directory's leftovers",
}

// compareSel139 holds govax's log to VMS's, case by case.
func compareSel139(t *testing.T, which, vms, govax string, knownCases map[string]string) {
	t.Helper()

	want, got := sel139Cases(vms), sel139Cases(govax)

	for id, lines := range want {
		mine, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's log lacks case %s", which, id)

			continue
		}

		same := strings.Join(mine, "\n") == strings.Join(lines, "\n")
		_, known := knownCases[id]

		// SEL139_ALL shows the known cases' differences too.
		if known && os.Getenv("SEL139_ALL") != "" {
			known = false
		}

		switch {
		case !same && !known:
			t.Errorf("%s, case %s:\n--- govax\n%s\n--- VMS 7.1\n%s", which, id, strings.Join(mine, "\n"), strings.Join(lines, "\n"))
		case same && known:
			t.Errorf("%s, case %s now answers as VMS did: take it off the known list (%s)", which, id, knownCases[id])
		}
	}
}

// sel139Answers are the answers VMS's terminal log shows typed at each
// /CONFIRM question, by case: the text after each "[N]: ", a Ctrl/Z
// (" Exit ") as QUIT.
func sel139Answers(terminal string) map[string][]string {
	answers := map[string][]string{}
	id := ""

	for line := range strings.SplitSeq(strings.ReplaceAll(terminal, "\r", ""), "\n") {
		if m := sel139Case.FindStringSubmatch(line); m != nil {
			id = m[1]

			continue
		}

		i := strings.Index(line, "[N]: ")
		if i < 0 || id == "" {
			continue
		}

		answer := line[i+len("[N]: "):]
		if strings.TrimSpace(answer) == "Exit" {
			answer = "QUIT"
		}

		answers[id] = append(answers[id], answer)
	}

	return answers
}

// sel139Terminal is the replay's terminal input: each line read is the
// next answer of the case the output last named, NO once a case's are
// used up (a question VMS didn't ask), so a case that asks more or fewer
// questions than VMS's doesn't take another case's answers. The answer is
// echoed to the output, as the terminal echoed it on VMS.
type sel139Terminal struct {
	out     *bytes.Buffer
	answers map[string][]string
	pending []byte
}

func (r *sel139Terminal) Read(p []byte) (int, error) {
	if len(r.pending) == 0 {
		id := ""
		if all := sel139CaseAnywhere.FindAllStringSubmatch(r.out.String(), -1); len(all) > 0 {
			id = all[len(all)-1][1]
		}

		answer := "NO"
		if queue := r.answers[id]; len(queue) > 0 {
			answer, r.answers[id] = queue[0], queue[1:]
		}

		r.out.WriteString(answer + "\n")
		r.pending = []byte(answer + "\n")
	}

	n := copy(p, r.pending)
	r.pending = r.pending[n:]

	return n, nil
}

// sel139CaseAnywhere finds a case's heading in the output so far.
var sel139CaseAnywhere = regexp.MustCompile(`#### CASE ([A-Z][0-9]+):`)
