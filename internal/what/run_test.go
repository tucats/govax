package what_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/what"
)

// The directories the system volume keeps WHAT in: SYS$SYSTEM and
// SYS$EXAMPLES, as the volume lays them out.
const (
	sysSystem   = "[SYSTEM.SYSEXE]"
	sysExamples = "[SYSTEM.SYSHLP.EXAMPLES]"
)

// whatSystem is a system with WHAT.EXE in SYS$SYSTEM, its sources in
// SYS$EXAMPLES, and WHAT added to the console's commands by SET COMMAND,
// as a manager's SYLOGIN.COM would add it; the default directory [TEST],
// empty. The host's name is BabyGrand, whatever computer the test runs
// on.
func whatSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	s.Console.RTL.System.HostName = "BabyGrand"

	s.WriteFile(sysSystem+"WHAT.EXE", what.Image(), sysvol.Binary)

	for _, file := range []string{what.SourceFile, what.CommandFile, what.HelpFile, what.ProcedureFile} {
		text, err := what.Files.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		s.WriteText(sysExamples+what.VolumeName(file), strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")...)
	}

	s.Quietly("SET COMMAND SYS$EXAMPLES:WHAT",
		"CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")

	return s
}

// The times WHAT shows, which move from run to run: the heading's date
// and time, and each line's CPU time and duration, at the ends of their
// columns.
var (
	headingTime = regexp.MustCompile(` at [ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d, `)
	lineTimes   = regexp.MustCompile(`(?m)( +)\d\d+:\d\d:\d\d\.\d\d( +)\d+ \d\d:\d\d:\d\d$`)
)

// masked is WHAT's output with its times evened out: the heading's as
// "at DD-MMM-YYYY HH:MM:SS", a line's as "HH:MM:SS.FF" and "D HH:MM:SS",
// each at the right of its column as the time was.
func masked(out string) string {
	out = headingTime.ReplaceAllString(out, " at DD-MMM-YYYY HH:MM:SS, ")

	return lineTimes.ReplaceAllStringFunc(out, func(m string) string {
		parts := lineTimes.FindStringSubmatch(m)

		cpu := parts[1] + "HH:MM:SS.FF"
		duration := "D HH:MM:SS"

		// The duration's column is 14 wide, the time in it right-aligned.
		return cpu + strings.Repeat(" ", 14-len(duration)) + duration
	})
}

// The heading's second line, the columns' names, and the console's own
// line, the process running WHAT.
const (
	columns = "PID      Term   User           Executing          CPU Time      Duration\n"
	console = "00000301 TTA0  *SYSTEM         WHAT            HH:MM:SS.FF    D HH:MM:SS\n"
)

// TestWhatAlone runs WHAT where only the console is logged in: the
// heading with the host's name and one user; the console's line, marked
// as the process running WHAT and running WHAT.EXE; each column where
// the request's sample puts it.
func TestWhatAlone(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)

	want := "WHAT on BabyGrand at DD-MMM-YYYY HH:MM:SS, showing 1 user\n" + columns + console

	for _, command := range []string{"WHAT", "WHAT/ALL", "WHAT/INTERACTIVE", "WHAT/BY_PID", "WHAT/BY_USER", "WHAT/BY_USER/BY_PID", "WHAT/BATCH/INTERACTIVE"} {
		if got := masked(s.Run(command)); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", command, got, want)
		}
	}
}

// TestWhatSubprocess: a subprocess has no terminal of its own, and WHAT
// shows its job's, the console's; one at DCL is (DCL), one running a
// program the program's name. Both are the console's user's, so the
// count stays at one user.
func TestWhatSubprocess(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)

	// SLEEPER hibernates until it is woken, which it never is.
	s.WriteText("[TEST]SLEEPER.MAR",
		"\t.ENTRY\tSTART,0",
		"\t$HIBER_S",
		"\tRET",
		"\t.END\tSTART")
	s.Quietly("MACRO SLEEPER", "LINK SLEEPER")

	s.Run("SPAWN/NOWAIT/INPUT=NL:/OUTPUT=NL: WAIT 00:10:00")
	s.Run("SPAWN/NOWAIT/INPUT=NL:/OUTPUT=NL: RUN SYS$SYSDEVICE:[TEST]SLEEPER")
	s.Quietly("WAIT 00:00:02")

	want := "WHAT on BabyGrand at DD-MMM-YYYY HH:MM:SS, showing 1 user\n" + columns + console +
		"00000302 TTA0   SYSTEM         (DCL)           HH:MM:SS.FF    D HH:MM:SS\n" +
		"00000303 TTA0   SYSTEM         SLEEPER         HH:MM:SS.FF    D HH:MM:SS\n"

	if got := masked(s.Run("WHAT")); got != want {
		t.Errorf("WHAT:\n%s\nwant:\n%s", got, want)
	}
}

