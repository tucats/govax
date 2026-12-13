package dclshell_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// run174Ticks reads TICK's file name.TXT from the system's [RUN174]: the
// times of its calls, in order, and its exit handler's line, if any.
func run174Ticks(t *testing.T, text, name string) ([]time.Duration, string) {
	t.Helper()

	var (
		calls []time.Duration
		exit  string
	)

	call := regexp.MustCompile(`^TICK ` + name + ` call (\d+) at (\d\d):(\d\d):(\d\d)\.(\d\d)$`)

	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if m := call.FindStringSubmatch(line); m != nil {
			d, err := time.ParseDuration(m[2] + "h" + m[3] + "m" + m[4] + "." + m[5] + "s")
			if err != nil {
				t.Fatal(err)
			}

			if want := len(calls) + 1; m[1] != strconv.Itoa(want) {
				t.Errorf("%s: call %s, want %d (the count kept in the image)", name, m[1], want)
			}

			calls = append(calls, d)

			continue
		}

		if strings.HasPrefix(line, "TICK "+name+" exit handler ") {
			exit = line

			continue
		}

		t.Errorf("%s: %q", name, line)
	}

	return calls, exit
}

// TestRun174Scheduling: RUN (Process)'s /DELAY, /SCHEDULE, and /INTERVAL
// (docs/planning/PHASE-174 - RUN process.md, subtask 7), the
// hibernate-and-recall loop, and CANCEL, as VMS 7.1 showed them
// (testdata/run174's H01-H08, TICK's files): /DELAY alone one call, then
// hibernation; /INTERVAL a call at once and one each interval, the count
// going on in the image's memory; an error status, or $EXIT, from the
// third call the process's end, its exit handler run with the status; a
// subprocess's /DELAY and /INTERVAL together; /SCHEDULE of now one call;
// /INTERVAL=0 one call; CANCEL the calls' end, the process left
// hibernating, silent, $STATUS 1; CANCEL of a name not there NONEXPR.
func TestRun174Scheduling(t *testing.T) {
	t.Parallel()

	s := run174System(t)
	s.Quietly("SET DEFAULT DUA0:[RUN174]", `NOW = F$CVTIME(,"ABSOLUTE")`)

	for _, c := range []string{
		"RUN/DETACHED/DELAY=0:00:01/PROCESS_NAME=A01 TICK",
		"RUN/DETACHED/INTERVAL=0:00:01/PROCESS_NAME=I02 TICK",
		"RUN/DETACHED/INTERVAL=0:00:01/PROCESS_NAME=E03/OUTPUT=E03.LOG/ERROR=E03.ERR TICK",
		"RUN/DETACHED/INTERVAL=0:00:01/PROCESS_NAME=X04 TICK",
		`RUN/SCHEDULE="''NOW'"/PROCESS_NAME=S05A TICK`,
		"RUN/DELAY=0:00:01/INTERVAL=0:00:01/PROCESS_NAME=I06 TICK",
		"RUN/DETACHED/INTERVAL=0/PROCESS_NAME=H08B TICK",
	} {
		if out := s.Run(c); !strings.HasPrefix(out, "%RUN-S-PROC_ID, identification of created process is ") {
			t.Errorf("%s:\n%s", c, out)
		}
	}

	s.Run("WAIT 0:00:05")

	for _, c := range []struct{ command, want string }{
		{"CANCEL I02", ""},
		{"CANCEL I06", ""},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X00000001\"\n"},
		{"CANCEL NOSUCH", "%SYSTEM-W-NONEXPR, nonexistent process\n"},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X000008E8\"\n"},
		{"CANCEL GOVAX::I02", "%SYSTEM-W-NONEXPR, nonexistent process\n"},
		{"CANCEL", ""},
	} {
		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s: %q, want %q", c.command, got, c.want)
		}
	}

	counts := map[string]int{}
	for _, name := range []string{"I02", "I06"} {
		calls, _ := run174Ticks(t, s.Run("TYPE "+name+".TXT"), name)
		counts[name] = len(calls)
	}

	// After CANCEL, no more calls come.
	s.Run("WAIT 0:00:03")

	for _, c := range []struct {
		name     string
		min, max int
		exit     string
		alive    bool
	}{
		{"A01", 1, 1, "", true},
		{"I02", 3, counts["I02"], "", true},
		{"E03", 3, 3, "TICK E03 exit handler status 0000002C count 3", false},
		{"X04", 3, 3, "TICK X04 exit handler status 00000001 count 3", false},
		{"S05A", 1, 1, "", true},
		{"I06", 2, counts["I06"], "", true},
		{"H08B", 1, 1, "", true},
	} {
		calls, exit := run174Ticks(t, s.Run("TYPE "+c.name+".TXT"), c.name)
		if len(calls) < c.min || len(calls) > c.max || exit != c.exit {
			t.Errorf("%s: %d calls (want %d to %d), exit %q (want %q)", c.name, len(calls), c.min, c.max, exit, c.exit)
		}

		// The calls an interval apart (VMS's exactly; govax's first one
		// may come a tick or two after the wakeup it answers).
		for i := 1; i < len(calls); i++ {
			if gap := calls[i] - calls[i-1]; gap < 900*time.Millisecond || gap > 1100*time.Millisecond {
				t.Errorf("%s: call %d %v after call %d", c.name, i+1, gap, i)
			}
		}

		show := s.Run("SHOW SYSTEM")
		alive := regexp.MustCompile(`(?m)^[0-9A-F]{8} ` + c.name + ` +HIB `).MatchString(show)

		if alive != c.alive {
			t.Errorf("%s: hibernating %v, want %v:\n%s", c.name, alive, c.alive, show)
		}
	}

	// E03's failure status wrote nothing anywhere (VMS: no E03.LOG, no
	// E03.ERR).
	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING E03.LOG,E03.ERR"); !strings.Contains(got, "NOFILES") {
		t.Errorf("E03's streams: %q", got)
	}
}
