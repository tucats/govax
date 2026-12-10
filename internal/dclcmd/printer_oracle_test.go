package dclcmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// The printer devices (docs/planning/PHASE-161 - print queues.md,
// Decision 3, subtask 6), held to VMS 7.1's runs of testdata/prt161:
// SHOW DEVICE, SHOW DEVICE/FULL, SHOW PRINTER, F$GETDVI, and SET PRINTER
// of LPA0:, command by command.

// replayedCommand is one command of a probe's log, run with SET VERIFY:
// the command, and what VMS printed after it.
type replayedCommand struct {
	command, want string
}

// echoWidth is the VAX's terminal's width, at which verify's echo of a
// long command line went on to the next line.
const echoWidth = 132

// opcomTime is an OPCOM message's time, which differs run to run.
var opcomTime = regexp.MustCompile(`OPCOM +\d+-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`)

// probeCommands reads the commands of a prt161 log from the case whose
// header line is "== from ..." to the one before "== to ..." (or before
// the line to itself, when to is a command "$ ..."): each line
// "$ command" (verify's echo) and the lines after it, up to the next.
func probeCommands(t *testing.T, log, from, to string) []replayedCommand {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "prt161", "vax", log))
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n")
	start, end := -1, -1

	for i, line := range lines {
		switch {
		case start < 0 && strings.HasPrefix(line, `$ WRITE SYS$OUTPUT "== `+from+" "):
			start = i
		case start >= 0 && (strings.HasPrefix(line, `$ WRITE SYS$OUTPUT "== `+to+" ") || strings.HasPrefix(to, "$") && strings.HasPrefix(line, to)):
			end = i
		}

		if end >= 0 {
			break
		}
	}

	if start < 0 || end < 0 {
		t.Fatalf("%s: no cases %s to %s", log, from, to)
	}

	var commands []replayedCommand

	// A command line the VAX's verify echoed at its terminal's width, 132,
	// goes on in the line after it.
	wrapped := false

	for _, line := range lines[start:end] {
		if wrapped {
			wrapped = false
			commands[len(commands)-1].command += line

			continue
		}

		// The section ends where the procedure goes to its end.
		if line == "$ GOTO DONE" {
			break
		}

		if command, ok := strings.CutPrefix(line, "$ "); ok {
			commands = append(commands, replayedCommand{command: command})
			wrapped = len(line) == echoWidth

			continue
		}

		last := &commands[len(commands)-1]
		last.want += line + "\n"
	}

	return commands
}

// printerSystem is a govax with its system volume, its LPA0: as the
// VAX's was: upper case (govax's printers are lower case, Decision 3).
func printerSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)

	d, found := s.Console.Devices.Find("LPA0")
	if !found {
		t.Fatal("no LPA0:")
	}

	d.DevDepend &^= vmsdef.Symbols["LP$M_LOWER"]

	return s
}

// replay runs each command on s and compares what it printed with what
// VMS printed, the VAX's node SIMVAX read as govax's GOVAX.
func replay(t *testing.T, s *consoletest.System, commands []replayedCommand) {
	t.Helper()

	for _, c := range commands {
		want := opcomTime.ReplaceAllString(strings.ReplaceAll(c.want, "SIMVAX", "GOVAX"), "OPCOM")

		if got := opcomTime.ReplaceAllString(s.Run(c.command), "OPCOM"); got != want {
			t.Errorf("%s:\n got %q\nwant %q", c.command, got, want)
		}
	}
}

// TestPrinterDeviceOracle replays the first run's D01 to D03: SHOW DEVICE
// LP, SHOW DEVICE/FULL and SHOW PRINTER of LPA0:, and its F$GETDVI items.
func TestPrinterDeviceOracle(t *testing.T) {
	t.Parallel()

	s := printerSystem(t)
	commands := probeCommands(t, "prt161.raw", "D01", "D04")

	if len(commands) < 40 {
		t.Fatalf("%d commands, want D03's items among them", len(commands))
	}

	replay(t, s, commands)
}

// TestSetPrinterOracle replays the third run's C02: each SET PRINTER
// characteristic set and cleared, SHOW PRINTER and DEVDEPEND after each,
// the operations counted, and /POLLED refused.
func TestSetPrinterOracle(t *testing.T) {
	t.Parallel()

	s := printerSystem(t)
	commands := probeCommands(t, "prt161c.raw", "C02", "C03Q")

	if len(commands) < 60 {
		t.Fatalf("%d commands, want C02A to C02Z's", len(commands))
	}

	replay(t, s, commands)
}

// operations is SHOW PRINTER's count of operations, which D12's copies to
// the printer (not yet govax's) raised on the VAX.
var operations = regexp.MustCompile(`Operations completed +\d+`)

// TestSetPrinterPageOracle replays the first run's D12 and D13 without
// their copies: SET PRINTER/PAGE=30/WIDTH=80 changes the page length, the
// width, and the default buffer size; the VAX's printer put back is as
// it was. The operations are the VAX's count, not compared.
func TestSetPrinterPageOracle(t *testing.T) {
	t.Parallel()

	s := printerSystem(t)
	d12 := probeCommands(t, "prt161.raw", "D12", "D13")
	d13 := probeCommands(t, "prt161.raw", "D13", "D14")

	for _, c := range []replayedCommand{d12[1], d12[2], {"SET PRINTER/PAGE=66/WIDTH=132 LPA0:", ""}, d13[1], d13[2]} {
		want := operations.ReplaceAllString(c.want, "")

		if got := operations.ReplaceAllString(s.Run(c.command), ""); got != want {
			t.Errorf("%s:\n got %q\nwant %q", c.command, got, want)
		}
	}
}

