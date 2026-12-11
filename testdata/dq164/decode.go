//go:build ignore

// decode reads the objects of Phase 164's fourth probe pass (README.md,
// "The fourth pass"): real VAX MACRO's vax/def_fib.obj and def_dqf.obj,
// $FIBDEF and $DQFDEF each called with GLOBAL, so an object's global
// symbol directory holds every name the macro defines, with its value. It
// writes testdata/dq164/defined.txt, one "NAME = value" line per name:
// values only, never the macros' text (the clean-room rule,
// docs/planning/PHASE-32.md). Run it from the repository root, after
// copyout.cmd has brought the objects back:
//
//	go run testdata/dq164/decode.go
//
// internal/vmsdef/gen merges the file into govax's symbol table:
//
//	go run ./internal/vmsdef/gen -values testdata/dq164/defined.txt
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/obj"
)

const dir = "testdata/dq164"

// macros names each object's macro: def_fib.obj holds $FIBDEF's names.
var macros = map[string]string{
	"DEF_FIB": "$FIBDEF",
	"DEF_DQF": "$DQFDEF",
}

// load reads one object file, stored in the host's copy of ODS-2's
// variable-length record layout, and decodes its records.
func load(path string) (*obj.Module, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	records, err := obj.ReadRecords(f)
	if err != nil {
		return nil, err
	}

	return obj.Decode(records)
}

func main() {
	objects, err := filepath.Glob(filepath.Join(dir, "vax", "def_*.obj"))
	if err != nil {
		log.Fatal(err)
	}

	if len(objects) == 0 {
		log.Fatalf("no objects in %s", filepath.Join(dir, "vax"))
	}

	sort.Strings(objects)

	var b strings.Builder

	b.WriteString("# The names of the file system's quota definitions, as real VAX MACRO\n")
	b.WriteString("# (VMS 7.1) assembled them in Phase 164's fourth probe pass:\n")
	b.WriteString("# testdata/dq164/decode.go wrote this from testdata/dq164/vax/def_*.obj.\n")

	for _, path := range objects {
		m, err := load(path)
		if err != nil {
			log.Fatalf("%s: %v", path, err)
		}

		probe := strings.ToUpper(strings.TrimSuffix(filepath.Base(path), ".obj"))

		macro, ok := macros[probe]
		if !ok {
			log.Fatalf("%s: not one of the pass's objects", path)
		}

		fmt.Fprintf(&b, "\n# %s\n", macro)

		var lines []string

		for _, s := range m.Symbols() {
			if s.Defined() {
				lines = append(lines, fmt.Sprintf("%s = %#x", s.Name, s.Value))
			}
		}

		sort.Strings(lines)

		for _, l := range lines {
			b.WriteString(l + "\n")
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "defined.txt"), []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}
}
