package dclcmd_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmsdef"
)

// runRMS200 runs RMS200 with commands as its input, and gives its output.
func runRMS200(s *consoletest.System, commands ...string) string {
	lines := append([]string{"$ RUN RMS200"}, commands...)
	s.WriteText("[RMS200]RUNRMS.COM", append(lines, "EXIT")...)

	return s.Run("@RUNRMS")
}

// rmsRCasesStart is about when VMS 7.1's run reached the R cases
// (testdata/rms200's capture).
var rmsRCasesStart = time.Date(2026, 12, 20, 22, 50, 0, 0, time.Local)

// TestRMSTapeRCases replays testdata/rms200's R cases at govax: each
// case's DCL commands, and RMS200 run with its RMS commands, on one reel
// in MUA1: as the script used it, the output of each case held to VMS
// 7.1's in the capture (rmsCaseLines says what is left out). With
// GOVAX_RMS200_OUT set, govax's output is written there too.
func TestRMSTapeRCases(t *testing.T) {
	t.Parallel()

	record, err := termscript.ReadRecord("../../testdata/rms200/vax/rms200.capture")
	if err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)

	// The system's clock starts when VMS's run of the R cases did, so
	// that the labels' dates RMS200 shows are VMS's (the time of day is
	// masked).
	began := time.Now()
	s.Console.RTL.System.Clock = func() uint64 { return vmsdef.Time(rmsRCasesStart.Add(time.Since(began))) }

	loadReel(t, s, "MUA1", false)

	src, err := os.ReadFile("../../testdata/rms200/RMS200.MAR")
	if err != nil {
		t.Fatal(err)
	}

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[RMS200]")
	s.WriteText("[RMS200]RMS200.MAR", strings.Split(strings.TrimRight(string(src), "\n"), "\n")...)
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[RMS200]", "MACRO RMS200", "LINK RMS200")

	script, err := os.ReadFile("../../testdata/rms200/rms200.script")
	if err != nil {
		t.Fatal(err)
	}

	var (
		all      strings.Builder
		out      strings.Builder
		commands []string
		id       string
	)

	// check holds the case just run to VMS's.
	check := func() {
		if id == "" {
			return
		}

		all.WriteString("## " + id + "\n" + out.String())

		c := record.Case(id)
		if c == nil {
			t.Errorf("%s: not in the capture", id)

			return
		}

		var typed []string
		for _, p := range c.Pieces {
			typed = append(typed, strings.TrimRight(p.Keys, "\r"))
		}

		want := rmsCaseLines(string(c.Bytes()), typed)
		got := rmsCaseLines(out.String(), typed)

		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s differs from VMS's\n%s", id, lineDiff(want, got))
		}

		out.Reset()
	}

	for _, line := range strings.Split(string(script), "\n") {
		line = strings.TrimSpace(line)

		switch {
		case strings.HasPrefix(line, "CASE "):
			check()

			id = ""
			if f := strings.Fields(line); len(f) > 1 && strings.HasPrefix(f[1], "R") {
				id = f[1]
			}
		case id == "":
		case line == "RUNRMS":
			commands = nil
		case line == "ENDRMS":
			out.WriteString(runRMS200(s, commands...))
		case strings.HasPrefix(line, "RMS \""):
			commands = append(commands, unquoteScript(line[4:]))
		case strings.HasPrefix(line, "DCL \""):
			cmd := unquoteScript(line[4:])
			out.WriteString(s.Run(cmd))
		}
	}

	check()

	if path := os.Getenv("GOVAX_RMS200_OUT"); path != "" {
		if err := os.WriteFile(path, []byte(all.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

var (
	// rmsTimeOfDay is a date and time not midnight: a file's creation
	// time, which differs from run to run.
	rmsTimeOfDay = regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} (\d\d:\d\d:\d\d\.\d\d)`)

	// rmsSuccessSTV is a success's status line: its STV, on VMS, the
	// channel after $CREATE and $OPEN and what the stack held after
	// $DISPLAY, which govax doesn't imitate (it gives 0).
	rmsSuccessSTV = regexp.MustCompile(`^STS=%X(0001[0-9A-F]{3}[13579BDF]) STV=%X[0-9A-F]{8}$`)
)

// rmsCaseLines are the lines of a case's output to compare: its
// carriage returns, NULs, and the terminal's wraps at 80 columns gone
// (VMS's lines came through a terminal 80 wide), the commands typed
// and the prompts left out, the node's name and times of day made
// alike, and a success's STV made 0.
func rmsCaseLines(text string, typed []string) []string {
	isTyped := map[string]bool{}
	for _, k := range typed {
		isTyped[strings.TrimSpace(k)] = true
	}

	text = strings.ReplaceAll(text, "\x00", "")
	text = strings.ReplaceAll(text, "\r\n", "\n")

	// The terminal driver broke a line of more than 80 columns with a
	// carriage return and line feed: a piece of exactly 80 is joined to
	// the next.
	var pieces []string

	join := false

	for _, raw := range strings.Split(text, "\n") {
		// A carriage return within a line starts a piece of its own:
		// VMS's output begins with one after the echoed command.
		for i, piece := range strings.Split(raw, "\r") {
			if join && i == 0 {
				pieces[len(pieces)-1] += piece
			} else {
				pieces = append(pieces, piece)
			}

			join = len(pieces[len(pieces)-1])%80 == 0 && pieces[len(pieces)-1] != ""
		}
	}

	var lines []string

	{
		for _, line := range pieces {
			line = strings.TrimRight(line, " ")
			line = strings.TrimPrefix(line, "RMS> ")
			line = strings.TrimPrefix(line, "$ ")
			line = strings.TrimSpace(line)

			switch {
			case line == "", line == "$", line == "RMS>", isTyped[line]:
				continue
			}

			line = strings.ReplaceAll(line, "_SIMVAX$", "_GOVAX$")
			line = rmsTimeOfDay.ReplaceAllStringFunc(line, func(m string) string {
				if strings.HasSuffix(m, "00:00:00.00") {
					return m
				}

				return "TIME"
			})

			if m := rmsSuccessSTV.FindStringSubmatch(line); m != nil {
				line = "STS=%X" + m[1] + " STV=%X00000000"
			}

			lines = append(lines, line)
		}
	}

	return lines
}

// lineDiff shows where got first parts from want, with a few lines of
// each after it.
func lineDiff(want, got []string) string {
	i := 0
	for i < len(want) && i < len(got) && want[i] == got[i] {
		i++
	}

	var b strings.Builder

	fmt.Fprintf(&b, "at line %d:\n", i+1)

	for j := i; j < min(i+6, len(want)); j++ {
		fmt.Fprintf(&b, "  VMS:   %s\n", want[j])
	}

	for j := i; j < min(i+6, len(got)); j++ {
		fmt.Fprintf(&b, "  govax: %s\n", got[j])
	}

	return b.String()
}

// unquoteScript is a script's quoted string: its quotes gone, each ""
// one quote.
func unquoteScript(q string) string {
	q = strings.TrimSpace(q)
	q = strings.TrimSuffix(strings.TrimPrefix(q, "\""), "\"")

	return strings.ReplaceAll(q, "\"\"", "\"")
}
