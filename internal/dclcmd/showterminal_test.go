package dclcmd

import (
	"os"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
)

// probeDisplay is the SHOW TERMINAL display that follows the command
// sent in raw, a probe's log (its "#### SEND 'command\r'" line): the
// lines after the echoed command up to the next prompt, with the
// carriage returns gone and the speed govax shows for the simh VAX's 300.
func probeDisplay(t *testing.T, raw, command string) []string {
	t.Helper()

	data, err := os.ReadFile(raw)
	if err != nil {
		t.Fatal(err)
	}

	text := strings.ReplaceAll(string(data), "\r", "")

	_, after, found := strings.Cut(text, "#### SEND '"+command+"\\r'\n"+command+"\n")
	if !found {
		t.Fatalf("%s has no %s", raw, command)
	}

	var lines []string

	for line := range strings.SplitSeq(after, "\n") {
		if strings.Contains(line, "$ ") && !strings.HasPrefix(line, "   ") || strings.HasPrefix(line, "####") {
			break
		}

		line = strings.ReplaceAll(line, "    300     ", "   9600     ")
		line = strings.ReplaceAll(line, "Speed:    300", "Speed:   9600")
		lines = append(lines, line)
	}

	return lines
}

// TestTerminalReportOracle: SHOW TERMINAL's display of a set of
// characteristics is VMS 7.1's, character for character, for the
// displays the probes made (testdata/opr150's T01, T02, T04, tt143's
// H02), from the characteristics each terminal had: an idle unit's record
// (corevms's interactive.go), the simh console's VT100 and its permanent
// LA36. The speeds are govax's (TerminalShowOptions).
func TestTerminalReportOracle(t *testing.T) {
	t.Parallel()

	const (
		ttsync, lower, mechtab, wrap, scope = 0x20, 0x80, 0x100, 0x200, 0x1000
		autobaud, editing                   = 0x2, 0x1000
		ansicrt, avo, deccrt                = 0x1000000, 0x8000000, 0x20000000
		page24                              = 24 << 24
	)

	vt100 := corevms.TerminalSettings{
		Type: 0x60, Width: 80, Page: 24,
		Characteristics: ttsync | lower | mechtab | wrap | scope,
		Extended:        editing | ansicrt | avo | deccrt,
	}

	cases := []struct {
		raw, command string
		name         string
		s            corevms.TerminalSettings
		process      string
		brief        bool
	}{
		{"../../testdata/opr150/vax/opr150.raw", "SHOW TERMINAL/BRIEF", "_OPA0:", vt100, "SYSTEM", true},
		{"../../testdata/opr150/vax/opr150.raw", "SHOW TERMINAL TTA1:", "_TTA1:", corevms.TerminalSettings{
			Width: 80, Page: 24, Characteristics: (0x180012A0 &^ page24), Extended: autobaud | editing,
		}, "", false},
		{"../../testdata/opr150/vax/opr150.raw", "SHOW TERMINAL/PERMANENT", "_OPA0:", corevms.TerminalSettings{
			Type: 0x20, Width: 132, Page: 24, Characteristics: ttsync | lower | wrap, Extended: editing,
		}, "SYSTEM", false},
		{"../../testdata/tt143/vax/tt143.raw", "SHOW TERMINAL", "_OPA0:", vt100, "SYSTEM", false},
	}

	for _, c := range cases {
		want := probeDisplay(t, c.raw, c.command)
		got := terminalReport(c.name, c.s, c.process, c.process, false, c.brief)

		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n got %s\nwant %s", c.command, strings.Join(got, "\n     "), strings.Join(want, "\n     "))
		}
	}
}

// TestTerminalReportOwners: an owner not named for its user is followed
// by the user's name, and another user's terminal shows no speeds or
// size (the DCL Dictionary's examples).
func TestTerminalReportOwners(t *testing.T) {
	t.Parallel()

	s := corevms.TerminalSettings{Type: 0x60, Width: 80, Page: 24}

	got := terminalReport("_TTA2:", s, "_TTA2:", "ALICE", true, false)
	if got[1] != "Username: ALICE" {
		t.Errorf("a process named for its terminal: %q", got[:2])
	}

	for _, line := range got {
		if strings.Contains(line, "Input:") || strings.Contains(line, "Page:") {
			t.Errorf("another user's terminal shows %q", line)
		}
	}

	brief := terminalReport("_TTA2:", s, "ALICE", "ALICE", true, true)
	if len(brief) != 7 || brief[2] != "Terminal Characteristics:" || strings.Contains(strings.Join(brief, "\n"), "Speed:") {
		t.Errorf("/BRIEF of another user's terminal: %q", brief)
	}
}

// TestTerminalTypeName: SHOW TERMINAL's names for terminal types.
func TestTerminalTypeName(t *testing.T) {
	t.Parallel()

	for code, want := range map[uint8]string{
		0: "Unknown", 0x20: "LA36", 0x40: "VT52", 0x60: "VT100", 0x6E: "VT200_Series", 0x70: "VT300_Series", 0xFE: "Unknown",
	} {
		if got := terminalTypeName(code); got != want {
			t.Errorf("type %#x: %q, want %q", code, got, want)
		}
	}
}
