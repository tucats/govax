package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/browsertest"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// fit184's cases replayed at govax through the browser
// (docs/planning/PHASE-184 - web terminal milestone.md, subtask 7): the
// probe's own script (testdata/fit184), its logins VMS's dialog at the
// web terminal in a real browser, the passwords typed by the script or,
// for SYSTEM's, by the run. Each case's facts, the lines that say what
// VMS did (the failure counts, the banner's line, the messages, the
// statuses), are held to VMS's capture of the case.
//
// The probe ran at VMS's console, OPA0:; govax's logins here come from
// the browser's address, so the script is run as the probe's with three
// changes (fit184Adapt): the break-in sources it deletes are the
// address's (127.0.0.1::F184 and 127.0.0.1::, govax's NETWORK records,
// for _OPA0:F184 and _OPA0:), its keys typed without SET KEYDELAY's
// pause (which only the simh VAX's console needed), and LGI_BRK_LIM is
// 6 (fit184Limit). H02 and H03 aren't run: they take a quarter of an
// hour of real minutes, and end at simh's console; multitest's
// TestShutdownNode and TestShutdownNodeCancel hold their rules.

// fit184Queues gives the system a queue manager and SYS$BATCH, stopped,
// as the simh VAX's was: F02 starts it for its job and stops it again.
func fit184Queues(t *testing.T) func(*multitest.System) {
	return func(s *multitest.System) {
		queues := filepath.Join(t.TempDir(), "qman.json")
		s.C.QueueFile = queues
		s.C.RTL.System.SetQueueFile(queues)

		for _, cmd := range []string{"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH SYS$BATCH"} {
			if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
				t.Fatalf("%s: %s", cmd, out)
			}
		}
	}
}

// fit184Cases are the cases replayed.
const fit184Cases = "S00,F01,F02,F03,F04,F05,I01,I02,I03,H01"

// fit184Limit is the replay's LGI_BRK_LIM. At 5, VMS's, I01's six
// usernames with no account make the browser's address an intruder, and
// govax then refuses every login from it, H184's next among them: a
// network source's evasion, by design, where VMS's console, a terminal
// source, went on taking logins. At 6 the address stays a suspect.
const fit184Limit = 6

// fit184Adapt is the probe's text as the replay runs it (see above).
func fit184Adapt(text string) string {
	text = strings.ReplaceAll(text, "_OPA0:F184", "127.0.0.1::F184")
	text = strings.ReplaceAll(text, "_OPA0:", "127.0.0.1::")

	return strings.ReplaceAll(text, "SET KEYDELAY 50", "SET KEYDELAY 0")
}

// fit184Fact finds a capture line's facts.
var fit184Fact = regexp.MustCompile(`\d+ failures? since last successful login|LOGIN_FAILURES=\d+|` +
	`Login Fails: +\d+|User authorization failure|%SHOW-[A-Z]-[A-Z]+|%SECSRV-[A-Z]-[A-Z]+|` +
	`-?%?SYSTEM-[A-Z]-NO[A-Z]+|%SYSMAN-[A-Z]-[A-Z]+|\$STATUS == "[^"]*"|` +
	`\b(INTRUDER|SUSPECT) +\d+\b`)

// fit184Facts are each case's facts in a capture, in order, by case id.
func fit184Facts(capture string) map[string][]string {
	facts := map[string][]string{}
	id := ""

	for _, line := range strings.Split(capture, "\n") {
		if m := regexp.MustCompile(`^# [\d.]+ CASE ([A-Z]\d\d) `).FindStringSubmatch(line); m != nil {
			id = m[1]

			continue
		}

		if id == "" || !strings.HasPrefix(line, "| ") && !strings.HasPrefix(line, ": ") {
			continue
		}

		for _, f := range fit184Fact.FindAllString(line, -1) {
			facts[id] = append(facts[id], strings.Join(strings.Fields(f), " "))
		}
	}

	return facts
}

// fit184Theirs are the cases whose facts differ from VMS's, with why.
var fit184Theirs = map[string]string{
	"I01": "LGI_BRK_LIM is 6 here (fit184Limit): NOBODY184's six failures leave the address a SUSPECT, " +
		"so /TYPE=INTRUDER finds none and /OLD shows the same",
	"I03": "LGI_BRK_LIM is 6 here (fit184Limit): I01's address is a SUSPECT, not an INTRUDER",
}

func TestBrowserFit184(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := t.TempDir()

	for _, name := range []string{"fit184.script", "FIT184.COM"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fit184", name))
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, name), []byte(fit184Adapt(string(data))), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	bs := newBrowserSession(t, multitest.Options{
		SystemVolume: true,
		Settings:     map[string]string{"vax.sysgen.lgi_brk_lim": strconv.Itoa(fit184Limit)},
	}, 80, 24, fit184Queues(t))

	path := filepath.Join(dir, "fit184.script")

	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	r := bs.runSelected(t, path, string(src), termscript.Selection{Cases: fit184Cases})
	if !r.OK() {
		t.Errorf("the replay failed: %v", r.Failures)
	}

	if dump := os.Getenv("GOVAX_FIT184_DUMP"); dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "browser.capture"), []byte(r.Capture), 0o644)
	}

	vax := map[string][]string{}

	for _, capture := range []string{"fit184.capture", "fit184b.capture"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fit184", "vax", capture))
		if err != nil {
			t.Fatal(err)
		}

		// The second run's F02 is the one whose batch job ran.
		for id, facts := range fit184Facts(string(data)) {
			if _, seen := vax[id]; !seen || capture == "fit184b.capture" && id == "F02" {
				vax[id] = facts
			}
		}
	}

	got := fit184Facts(r.Capture)

	for _, id := range strings.Split(fit184Cases, ",") {
		same := slices.Equal(got[id], vax[id])

		switch why, theirs := fit184Theirs[id]; {
		case same && theirs:
			t.Errorf("%s now matches VMS: take it out of fit184Theirs", id)
		case !same && theirs:
			t.Logf("%s differs, as expected (%s):\n  govax %q\n  VMS   %q", id, why, got[id], vax[id])
		case !same:
			t.Errorf("%s's facts differ:\n  govax %q\n  VMS   %q", id, got[id], vax[id])
		}
	}

	browsertest.NoErrors(t, bs.b)
}
