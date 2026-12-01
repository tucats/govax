// Package sysdef holds govax's own PL/I definition modules, which a
// %INCLUDE module; statement finds last, after the compilation's
// libraries, PLI$LIBRARY's, and SYS$LIBRARY:PLISYSDEF.TLB (the 1983
// manual's 3.3; internal/dclcmd's includelib.go). VMS's PLISYSDEF is
// DIGITAL's text, which govax doesn't copy: each module here is written
// from the manuals (docs/planning/PHASE-129 - PLI record IO and files.md,
// A.12, for the first, PLI_FILE_DISPLAY; Phase 130 adds the rest).
//
// A module is a file in modules/, named for it in lowercase with the
// type .pli.
package sysdef

import (
	"embed"
	"sort"
	"strings"
)

//go:embed modules/*.pli
var files embed.FS

// Module returns the module of a name (any case) as lines of PL/I, and
// whether there is one.
func Module(name string) ([]string, bool) {
	data, err := files.ReadFile("modules/" + strings.ToLower(name) + ".pli")
	if err != nil {
		return nil, false
	}

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n"), true
}

// Names returns every module's name, in capitals, sorted.
func Names() []string {
	entries, _ := files.ReadDir("modules")
	names := make([]string, 0, len(entries))

	for _, e := range entries {
		names = append(names, strings.ToUpper(strings.TrimSuffix(e.Name(), ".pli")))
	}

	sort.Strings(names)

	return names
}
