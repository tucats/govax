package multitest_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestSvc211Oracle holds the system services, RMS, LIBRTL, and DCL to
// testdata/svc211, VMS 7.1's answers to what DEVIATIONS.md left
// unconfirmed about them (docs/planning/PHASE-211 - deviations round.md,
// subtask 14): the times that $ASCTIM and $BINTIM convert, a mailbox
// request that is canceled, a temporary global section after its last
// mapping, a FAB that asks for no access, LIB$GET_INPUT at the end of
// its file, exit handlers that cancel one another, what DCL makes of an
// image's exit status, $FORCEX, and a CHMS that a program executes. It
// runs the probe itself at govax, as `govax probe` runs it through the
// govax connection: SV211 assembled and linked there, and each case's
// image run.
//
// Each case's commands and their output must match VMS's capture,
// vax/svc211.capture, line for line, once svc211Normalize has taken out
// what belongs to each system: the time of day. The cases in
// svc211Differences are the ones expected to differ, each with its
// reason; the test fails when one of them matches, so the list can't go
// stale.
func TestSvc211Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	vms, err := termscript.ReadRecord(filepath.Join(svc211Dir, "vax", "svc211.capture"))
	if err != nil {
		t.Fatal(err)
	}

	want := exit175Steps(t, vms)

	// The rule that the T3 case's lines are read by is checked against
	// VMS's own capture first: a rule VMS's lines don't follow is the
	// test's mistake, not govax's.
	if problems := svc211Times(want["T3"], svc211Gone(want["T3"])); len(problems) != 0 {
		t.Fatalf("VMS's T3 doesn't follow svc211Fields: %s", strings.Join(problems, "; "))
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	res, _ := s.RunProbe(filepath.Join(svc211Dir, "svc211.probe"), t.TempDir())
	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := exit175Steps(t, rec)
	differed := map[string]bool{}

	for _, c := range vms.Cases {
		id := c.ID
		if id == "S00" || id == "Z99" {
			continue // the system's name and version, the files' sizes, the time
		}

		g, w := got[id], want[id]

		if !slices.EqualFunc(g, w, func(a, b exit175Step) bool { return a.command == b.command }) {
			t.Errorf("%s: the commands are %q, want %q", id, exit175Commands(g), exit175Commands(w))

			continue
		}

		// T3's strings that name no day that today's date can give
		// (svc211NoSuchDay).
		var gone map[string]bool

		if id == "T3" {
			gone = svc211Gone(g)

			for _, problem := range svc211Times(g, gone) {
				t.Errorf("T3: %s", problem)
			}
		}

		for i := range w {
			if w[i].command == "SHOW TIME" {
				continue
			}

			gl, wl := svc211Normalize(id, g[i].out, gone), svc211Normalize(id, w[i].out, gone)
			if slices.Equal(gl, wl) {
				continue
			}

			differed[id] = true

			if _, known := svc211Differences[id]; !known {
				t.Errorf("%s, %s: %s\ngot:\n%s\nwant:\n%s", id, w[i].command, exit175Difference(gl, wl),
					strings.Join(gl, "\n"), strings.Join(wl, "\n"))
			}
		}
	}

	for id, why := range svc211Differences {
		if !differed[id] {
			t.Errorf("%s matches VMS now; take it off the differences (%s)", id, why)
		}
	}
}

// svc211Dir is the services probe's directory.
var svc211Dir = filepath.Join("..", "..", "testdata", "svc211")

// svc211Differences are the cases whose output differs from VMS's, and
// why.
var svc211Differences = map[string]string{
	"X08000004": "VMS's $GETMSG gives %X08000004, message 0 of a facility that it doesn't know, SS$_NORMAL's name and text " +
		"(%NONAME-F-NORMAL), though %X00000004 is NOMSG; one value doesn't show the rule, and govax says NOMSG",
}

// Patterns of svc211Normalize and svc211Times.
var (
	// svc211OpenSTV is the FAB's STV on the line that shows an $OPEN or
	// a $CREATE.
	svc211OpenSTV = regexp.MustCompile(`^((?:OPEN|CREATE) status 00010001 STV )[0-9A-F]{8}`)

	// svc211Bintim is a line that shows a $BINTIM: its status, the
	// string, and the quadword.
	svc211Bintim = regexp.MustCompile(`^BINTIM status ([0-9A-F]{8}) of (.*) = ([0-9A-F]{8} [0-9A-F]{8})$`)

	// svc211Asctim is a line that shows the $ASCTIM of that quadword.
	svc211Asctim = regexp.MustCompile(`^ASCTIM status ([0-9A-F]{8}) text (.*)$`)

	// svc211Time is SHOW TIME's line and an absolute time's text: the
	// day, the month, the year, the hour, the minute, and the rest.
	svc211Time = regexp.MustCompile(`^ ?(\d?\d)-([A-Z]{3})-(\d{4}) (\d\d):(\d\d):(\d\d)(?:\.(\d\d))?$`)
)

