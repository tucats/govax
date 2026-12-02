package dclcmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// PCALC, the PL/I milestone program (docs/planning/PHASE-133 - PLI
// milestone.md): fcalc rewritten in VAX-11 PL/I. Compiled here without a
// console, so a change to the compiler that breaks it shows quickly;
// internal/console's TestPcalcMilestone builds and runs it.

// pcalcSources is PCALC's sources' directory, internal/pcalc/src: a
// source file, NAME.PLI, for each of fcalc's modules, and an include file,
// NAME.INC, of what other files use from it.
var pcalcSources = filepath.Join("..", "pcalc", "src")

// pcalcFiles are PCALC's files by name, NAME.PLI and NAME.INC, and the
// order compiles.txt compiles the sources in, a PLI command each. ok is
// false while there are none yet (the port's first subtasks).
func pcalcFiles(t *testing.T) (files map[string][]string, order []string, ok bool) {
	t.Helper()

	text, err := os.ReadFile(filepath.Join(pcalcSources, "compiles.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, false
	}

	if err != nil {
		t.Fatal(err)
	}

	files = map[string][]string{}
	order = strings.Fields(string(text))

	includes, err := filepath.Glob(filepath.Join(pcalcSources, "*.inc"))
	if err != nil {
		t.Fatal(err)
	}

	paths := includes

	for _, name := range order {
		paths = append(paths, filepath.Join(pcalcSources, strings.ToLower(name)+".pli"))
	}

	for _, path := range paths {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		files[strings.ToUpper(filepath.Base(path))] = strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	}

	return files, order, true
}

// TestPcalcCompiles compiles every PCALC source in order, /G_FLOAT as PCALC
// must be (its FLOAT BINARY(53) fcalc's G_floating REAL(8)), with and
// without /OPTIMIZE, and /CHECK: the compiler must say nothing.
func TestPcalcCompiles(t *testing.T) {
	files, order, ok := pcalcFiles(t)
	if !ok {
		t.Skip("PCALC has no sources yet")
	}

	for _, mode := range []struct {
		optimize bool
		check    []string
	}{{false, nil}, {true, nil}, {true, []string{"ALL"}}} {
		c, out := newFortranContextSized(t, files, 20000)

		for _, name := range order {
			err := c.PLI(PLIOptions{Sources: FortranSources(name), GFloat: true, Optimize: mode.optimize,
				Check: mode.check, CheckGiven: mode.check != nil})
			if err != nil || out.Len() != 0 {
				t.Fatalf("/OPTIMIZE %v /CHECK=%v, PLI %s: err %v, output:\n%s", mode.optimize, mode.check, name, err, out)
			}
		}
	}
}
