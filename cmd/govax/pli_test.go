package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestPLICommand checks the console PLI command the pli subcommand runs
// (docs/planning/PHASE-119 - PLI support.md).
func TestPLICommand(t *testing.T) {
	cases := []struct {
		sources []string
		flags   pliFlags
		want    string
	}{
		{[]string{"metric.pli"}, pliFlags{}, `PLI "metric.pli"`},
		{[]string{"a+b+lib/library", "c"}, pliFlags{}, `PLI "a"+"b"+"lib"/LIBRARY,"c"`},
		{[]string{"m"}, pliFlags{macro: "out/m.mar"}, `PLI "m"/MACRO="out/m.mar"`},
		{[]string{"m"}, pliFlags{noMacro: true, macro: "ignored"}, `PLI "m"/NOMACRO`},
		{[]string{"m"}, pliFlags{variant: "Special"}, `PLI "m"/VARIANT="Special"`},
		{[]string{"m"}, pliFlags{gFloat: true, variant: "X"}, `PLI "m"/VARIANT="X"/G_FLOAT`},
		{[]string{"m"}, pliFlags{optimize: true}, `PLI "m"/OPTIMIZE`},
		{[]string{"m"}, pliFlags{noOptimize: true}, `PLI "m"/NOOPTIMIZE`},
	}

	for _, c := range cases {
		if got := pliCommand(c.sources, c.flags); got != c.want {
			t.Errorf("pliCommand(%q, %+v) = %q, want %q", c.sources, c.flags, got, c.want)
		}
	}
}

// TestPLIThenMacro runs the pli and macro subcommands' commands one after
// the other, as a user would: PLI writes the MACRO file in the default
// directory, and MACRO assembles it without a message.
func TestPLIThenMacro(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	source := filepath.Join(dir, "metric.pli")

	program := "METRIC: PROCEDURE OPTIONS(MAIN);\n    PUT SKIP LIST('Hello');\nEND METRIC;\n"
	if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{
		pliCommand([]string{source}, pliFlags{}),
		macroCommand(filepath.Join(dir, "metric.mar"), macroFlags{}),
	} {
		var out bytes.Buffer
		if err := run(nil, 0, 0, &out, emptyStdin(), []string{command}); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, out.String())
		}

		if out.Len() != 0 {
			t.Errorf("%s said:\n%s", command, out.String())
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "metric.obj")); err != nil {
		t.Errorf("no object file: %v", err)
	}
}