// svc211Normalize rewrites a step's lines so that VMS's and govax's can
// be compared:
//
//   - The FAB's STV after an $OPEN or a $CREATE that succeeded is
//     written "<channel>". VMS's RMS leaves the number of the channel
//     that it assigned there; govax's RMS assigns no channel for a file
//     that it opens itself, and leaves 0 (rms's indexedopen_test.go
//     says the same of an indexed file).
//   - In T3, the quadword of a $BINTIM whose string left fields out,
//     and the text of the $ASCTIM that follows, hold the time of the
//     run. svc211Times checks them against each system's own clock, and
//     here they are written "<now>".
//   - In T3, the lines of a string in gone are left out: on the day of
//     the run the string names a day that no month has
//     (svc211NoSuchDay), so govax's answer and the answer in VMS's
//     capture, which was made on another day, can't be compared.
func svc211Normalize(id string, lines []string, gone map[string]bool) []string {
	out := make([]string, 0, len(lines))

	// T3 begins with the $ASCTIM of the time now.
	fromNow := id == "T3"

	// left is true from the $BINTIM of a string in gone to the next
	// $BINTIM: its line and its $ASCTIM's are left out.
	left := false

	for _, line := range lines {
		line = svc211OpenSTV.ReplaceAllString(line, "${1}<channel>")

		if id == "T3" {
			if m := svc211Bintim.FindStringSubmatch(line); m != nil {
				_, fromNow = svc211Fields[m[2]]
				if fromNow && m[1] == "00000001" {
					line = fmt.Sprintf("BINTIM status %s of %s = <now>", m[1], m[2])
				}

				left = gone[m[2]]
			} else if m := svc211Asctim.FindStringSubmatch(line); m != nil && fromNow {
				line = fmt.Sprintf("ASCTIM status %s text <now>", m[1])
			}

			if left {
				continue
			}
		}

		out = append(out, line)
	}

	return out
}

// svc211Fields are T3's strings that leave fields of an absolute time
// out, each with the time that $BINTIM makes of it as VMS 7.1 answered:
// a field that the string names is written as it comes out, and one
// that it leaves out is a letter, which stands for the clock's own value
// at the call (D the day, M the month, Y the year, h the hour, m the
// minute) or, for the seconds and the hundredths, which move on while
// the probe runs, for any value (s).
//
// What VMS showed: a date field left out is today's; a time left out
// altogether is the time now; and a time with fields left out takes each
// of those from the time now as well, hundredths included ("17-NOV-1988
// ::30" is the hour and the minute now, 30 seconds, and the hundredths
// now).
var svc211Fields = map[string]string{
	"--1989 0:0:0.0":    "D-M-1989 00:00:00.00",
	"-JAN-1989 0:0:0.0": "D-JAN-1989 00:00:00.00",
	"15-- 0:0:0.0":      "15-M-Y 00:00:00.00",
	"-FEB- 0:0:0.0":     "D-FEB-Y 00:00:00.00",
	"-- 12:00":          "D-M-Y 12:00:s.s",
	"17-NOV-1988 :30":   "17-NOV-1988 h:30:s.s",
	"17-NOV-1988 ::30":  "17-NOV-1988 h:m:30.s",
	"17-NOV-1988":       "17-NOV-1988 h:m:s.s",
}

