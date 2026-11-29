//go:build ignore

// decode reads the objects of Phase 114's definition probe (README.md): real VAX
// MACRO's vax/def_cvt.obj, $CVTDEF called with GLOBAL, so the object's global
// symbol directory holds every name the macro defines, with its value. It writes
// testdata/for114/defined.txt, one "NAME = value" line per name: values only,
// never the macro's text, as testdata/idx88's decode.go. It also writes
// testdata/for114/messages.txt, the CVT$_ condition values FOR114M printed in
// vax/for114.log (those STARLET.OLB defines, which LINK found). Run it from the
// repository root:
//
//	go run testdata/for114/decode.go
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/obj"
)

const dir = "testdata/for114"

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

	b.WriteString("# The names of $CVTDEF, as real VAX MACRO (VMS 7.1)\n")
	b.WriteString("# assembled Phase 114's definition probe: testdata/for114/decode.go wrote this\n")
	b.WriteString("# from testdata/for114/vax/def_*.obj.\n")

	for _, path := range objects {
		m, err := load(path)
		if err != nil {
			log.Fatalf("%s: %v", path, err)
		}

		probe := strings.ToUpper(strings.TrimSuffix(filepath.Base(path), ".obj"))
		fmt.Fprintf(&b, "\n# $%sDEF\n", strings.TrimPrefix(probe, "DEF_"))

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

	writeMessages()
}

// writeMessages turns FOR114M's lines in the VAX log ("CVT$_NORMAL = 05FA8009:
// %CVT-S-NORMAL, ...") into messages.txt.
func writeMessages() {
	text, err := os.ReadFile(filepath.Join(dir, "vax", "for114.log"))
	if err != nil {
		log.Fatal(err)
	}

	re := regexp.MustCompile(`(?m)^(CVT\$_[A-Z]+) = ([0-9A-F]{8}):`)

	var b strings.Builder

	b.WriteString("# The CVT$_ condition values, as VMS 7.1's LINK resolved them for Phase 114's\n")
	b.WriteString("# FOR114M: testdata/for114/decode.go wrote this from vax/for114.log.\n")

	for _, m := range re.FindAllStringSubmatch(string(text), -1) {
		fmt.Fprintf(&b, "%s = 0x%s\n", m[1], strings.ToLower(m[2]))
	}

	if err := os.WriteFile(filepath.Join(dir, "messages.txt"), []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}
}