// TestWhatBatchOnly: with no batch job, /BATCH selects nothing: the
// heading, counting no users, and a line that says so.
func TestWhatBatchOnly(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)

	want := "WHAT on BabyGrand at DD-MMM-YYYY HH:MM:SS, showing 0 users\nNo processes selected\n"
	if got := masked(s.Run("WHAT/BATCH")); got != want {
		t.Errorf("WHAT/BATCH:\n%s\nwant:\n%s", got, want)
	}
}

// TestWhatRefused: the commands WHAT.CLD makes DCL refuse before WHAT
// runs: /ALL with a filter (DISALLOW), a negated qualifier
// (NONNEGATABLE), and a parameter (NOPARAMETERS).
func TestWhatRefused(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)

	for command, want := range map[string]string{
		"WHAT/ALL/BATCH":       "%DCL-W-CONFLICT, illegal combination of command elements - check documentation\n \\ALL\\\n",
		"WHAT/INTERACTIVE/ALL": "%DCL-W-CONFLICT, illegal combination of command elements - check documentation\n \\ALL\\\n",
		"WHAT/NOBATCH":         "%DCL-W-NOTNEG, qualifier or keyword not negatable - remove \"NO\" or omit\n \\NOBATCH\\\n",
		"WHAT USERS":           "%DCL-W-MAXPARM, too many parameters - reenter command with fewer parameters\n \\USERS\\\n",
	} {
		if got := s.Run(command); got != want {
			t.Errorf("%s:\n%q\nwant:\n%q", command, got, want)
		}
	}
}

// TestWhatNodeName: on a system with no host name (a VMS with no TCP/IP,
// where LIB$GET_HOSTNAME answers LIB$_NOHOSNAM), the heading names the
// node, SYI$_NODENAME.
func TestWhatNodeName(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)
	s.Console.RTL.System.HostName = ""

	if got := masked(s.Run("WHAT")); !strings.HasPrefix(got, "WHAT on GOVAX at DD-MMM-YYYY HH:MM:SS, showing 1 user\n") {
		t.Errorf("WHAT:\n%s", got)
	}
}

// TestWhatInstalled: WHAT.EXE is linked /NOTRACEBACK, so INSTALL gives it
// WORLD (VMS refuses a traceback image privileges: testdata/what159's
// V.6), and the installed image runs, PLIGRTL being a known image, as
// STARTUP.COM installs it.
func TestWhatInstalled(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)
	s.Quietly("INSTALL ADD SYS$SYSTEM:WHAT.EXE/PRIVILEGED=(WORLD)")

	want := "WHAT on BabyGrand at DD-MMM-YYYY HH:MM:SS, showing 1 user\n" + columns + console
	if got := masked(s.Run("WHAT")); got != want {
		t.Errorf("WHAT, installed:\n%s\nwant:\n%s", got, want)
	}
}

// TestWhatHelp: WHAT.HLP, put in a help library as a manager would put
// it in HELPLIB, gives HELP WHAT and its subtopics.
func TestWhatHelp(t *testing.T) {
	t.Parallel()

	s := whatSystem(t)
	s.Quietly("LIBRARY/CREATE/HELP WHATHELP", "LIBRARY/HELP/INSERT WHATHELP SYS$EXAMPLES:WHAT")

	out := s.Run("HELP/NOPROMPT/LIBRARY=SYS$SYSDEVICE:[TEST]WHATHELP WHAT /BY_USER")
	if !strings.Contains(out, "Shows the processes in order of user name") {
		t.Errorf("HELP WHAT /BY_USER:\n%s", out)
	}

	out = s.Run("HELP/NOPROMPT/LIBRARY=SYS$SYSDEVICE:[TEST]WHATHELP WHAT")
	for _, want := range []string{"Shows what each user on the system is running", "Additional information available:", "Description", "Qualifiers", "Examples"} {
		if !strings.Contains(out, want) {
			t.Errorf("HELP WHAT has no %q:\n%s", want, out)
		}
	}
}