// svc211Times checks T3's steps against svc211Fields: each string there
// must convert with SS$_NORMAL, and the text of the time it made must
// have the string's own fields and, in the others, the time that SHOW
// TIME showed when the case began. The hour and the minute may have
// moved on by a minute since then. It returns what it found wrong.
//
// A string in gone names, on the day of the run, a day that no month
// has, and must be refused with SS$_IVTIME instead.
func svc211Times(steps []exit175Step, gone map[string]bool) []string {
	var (
		problems []string
		now      []string
		template string
		seen     = map[string]bool{}
	)

	for _, step := range steps {
		if step.command == "SHOW TIME" && len(step.out) == 1 {
			now = svc211Time.FindStringSubmatch(strings.TrimSpace(step.out[0]))

			continue
		}

		for _, line := range step.out {
			if m := svc211Bintim.FindStringSubmatch(line); m != nil {
				template = svc211Fields[m[2]]
				if template != "" && gone[m[2]] {
					if m[1] != "00000184" {
						problems = append(problems, fmt.Sprintf(
							"$BINTIM of %q is status %s, want 00000184: today's date gives it a day that no month has", m[2], m[1]))
					}

					seen[m[2]] = true
					template = ""
				}

				if template != "" && m[1] != "00000001" {
					problems = append(problems, fmt.Sprintf("$BINTIM of %q is status %s, want 00000001", m[2], m[1]))
					template = ""
				}

				if template != "" {
					seen[m[2]] = true
				}

				continue
			}

			m := svc211Asctim.FindStringSubmatch(line)
			if m == nil || template == "" {
				continue
			}

			if now == nil {
				return append(problems, "no SHOW TIME before the conversions")
			}

			if problem := svc211TimeMatches(template, m[2], now); problem != "" {
				problems = append(problems, problem)
			}

			template = ""
		}
	}

	for text := range svc211Fields {
		if !seen[text] {
			problems = append(problems, fmt.Sprintf("no $BINTIM of %q that succeeded", text))
		}
	}

	slices.Sort(problems)

	return problems
}

// svc211Gone returns T3's strings (svc211Fields) that name no day on the
// day of the run, by the time that the case's SHOW TIME showed.
func svc211Gone(steps []exit175Step) map[string]bool {
	gone := map[string]bool{}

	for _, step := range steps {
		if step.command != "SHOW TIME" || len(step.out) != 1 {
			continue
		}

		now := svc211Time.FindStringSubmatch(strings.TrimSpace(step.out[0]))
		if now == nil {
			continue
		}

		for text, template := range svc211Fields {
			if svc211NoSuchDay(template, now) {
				gone[text] = true
			}
		}
	}

	return gone
}

// svc211NoSuchDay reports whether template (svc211Fields), with the
// clock's date, now (svc211Time's fields), in the fields that it leaves
// out, names a day that its month doesn't have: "-FEB-" on the 29th,
// 30th, or 31st of a month of a year that isn't a leap year, and
// "--1989" on the 29th of February.
//
// $BINTIM refuses such a string with SS$_IVTIME. VMS 7.1 showed that for
// a string that names every field ("31-APR-1989", "29-FEB-1989");
// VMS's capture was made on the 28th of a month, when no field left
// out made such a day, so this form is govax's answer alone, by the
// same rule.
func svc211NoSuchDay(template string, now []string) bool {
	date, _, _ := strings.Cut(template, " ")

	fields := strings.Split(date, "-")
	if len(fields) != 3 {
		return false
	}

	for i, letter := range []string{"D", "M", "Y"} {
		if fields[i] == letter {
			fields[i] = now[i+1]
		}
	}

	// time.Parse refuses a day that the month doesn't have.
	_, err := time.Parse("2-Jan-2006", fields[0]+"-"+fields[1][:1]+strings.ToLower(fields[1][1:])+"-"+fields[2])

	return err != nil
}

// svc211TimeMatches compares text, an absolute time as $ASCTIM wrote it,
// with template (svc211Fields) and the clock's time, now (svc211Time's
// fields). It returns what differs, or "".
func svc211TimeMatches(template, text string, now []string) string {
	got := svc211Time.FindStringSubmatch(strings.TrimSpace(text))
	if got == nil {
		return fmt.Sprintf("%q isn't an absolute time", text)
	}

	// The template's fields in svc211Time's order: day, month, year,
	// hour, minute, second, hundredths.
	fields := strings.FieldsFunc(template, func(r rune) bool { return strings.ContainsRune("-: .", r) })
	names := []string{"day", "month", "year", "hour", "minute", "second", "hundredths"}

	for i, want := range fields {
		have := got[i+1]

		switch want {
		case "s":
			continue
		case "D", "M", "Y", "h":
			want = now[i+1]
		case "m":
			// The minute may have turned since SHOW TIME.
			if have != now[i+1] && !svc211NextMinute(now[i+1], have) {
				return fmt.Sprintf("%q: the minute is %s, want the clock's, %s", text, have, now[i+1])
			}

			continue
		}

		if strings.TrimLeft(have, "0 ") != strings.TrimLeft(want, "0 ") {
			return fmt.Sprintf("%q: the %s is %s, want %s (%s)", text, names[i], have, want, template)
		}
	}

	return ""
}

// svc211NextMinute reports whether minute b follows minute a.
func svc211NextMinute(a, b string) bool {
	var x, y int

	_, _ = fmt.Sscanf(a, "%d", &x)
	_, _ = fmt.Sscanf(b, "%d", &y)

	return (x+1)%60 == y
}
