package corevms

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestNextShutdownWarning: the warnings' schedule, halving the minutes
// left, a minute apart at the least: the probe's 12 and 6, and 2, 1, 0
// (testdata/fit184's H02 and H03).
func TestNextShutdownWarning(t *testing.T) {
	for _, c := range []struct {
		from int
		want []int
	}{
		{12, []int{12, 6, 3, 2, 1, 0}},
		{2, []int{2, 1, 0}},
		{0, []int{0}},
		{7, []int{7, 4, 2, 1, 0}},
		{15, []int{15, 8, 4, 2, 1, 0}},
	} {
		var got []int
		for left := c.from; left >= 0; left = NextShutdownWarning(left) {
			got = append(got, left)
		}

		if !slices.Equal(got, c.want) {
			t.Errorf("from %d: %v, want %v", c.from, got, c.want)
		}
	}
}

// TestShutdownWarningCaptures holds ShutdownWarningText to every
// SHUTDOWN NODE warning VMS 7.1 wrote in the probes' captures: the
// minutes, singular at 1; "back up" and /REBOOT_TIME's text, "later"
// with none; "Please log off node NODE." from 6 minutes; the reason on
// its own line; the two bells after it. A line the terminal wrapped at
// 80 columns is joined again.
func TestShutdownWarningCaptures(t *testing.T) {
	captures, err := filepath.Glob("../../testdata/*/vax/*.capture")
	if err != nil {
		t.Fatal(err)
	}

	header := regexp.MustCompile(`^\| <BEL>SHUTDOWN message on (\w+) from user \w+ at (\w+) Batch   \d\d:\d\d:\d\d<BEL>$`)
	sentence := regexp.MustCompile(`^(\w+) will shut down in (\d+) minutes?; back up (.*?)\.(?:  Please log off node \w+\.)?\n`)
	seen := 0

	for _, name := range captures {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		lines := strings.Split(string(data), "\n")

		for i, line := range lines {
			m := header.FindStringSubmatch(line)
			if m == nil {
				continue
			}

			if m[1] != m[2] {
				t.Errorf("%s:%d: the header's node %s and terminal %s Batch differ", filepath.Base(name), i+1, m[1], m[2])
			}

			// The text: the lines after the header, up to the one that
			// ends with the two bells.
			var text strings.Builder

			for _, next := range lines[i+1:] {
				body := strings.TrimPrefix(next, "| ")
				text.WriteString(body)

				if strings.HasSuffix(body, "<BEL><BEL>") {
					break
				}

				if len(body) != 80 {
					text.WriteString("\n")
				}
			}

			got := text.String()

			s := sentence.FindStringSubmatch(got)
			if s == nil {
				t.Errorf("%s:%d: no warning's sentence in %q", filepath.Base(name), i+1, got)

				continue
			}

			minutes, _ := strconv.Atoi(s[2])

			reboot := s[3]
			if reboot == "later" {
				reboot = ""
			}

			reason := strings.TrimSuffix(got[len(s[0]):], "<BEL><BEL>")
			want := strings.ReplaceAll(ShutdownWarningText(s[1], minutes, reboot, reason), "\a", "<BEL>") + "<BEL><BEL>"

			if got != want {
				t.Errorf("%s:%d:\n got %q\nwant %q", filepath.Base(name), i+1, got, want)
			}

			seen++
		}
	}

	// fit184's six, conn177's, web180's, exit175's, xch178's, and
	// script176's.
	if seen < 11 {
		t.Errorf("%d warnings in the captures, want at least 11", seen)
	}
}

// TestShutdownWarningText: the forms no capture has: no reason.
func TestShutdownWarningText(t *testing.T) {
	for _, c := range []struct {
		minutes      int
		reboot, want string
	}{
		{30, "", "NODE will shut down in 30 minutes; back up later."},
		{6, "", "NODE will shut down in 6 minutes; back up later.  Please log off node NODE."},
		{1, "soon", "NODE will shut down in 1 minute; back up soon.  Please log off node NODE."},
	} {
		if got := ShutdownWarningText("NODE", c.minutes, c.reboot, ""); got != c.want {
			t.Errorf("%d minutes: %q, want %q", c.minutes, got, c.want)
		}
	}
}
