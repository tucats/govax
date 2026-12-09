package dclcmd

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// squaresProgram is a FORTRAN program the object tests compile.
var squaresProgram = []string{
	"      PROGRAM SQUARES",
	"      DO 10 I = 1, 3",
	"10    PRINT *, I, I*I",
	"      END",
}

// TestFortranObjectAndMacro checks which files each of the FORTRAN
// command's output qualifiers writes (docs/planning/PHASE-138 - FORTRAN
// object by default.md): the object alone by default; the MACRO file too
// with /MACRO or /DEBUG's symbols, but not /DEBUG=TRACEBACK; the MACRO
// file alone with /NOOBJECT/MACRO; nothing with /NOOBJECT alone, or after
// an error.
func TestFortranObjectAndMacro(t *testing.T) {
	t.Parallel()

	bad := []string{"      PROGRAM BAD", "      X = ", "      END"}

	for _, tc := range []struct {
		name       string
		opts       FortranOptions
		obj, macro bool
	}{
		{"default", FortranOptions{}, true, false},
		{"/MACRO", FortranOptions{MacroGiven: true}, true, true},
		{"/DEBUG", FortranOptions{DebugGiven: true}, true, true},
		{"/DEBUG=SYMBOLS", FortranOptions{Debug: []string{"SYMBOLS"}, DebugGiven: true}, true, true},
		{"/DEBUG=TRACEBACK", FortranOptions{Debug: []string{"TRACEBACK"}, DebugGiven: true}, true, false},
		{"/NOOBJECT", FortranOptions{NoObject: true}, false, false},
		{"/NOOBJECT/MACRO", FortranOptions{NoObject: true, MacroGiven: true}, false, true},
		{"/NOOBJECT/DEBUG", FortranOptions{NoObject: true, DebugGiven: true}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, out := newFortranContext(t, map[string][]string{"SQUARES.FOR": squaresProgram, "BAD.FOR": bad})

			opts := tc.opts
			opts.Sources = FortranSources("SQUARES")

			if err := c.Fortran(opts); err != nil || out.Len() != 0 {
				t.Fatalf("err %v, output %q", err, out)
			}

			if got := volumeFileExists(c, "DUA0:[000000]SQUARES.OBJ"); got != tc.obj {
				t.Errorf("an object: %v, want %v", got, tc.obj)
			}

			if got := volumeFileExists(c, "DUA0:[000000]SQUARES.MAR"); got != tc.macro {
				t.Errorf("a MACRO file: %v, want %v", got, tc.macro)
			}

			// A compilation with errors writes neither.
			opts.Sources = FortranSources("BAD")

			if err := c.Fortran(opts); err == nil {
				t.Fatal("BAD compiled")
			}

			if volumeFileExists(c, "DUA0:[000000]BAD.OBJ") || volumeFileExists(c, "DUA0:[000000]BAD.MAR") {
				t.Error("a file after errors")
			}
		})
	}
}

// TestFortranObjectNamed checks /OBJECT=file: the object goes where it
// says, not to the source's name.
func TestFortranObjectNamed(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, map[string][]string{"SQUARES.FOR": squaresProgram})

	if err := c.Fortran(FortranOptions{Sources: FortranSources("SQUARES"), Object: "OTHER"}); err != nil || out.Len() != 0 {
		t.Fatalf("err %v, output %q", err, out)
	}

	if !volumeFileExists(c, "DUA0:[000000]OTHER.OBJ") || volumeFileExists(c, "DUA0:[000000]SQUARES.OBJ") {
		t.Error("the object isn't OTHER.OBJ alone")
	}
}

// TestFortranObjectHeaders checks the object's headers: the language
// processor is the FORTRAN compiler, the source header the command. Under
// /DEBUG the debugger records name the MACRO file as their source, since
// its lines are the ones they number.
func TestFortranObjectHeaders(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, map[string][]string{"SQUARES.FOR": squaresProgram})

	if err := c.Fortran(FortranOptions{Sources: FortranSources("SQUARES"), DebugGiven: true, CommandLine: "FORTRAN/DEBUG SQUARES"}); err != nil {
		t.Fatal(err)
	}

	records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: "DUA0:[000000]SQUARES.OBJ"}, rms.VariableRecords)
	if err != nil {
		t.Fatal(err)
	}

	module, err := obj.Decode(records)
	if err != nil {
		t.Fatal(err)
	}

	headers := map[obj.HeaderType]string{}

	for _, r := range module.Records {
		if h, ok := r.(*obj.TextHeader); ok {
			headers[h.Type] = h.Text
		}
	}

	if got := headers[obj.HdrLNM]; got != fortranCompilerName() {
		t.Errorf("the language processor is %q, want %q", got, fortranCompilerName())
	}

	if got := headers[obj.HdrSRC]; got != "FORTRAN/DEBUG SQUARES" {
		t.Errorf("the source header is %q", got)
	}

	// No header names the MACRO file, so a record that does is a
	// debugger record's source correlation.
	var text strings.Builder

	for _, r := range records {
		text.Write(r)
	}

	if !strings.Contains(text.String(), "SQUARES.MAR") {
		t.Error("no debugger record names SQUARES.MAR")
	}
}

// TestFortranCompilerBug checks that MACRO the assembler refuses, which the
// compiler should never write, is the compiler's fault: COMPILERBUG and a
// failed compilation (before anything is written).
func TestFortranCompilerBug(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, nil)
	found := rms.FileLocation{Name: "DUA0:[000000]BAD.FOR"}

	_, err := c.assembleFortran([]string{"\t.TITLE\tBAD", "\tNOSUCHOP\tR0", "\t.END"}, found)

	if conditionOf(err, 0) != compilationEnd(vmsdef.FORTFacility, true, true) ||
		err.Error() != "FORT-E-ENDNOOBJ, DUA0:[000000]BAD.FOR completed with 1 diagnostic - object deleted" {
		t.Errorf("err = %v, want FORT-E-ENDNOOBJ", err)
	}

	if !strings.HasPrefix(out.String(), "%FORT-F-COMPILERBUG, the compiler failed on this program (MACRO: ") {
		t.Errorf("said:\n%s", out)
	}
}
