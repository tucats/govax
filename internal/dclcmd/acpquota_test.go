package dclcmd_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
)

// TestQuotaProbeRound2 replays the Phase 164 probe's second round
// (testdata/dq164/vax/dq164e.raw) on govax. VMS 7.1 mounted a volume
// govax had given a quota file (damage.BuildQuotaProbeVolume), and this
// test makes the same volume and runs the same commands, holding govax's
// output to VMS's, line for line:
//
//   - Q1A: SHOW QUOTA for each owner, SYSMAN's DISKQUOTA SHOW, and a
//     silent ANALYZE/DISK_STRUCTURE: VMS read govax's file as its own;
//   - Q1B: SYSMAN's REBUILD changing nothing, then SHOW and ANALYZE;
//   - P2A: ACPQ164.MAR assembled, linked, and run: IO$_ACPCONTROL's
//     quota functions from a VAX program, each request's IOSB, FIB$L_WCC,
//     and the entry returned;
//   - P2B: what the program left: quotas off (its ENA failed), and
//     ANALYZE's INCQUOTA for the entry it gave a usage.
//
// DUMP and DIRECTORY, whose output carries the run's dates, aren't
// replayed, nor the $STATUS after them.
func TestQuotaProbeRound2(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile(consoletest.RepoPath(t, "testdata", "dq164", "acpq164.mar"))
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "dq164-r2.dsk")
	records := bytes.Split(bytes.TrimRight(source, "\n"), []byte("\n"))

	if err := damage.BuildQuotaProbeVolume(path, records, t.Logf); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)
	if got := s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA1:`, path)); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT:\n%s", got)
	}

	node := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETSYI("NODENAME")`))
	log := readProbeLog(t, consoletest.RepoPath(t, "testdata", "dq164", "vax", "dq164e.raw"))

	// The program's report is the round's heart: make sure the log was
	// read as it should be, so the test can't pass by comparing nothing.
	report := 0

	for _, c := range log["P2A"] {
		if c.command == `RUN DUA1:[SRC]ACPQ164` {
			report = strings.Count(c.output, "\n")
		}
	}

	if report < 50 {
		t.Fatalf("the log's P2A has %d lines of ACPQ164's report", report)
	}

	for _, section := range []string{"Q1A", "Q1B", "P2A", "P2B"} {
		commands := log[section]
		if len(commands) == 0 {
			t.Fatalf("the log has no case %s", section)
		}

		replaySection(t, s, section, commands, func(text string) string {
			return probeText(text, node)
		})
	}
}

// replaySection runs a section's commands on s, each compared with
// VMS's output as normalize leaves both. SYSMAN's commands, from RUN
// SYS$SYSTEM:SYSMAN to its EXIT, run as one procedure, their outputs
// compared together.
func replaySection(t *testing.T, s *consoletest.System, section string, commands []probeCommand, normalize func(string) string) {
	t.Helper()

	skipStatus := false

	for i := 0; i < len(commands); i++ {
		c := commands[i]

		switch {
		case strings.HasPrefix(c.command, "DUMP") || strings.HasPrefix(c.command, "DIRECTORY"):
			skipStatus = true

			continue

		case c.command == "SHOW SYMBOL $STATUS" && skipStatus:
			skipStatus = false

			continue

		case c.command == "RUN SYS$SYSTEM:SYSMAN":
			var (
				lines []string
				want  strings.Builder
			)

			for i++; i < len(commands); i++ {
				lines = append(lines, commands[i].command)
				want.WriteString(commands[i].output)

				if commands[i].command == "EXIT" {
					break
				}
			}

			got := sysmanSession(s, lines)
			if normalize(got) != normalize(want.String()) {
				t.Errorf("%s: SYSMAN %q:\n%s\nVMS:\n%s", section, lines, got, want.String())
			}

			continue
		}

		skipStatus = false

		got := s.Run(c.command)
		if normalize(got) != normalize(c.output) {
			t.Errorf("%s: %s:\n%s\nVMS:\n%s", section, c.command, got, c.output)
		}
	}
}

