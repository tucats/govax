package dclshell

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// TestWhat159ImageTableOracle holds govax's table of the image each
// command runs on VMS (imagname.go, dclOwnCommands) to what the Phase 159
// probe's watcher saw VMS 7.1 run (docs/planning/PHASE-159 - WHAT
// utility.md, V.1 to V.3 and V.8): testdata/what159's vax/w159w-vax.txt
// (round 1) and the W159W2.OUT typed into vax/what159b.raw (round 2). For
// each command the probe ran (WHAT159.COM's and WHAT159B.COM's CALL TRY
// lines), parsed with the console's grammar: a command VMS ran no image
// for is one DCL does itself (isDCLOwn); one it ran an image for gets
// that image's name (pseudoImage), with a version exactly when VMS's
// JPI$_IMAGNAME had one (uninstalledImages).
//
// A command VMS couldn't run (FORTRAN and PLI: no compiler on the probe's
// VAX) proves nothing and is passed over, as is EDIT/EDT, which govax
// hasn't (its EDIT, the host's editor, is taken to be EVE's TPU).
func TestWhat159ImageTableOracle(t *testing.T) {
	t.Parallel()

	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "what159")

	read := func(name string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}

		return strings.ReplaceAll(string(data), "\r", "")
	}

	// The commands, by the watcher's marker: CALL TRY marker "command".
	try := regexp.MustCompile(`(?m)^\$ CALL TRY (\S+) "((?:[^"]|"")*)"`)
	commands := map[string]string{}

	for _, name := range []string{"what159.com", "what159b.com"} {
		for _, m := range try.FindAllStringSubmatch(read(name), -1) {
			commands[m[1]] = strings.ReplaceAll(strings.ReplaceAll(m[2], `""`, `"`), "''HELD'", "1")
		}
	}

	// What the watcher saw, by marker: the images' file specifications.
	watched := regexp.MustCompile(`(?m)^([A-Z_]+) \| (.*)$`)
	images := map[string]map[string]bool{}

	for _, text := range []string{read("vax/w159w-vax.txt"), read("vax/what159b.raw")} {
		for _, m := range watched.FindAllStringSubmatch(text, -1) {
			if images[m[1]] == nil {
				images[m[1]] = map[string]bool{}
			}

			if m[2] != "(none)" {
				images[m[1]][m[2]] = true
			}
		}
	}

	// PRINT has no verb from the old console PRINT's removal until VMS's
	// comes (docs/planning/PHASE-161 - print queues.md, subtasks 3 and 9).
	unproven := map[string]bool{"FORTRAN": true, "PLI": true, "START": true, "END": true, "EDIT_EDT": true, "PRINT": true}
	qualifier := regexp.MustCompile(`/[A-Z_]+(=\S*)?`)
	g := loadEvaxGrammar(t)

	markers := make([]string, 0, len(images))
	for marker := range images {
		markers = append(markers, marker)
	}

	sort.Strings(markers)

	checked := 0

	for _, marker := range markers {
		if unproven[marker] {
			continue
		}

		command, ok := commands[marker]
		if !ok {
			t.Errorf("%s: no command", marker)

			continue
		}

		// A qualifier govax's grammar lacks doesn't decide the image: the
		// command is parsed again without its qualifiers.
		r, err := g.Parse(command)
		if err != nil {
			r, err = g.Parse(qualifier.ReplaceAllString(command, ""))
		}

		if err != nil {
			t.Errorf("%s: %q: %v", marker, command, err)

			continue
		}

		checked++

		seen := images[marker]
		if len(seen) == 0 {
			if !isDCLOwn(r) {
				t.Errorf("%s (%s, %q): VMS ran no image; govax names %s", marker, r.Active, command, pseudoImage(r.Active))
			}

			continue
		}

		if len(seen) != 1 {
			t.Errorf("%s: VMS ran %d images: %v", marker, len(seen), seen)

			continue
		}

		var spec string
		for s := range seen {
			spec = s
		}

		name := spec[strings.LastIndexByte(spec, ']')+1:]
		name, version, _ := strings.Cut(name, ";")
		name = strings.TrimSuffix(name, ".EXE")

		switch {
		case isDCLOwn(r):
			t.Errorf("%s (%s, %q): VMS ran %s; govax has it DCL's own", marker, r.Active, command, spec)
		case pseudoImage(r.Active) != name:
			t.Errorf("%s (%s, %q): VMS ran %s; govax names %s", marker, r.Active, command, spec, pseudoImage(r.Active))
		case uninstalledImages[name] != (version != ""):
			t.Errorf("%s: VMS's %s; govax's version rule says uninstalled=%v", marker, spec, uninstalledImages[name])
		}
	}

	if checked < 85 {
		t.Errorf("only %d commands checked", checked)
	}
}