// TestPrinterUnits: STARTUP.COM makes LPA0: always, and LPA1: to LPA7:
// each when one of its own vax.printer.lpaN keys is set (Decision 3); a
// vax.printer.default key makes none, and an empty key is not set. Each
// is lower case, Decision 3's one difference from VMS 7.1's LPA0:.
func TestPrinterUnits(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for key, value := range map[string]string{
		"vax.printer.lpa2.command":    "cp %FILE% /dev/null",
		"vax.printer.lpa5.banner":     "Printer five",
		"vax.printer.lpa7.queue":      "",
		"vax.printer.default.command": "true",
	} {
		settings.Set(key, value)
	}

	s := consoletest.NewSystem(t, nil)

	want := "\n" +
		"Device                  Device           Error\n" +
		" Name                   Status           Count\n" +
		"LPA0:                   Online               0\n" +
		"LPA2:                   Online               0\n" +
		"LPA5:                   Online               0\n"

	if got := s.Run("SHOW DEVICES LP"); got != want {
		t.Errorf("SHOW DEVICES LP:\n%s\nwant:\n%s", got, want)
	}

	for _, unit := range []string{"LPA0", "LPA2", "LPA5"} {
		got := s.Run(`WRITE SYS$OUTPUT F$GETDVI("` + unit + `","DEVDEPEND"), " ", F$GETDVI("` + unit + `","DEVTYPE")`)
		if got != "1107296418 1\n" {
			t.Errorf("%s: DEVDEPEND and DEVTYPE %q, want a lower-case LP11's", unit, got)
		}
	}
}

// TestSetPrinterRefused: SET PRINTER needs OPER, takes a page length of 1
// to 255, and refuses a device that isn't a printer; SHOW PRINTER of one
// is SS$_IVDEVNAM, as SHOW TERMINAL of a disk is, and of none
// SS$_NOSUCHDEV (the messages unconfirmed: VMS 7.1 was seen only to
// succeed). Nothing is changed or counted.
func TestSetPrinterRefused(t *testing.T) {
	t.Parallel()

	s := printerSystem(t)

	run := func(line, want string) {
		t.Helper()

		if got := s.Run(line); got != want {
			t.Errorf("%s:\n got %q\nwant %q", line, got, want)
		}
	}

	run("SET PRINTER/CR TTA0:", "%SET-W-NOTSET, error modifying TTA0:\n-SYSTEM-F-IVDEVNAM, invalid device name\n")
	run("SET PRINTER/CR LPA3:", "%SET-W-NOTSET, error modifying LPA3:\n-SYSTEM-W-NOSUCHDEV, no such device available\n")
	run("SHOW PRINTER TTA0:", "%SYSTEM-F-IVDEVNAM, invalid device name\n")
	run("SHOW PRINTER LPA3:", "%SYSTEM-W-NOSUCHDEV, no such device available\n")
	run("SET PRINTER/PAGE=0 LPA0:", "%DCL-W-IVVALU, invalid value syntax - see command documentation\n \\PAGE\\\n")
	run("SET PROCESS/PRIVILEGES=NOOPER", "")
	run("SET PRINTER/CR LPA0:",
		"%SET-W-NOTSET, error modifying LPA0:\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n")

	if got := s.Run("SHOW PRINTER LPA0:"); !strings.Contains(got, "Operations completed                  0") ||
		!strings.Contains(got, "No Carriage_return") {
		t.Errorf("after the refusals:\n%s", got)
	}
}

// TestPrinterSwitches: each of SET PRINTER's characteristics' qualifiers
// (dclcmd.PrinterSwitches) is in the grammar and sets and clears its
// LP$M_ bit, and each type qualifier (dclcmd.PrinterTypes) sets the
// printer's type, which SHOW PRINTER names.
func TestPrinterSwitches(t *testing.T) {
	t.Parallel()

	s := printerSystem(t)
	d, _ := s.Console.Devices.Find("LPA0")

	for _, sw := range dclcmd.PrinterSwitches {
		bit := vmsdef.Symbols[sw.Bit]

		for _, on := range []bool{true, false} {
			qualifier := "/" + sw.Qualifier
			if !on {
				qualifier = "/NO" + sw.Qualifier
			}

			if got := s.Run("SET PRINTER" + qualifier + " LPA0:"); got != "" {
				t.Fatalf("SET PRINTER%s: %s", qualifier, got)
			}

			if set := d.DevDepend&bit != 0; set != (on != sw.Inverted) {
				t.Errorf("SET PRINTER%s: %s is %v", qualifier, sw.Bit, set)
			}
		}
	}

	for qualifier, symbol := range dclcmd.PrinterTypes {
		if got := s.Run("SET PRINTER/" + qualifier + " LPA0:"); got != "" {
			t.Fatalf("SET PRINTER/%s: %s", qualifier, got)
		}

		name := qualifier
		if symbol == "" {
			name = "unknown"
		}

		if d.DevType != vmsdef.Symbols[symbol] ||
			!strings.Contains(s.Run("SHOW PRINTER LPA0:"), "device type "+name+",") {
			t.Errorf("SET PRINTER/%s: type %d", qualifier, d.DevType)
		}
	}
}