// sysmanSession runs SYSMAN in a command procedure whose data lines are lines,
// and returns what it wrote.
func sysmanSession(s *consoletest.System, lines []string) string {
	s.WriteText("[SYSTEM.SYSMGR]SM.COM", append([]string{"$ RUN SYS$SYSTEM:SYSMAN"}, lines...)...)

	return s.Run("@DUA0:[SYSTEM.SYSMGR]SM")
}

var (
	// anlStartLine is ANALYZE's start line, which names the node and the
	// time.
	anlStartLine = regexp.MustCompile(`(?m)^Analyze/Disk_Structure for \S+ started on .*$`)

	// testerRow is SYSMAN's row for TESTER, an account the probe's VAX
	// has and govax's test system doesn't: its name, as govax shows the
	// UIC, in the column's width.
	testerRow = regexp.MustCompile(`(?m)^\[PROT93,TESTER\] {11}`)
)

// probeText is text with what differs between the probe's VAX and a test
// system made the same: the node's name, ANALYZE's start line, and
// TESTER's UIC ([200,201]), named on VMS.
func probeText(text, node string) string {
	text = anlStartLine.ReplaceAllString(text, "Analyze/Disk_Structure started")
	text = testerRow.ReplaceAllString(text, fmt.Sprintf("%-26s", "[200,201]"))
	text = strings.ReplaceAll(text, "[PROT93,TESTER]", "[200,201]")

	text = strings.ReplaceAll(text, "Node SIMVAX", "Node "+node)

	return strings.ReplaceAll(text, "from node SIMVAX", "from node "+node)
}

// probeCommand is a command a probe's script sent, and what VMS wrote
// back before the next prompt.
type probeCommand struct {
	command, output string
}

var (
	// escapes are a terminal's escape sequences, which the log keeps.
	escapes = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]|\x1b[()=>][0-9A-Za-z]?")

	caseLine = regexp.MustCompile(`^#### CASE (\S+) `)
	sendLine = regexp.MustCompile(`^#### SEND '(.*)\\r'$`)
)

// readProbeLog is a ttprobe.py log's commands, by case: each SEND's
// command, and the lines after its echo up to the next marker, the
// prompts ($ and SYSMAN>) and the blank lines after the last line
// dropped. The marker commands (MK) are left out.
func readProbeLog(t *testing.T, path string) map[string][]probeCommand {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	text := strings.NewReplacer("\r", "", "\x00", "").Replace(string(raw))
	text = escapes.ReplaceAllString(text, "")

	var (
		log     = map[string][]probeCommand{}
		section string
		current *probeCommand
		output  []string
	)

	finish := func() {
		if current == nil {
			return
		}

		for len(output) > 0 {
			last := output[len(output)-1]
			if last != "" && last != "$ " && last != "$" && !strings.HasSuffix(last, "SYSMAN> ") {
				break
			}

			output = output[:len(output)-1]
		}

		if len(output) > 0 {
			current.output = strings.Join(output, "\n") + "\n"
		}

		if current.command != "MK" {
			log[section] = append(log[section], *current)
		}

		current, output = nil, nil
	}

	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]

		if m := caseLine.FindStringSubmatch(line); m != nil {
			finish()

			section = m[1]

			continue
		}

		if m := sendLine.FindStringSubmatch(line); m != nil {
			finish()

			current = &probeCommand{command: m[1]}

			// The echo: the command, after a prompt if VMS gave one
			// first.
			for i+1 < len(lines) && !strings.HasSuffix(lines[i+1], m[1]) &&
				!strings.HasPrefix(lines[i+1], "####") {
				i++
			}

			i++

			continue
		}

		if strings.HasPrefix(line, "####") {
			finish()

			continue
		}

		if current != nil && line != "MK" && line != "ENDMARK" {
			output = append(output, line)
		}
	}

	finish()

	return log
}
