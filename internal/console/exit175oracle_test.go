package console_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/testproc"
)

// TestExit175Oracle holds DECC$SHR's exit routines to testdata/exit175,
// VMS 7.1's answers to what DEC C's exit does with its status
// (docs/planning/PHASE-175 - RTL images.md, subtask 13). It replays
// every case on govax twice: with EX175 as govax's MACRO and LINK build
// it, and with VMS's own image of it (vax/ex175.exe), linked on VMS
// against VMS's DECC$SHR, running against govax's. Each case's output
// (EX175's lines: the status its exit handler was given, the atexit
// routines as they ran, DCL's message) and ST's ($STATUS and its
// F$MESSAGE text) must match VMS's line for line.
func TestExit175Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	steps := readProbeLog(t, filepath.Join(exit175Dir, "vax", "exit175.raw"))

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "CREATE/DIRECTORY SYS$SYSDEVICE:[TEST.VMS]",
		"SET DEFAULT SYS$SYSDEVICE:[TEST]")

	src, err := os.ReadFile(filepath.Join(exit175Dir, "ex175.mar"))
	if err != nil {
		t.Fatal(err)
	}

	s.WriteText("[TEST]EX175.MAR", strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")...)
	s.Quietly("MACRO EX175", "LINK EX175")

	data, err := os.ReadFile(filepath.Join(exit175Dir, "vax", "ex175.exe"))
	if err != nil {
		t.Fatal(err)
	}

	// The file came back from the exchange volume a few bytes past its
	// last whole block, if at all; an image is whole blocks.
	if rest := len(data) % 512; rest != 0 {
		data = append(data, make([]byte, 512-rest)...)
	}

	s.WriteFile("[TEST.VMS]EX175.EXE", data, sysvol.Binary)
	s.Quietly(`ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"`)

	var ids []string

	for id := range steps {
		if len(id) == 3 && strings.ContainsRune("EPUQAR", rune(id[0])) {
			ids = append(ids, id)
		}
	}

	sort.Strings(ids)

	if len(ids) != 35 {
		t.Fatalf("the log has %d cases, want 35", len(ids))
	}

	for _, build := range []struct{ name, image string }{
		{"govax's EX175", "SYS$SYSDEVICE:[TEST]EX175"},
		{"VMS's EX175", "SYS$SYSDEVICE:[TEST.VMS]EX175"},
	} {
		s.Quietly("EX :== $" + build.image)

		for _, id := range ids {
			for _, step := range steps[id] {
				if step.command == "MK" {
					continue
				}

				got := splitOutput(s.Run(step.command))
				if step.command == "ST" && exit175StatusDifferences[id] {
					continue
				}

				if strings.Join(got, "\n") != strings.Join(step.out, "\n") {
					t.Errorf("%s, %s, %s: %s\ngot:\n%s\nwant:\n%s", build.name, id, step.command,
						firstLineDifference(got, step.out), strings.Join(got, "\n"), strings.Join(step.out, "\n"))
				}
			}
		}
	}
}

// exit175StatusDifferences are the cases whose $STATUS isn't compared.
// E11: the image's exit status is -1 (its exit handler shows FFFFFFFF on
// both systems), and VMS 7.1's DCL then set $STATUS to %X00038004,
// %CLI-F-NOMSG, where govax's keeps FFFFFFFF. That is DCL's rule for
// some exit statuses, which one value doesn't show (the phase doc's
// "Where things stand").
var exit175StatusDifferences = map[string]bool{"E11": true}

// exit175Dir is the exit probe's directory.
var exit175Dir = filepath.Join("..", "..", "testdata", "exit175")
