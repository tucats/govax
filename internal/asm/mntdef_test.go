package asm

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMN193Assembles: Phase 193's probe program, testdata/mnt193's
// MN193.MAR, assembles with govax's own macro library, and the $MNTDEF
// and $DMTDEF it calls define each name the probe's list
// (testdata/mnt193/defined.txt, what VMS 7.1's MACRO gave it) defines,
// with the same value, and leave undefined each name the list says VMS
// 7.1 lacks, so that MN193's tables (.IF DF) come out as VMS's did.
func TestMN193Assembles(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "testdata", "mnt193")

	src, err := os.ReadFile(filepath.Join(dir, "MN193.MAR"))
	if err != nil {
		t.Fatal(err)
	}

	a := libAssembler(govaxStarlet(t))
	libBytes(t, a, string(src))

	if len(a.Warnings()) != 0 || len(a.Messages()) != 0 {
		t.Errorf("warnings %v, messages %q, want none", a.Warnings(), a.Messages())
	}

	if _, err := a.Object(ObjectOptions{}); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(filepath.Join(dir, "defined.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	checked := 0

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// A name VMS 7.1 doesn't define must stay undefined here too.
		if name, ok := strings.CutSuffix(line, " undefined"); ok {
			if s, found := a.symbols.find(name); found && s.defined() {
				t.Errorf("%s is defined (%#x); VMS 7.1 leaves it undefined", name, s.value)
			}

			checked++

			continue
		}

		name, value, ok := strings.Cut(line, " = 0x")
		if !ok {
			t.Fatalf("defined.txt: can't read %q", line)
		}

		want, err := strconv.ParseUint(value, 16, 32)
		if err != nil {
			t.Fatal(err)
		}

		s, found := a.symbols.find(name)
		if !found || !s.defined() {
			t.Errorf("%s isn't defined", name)
		} else if s.value != uint32(want) {
			t.Errorf("%s = %#x, want %#x", name, s.value, want)
		}

		checked++
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	if checked < 100 {
		t.Errorf("only %d names checked", checked)
	}

	for _, sym := range []string{"SYS$MOUNT", "SYS$DISMOU"} {
		if s, ok := a.symbols.find(sym); !ok || s.defined() {
			t.Errorf("%s isn't an external reference", sym)
		}
	}
}
