//go:build ignore

// decode reads Phase 127's PLIMSG probe's output (README.md) and writes
// testdata/pli127/plimsg.txt, one "PLI$_IDENT = value" line for each of the
// PLI facility's own messages (the facility-specific bit set), the value
// as VMS 7.1's LINK resolved the symbol from the default libraries
// (vax/pli127s.txt), severity included. Values and names only: no message
// text was asked for. internal/vmsdef/gen merges the file into
// LibrarySymbols:
//
//	go run testdata/pli127/decode.go
//	go run ./internal/vmsdef/gen -into library -values testdata/pli127/plimsg.txt
//
// It checks each value against stage 1's (vax/pli127-vax.txt), which has the
// same facility and message number with severity 0.
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const dir = "testdata/pli127"

// facilitySpecific is a condition value's STS$V_FAC_SP bit.
const facilitySpecific = 0x8000

// lines returns the lines of file in vax/ that start with prefix, split
// into fields.
func lines(file, prefix string) [][]string {
	f, err := os.Open(filepath.Join(dir, "vax", file))
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	var out [][]string

	s := bufio.NewScanner(f)
	for s.Scan() {
		if strings.HasPrefix(s.Text(), prefix) {
			out = append(out, strings.Fields(s.Text()))
		}
	}

	if err := s.Err(); err != nil {
		log.Fatal(err)
	}

	return out
}

func hex(s string) uint32 {
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		log.Fatalf("%q isn't hexadecimal", s)
	}

	return uint32(v)
}

func main() {
	// Stage 1: "M nnnn xxxxxxxx f u %IDENT", the value with severity 0.
	stage1 := map[string]uint32{}

	for _, f := range lines("pli127-vax.txt", "M ") {
		if v := hex(f[2]); v&facilitySpecific != 0 {
			stage1["PLI$_"+strings.TrimPrefix(f[5], "%")] = v
		}
	}

	// Stage 2: "S PLI$_IDENT xxxxxxxx".
	var b strings.Builder

	b.WriteString("# The PLI facility's own condition values, as VMS 7.1's LINK resolved the\n")
	b.WriteString("# PLI$_ symbols from the default libraries for Phase 127's PLIMSG probe:\n")
	b.WriteString("# testdata/pli127/decode.go wrote this from vax/pli127s.txt.\n")

	type symbol struct {
		name  string
		value uint32
	}

	var found []symbol

	n := 0
	done := map[string]bool{}

	for _, f := range lines("pli127s.txt", "S ") {
		name, v := f[1], hex(f[2])

		// A shared message's name, which no library defines, is passed
		// over; so is a second line for a name (NOSHARE is a shared
		// message's identification too, so stage 2 listed it twice).
		want, ok := stage1[name]
		if !ok || done[name] {
			continue
		}

		done[name] = true

		if v&^7 != want {
			log.Fatalf("%s is %08X, but stage 1 found %08X", name, v, want)
		}

		found = append(found, symbol{name, v})
		n++
	}

	sort.Slice(found, func(i, j int) bool { return found[i].value < found[j].value })

	for _, s := range found {
		fmt.Fprintf(&b, "%s = 0x%08x\n", s.name, s.value)
	}

	if n != len(stage1) {
		log.Fatalf("%d values for stage 1's %d messages", n, len(stage1))
	}

	if err := os.WriteFile(filepath.Join(dir, "plimsg.txt"), []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%d values\n", n)
}
