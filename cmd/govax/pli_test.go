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
		{[]string{"m"}, pliFlags{object: "out/m.obj"}, `PLI "m"/OBJECT="out/m.obj"`},
		{[]string{"m"}, pliFlags{noObject: true, object: "ignored"}, `PLI "m"/NOOBJECT`},
		{[]string{"m"}, pliFlags{noObject: true, macro: "m.mar"}, `PLI "m"/NOOBJECT/MACRO="m.mar"`},
		{[]string{"m"}, pliFlags{variant: "Special"}, `PLI "m"/VARIANT="Special"`},
		{[]string{"m"}, pliFlags{gFloat: true, variant: "X"}, `PLI "m"/VARIANT="X"/G_FLOAT`},
		{[]string{"m"}, pliFlags{optimize: true}, `PLI "m"/OPTIMIZE`},
		{[]string{"m"}, pliFlags{noOptimize: true}, `PLI "m"/NOOPTIMIZE`},
		{[]string{"m"}, pliFlags{list: true, show: "map,stat"}, `PLI "m"/LIST/SHOW=(map,stat)`},
		{[]string{"m"}, pliFlags{list: true, listFile: "m.lis"}, `PLI "m"/LIST="m.lis"`},
		{[]string{"m"}, pliFlags{crossRef: true}, `PLI "m"/CROSS_REFERENCE`},
		{[]string{"m"}, pliFlags{check: "bounds"}, `PLI "m"/CHECK=(bounds)`},
		{[]string{"m"}, pliFlags{noWarnings: true, errorLimit: "5", machineCode: "after"}, `PLI "m"/NOWARNINGS/ERROR_LIMIT=5/MACHINE_CODE=after`},
		{[]string{"m"}, pliFlags{debug: "all"}, `PLI "m"/DEBUG=(all)`},
	}

	for _, c := range cases {
		if got := pliCommand(c.sources, c.flags); got != c.want {
			t.Errorf("pliCommand(%q, %+v) = %q, want %q", c.sources, c.flags, got, c.want)
		}
	}
}

// TestPLIThenMacro runs the pli subcommand's command, which writes the
// object in the default directory, as a user would; and then with --macro
// and --no-object, the MACRO file alone, which the macro subcommand's
// command assembles without a message.
func TestPLIThenMacro(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	source := filepath.Join(dir, "metric.pli")
	object := filepath.Join(dir, "metric.obj")

	program := "METRIC: PROCEDURE OPTIONS(MAIN);\n    PUT SKIP LIST('Hello');\nEND METRIC;\n"
	if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}

	runQuietly := func(command string) {
		t.Helper()

		var out bytes.Buffer
		if err := run(nil, 0, 0, &out, emptyStdin(), []string{command}); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, out.String())
		}

		if out.Len() != 0 {
			t.Errorf("%s said:\n%s", command, out.String())
		}
	}

	runQuietly(pliCommand([]string{source}, pliFlags{}))

	if _, err := os.Stat(object); err != nil {
		t.Errorf("no object file: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "metric.mar")); err == nil {
		t.Error("a MACRO file without --macro")
	}

	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}

	mar := filepath.Join(dir, "metric.mar")
	runQuietly(pliCommand([]string{source}, pliFlags{macro: mar, noObject: true}))

	if _, err := os.Stat(object); err == nil {
		t.Error("--no-object wrote an object")
	}

	runQuietly(macroCommand(mar, macroFlags{}))

	if _, err := os.Stat(object); err != nil {
		t.Errorf("MACRO wrote no object file: %v", err)
	}
}
