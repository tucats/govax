package listing_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/listing"
	"github.com/tucats/govax/internal/pli/source"
)

// compiled is the fixed time the tests compile at.
var compiled = time.Date(2026, 12, 1, 14, 5, 11, 0, time.UTC)

// memOpener reads %INCLUDE files from a map.
type memOpener map[string][]string

func (m memOpener) OpenInclude(name string, _ *source.File) (*source.File, error) {
	return &source.File{Spec: name, Lines: m[name]}, nil
}

func (m memOpener) OpenModule(name string, _ *source.File) (*source.File, error) {
	return &source.File{Spec: name, Lines: m[name]}, nil
}

// list compiles lines as METRIC.PLI with /LIST and the /SHOW given.
func list(t *testing.T, show listing.Show, includes memOpener, lines ...string) []string {
	t.Helper()

	result := pli.Compile(pli.Options{
		Version: "1.0-1", Compiled: compiled, List: true, Show: show, Opener: includes,
	}, []pli.File{{Spec: "DUA0:[WORK]METRIC.PLI;1", Name: "METRIC", Lines: lines, Revised: compiled.Add(-time.Hour)}})

	return result.MakeListing(pli.Assembly{})
}

// body is a listing's lines without page headings, each page's three
// heading lines dropped and the form feed noted as "<page>".
func body(out []string) []string {
	var lines []string

	for i := 0; i < len(out); i++ {
		if strings.HasPrefix(out[i], "\f") {
			lines = append(lines, "<page>")
			i += 2

			continue
		}

		lines = append(lines, out[i])
	}

	return lines
}

// want compares lines, showing both if they differ.
func want(t *testing.T, got []string, expected ...string) {
	t.Helper()

	if strings.Join(got, "\n") != strings.Join(expected, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(expected, "\n"))
	}
}

// TestHeading checks the page heading: the procedure's name, the time,
// the compiler, the page; the IDENT, the file's date and name, and its
// source page.
func TestHeading(t *testing.T) {
	t.Parallel()

	out := list(t, listing.DefaultShow(), nil, "METRIC: PROCEDURE OPTIONS(MAIN);", "END;")
	want(t, out[:3],
		"\fMETRIC                                                          1-DEC-2026 14:05:11  GOVAX PL/I V1.0-1             Page 1",
		"V001                                                            1-DEC-2026 13:05:11  DUA0:[WORK]METRIC.PLI;1 (1)",
		"")
}

// TestLevelsAndMarks checks the number, level, and notation columns: a
// comment line's |, the level of a DO group's lines and a begin block's,
// and an included line, which /SHOW=INCLUDE lists with an I.
func TestLevelsAndMarks(t *testing.T) {
	t.Parallel()

	program := []string{
		"/* a program */",
		"METRIC: PROCEDURE OPTIONS(MAIN);",
		"    DCL I FIXED;",
		"    %INCLUDE 'INC';",
		"    DO I = 1 TO 3;",
		"        BEGIN;",
		"            PUT SKIP LIST(I);",
		"        END;",
		"    END;",
		"END METRIC;",
	}
	includes := memOpener{"INC": {"DCL J FIXED;"}}

	want(t, body(list(t, listing.DefaultShow(), includes, program...)),
		"<page>",
		"    1     |  /* a program */",
		"    2   1    METRIC: PROCEDURE OPTIONS(MAIN);",
		"    3   1        DCL I FIXED;",
		"    4            %INCLUDE 'INC';",
		"    6   2        DO I = 1 TO 3;",
		"    7   3            BEGIN;",
		"    8   3                PUT SKIP LIST(I);",
		"    9   3            END;",
		"   10   2        END;",
		"   11   1    END METRIC;")

	got := body(list(t, listing.Show{Source: true, Include: true}, includes, program...))
	want(t, got[4:6],
		"    4            %INCLUDE 'INC';",
		"    5   1 I  DCL J FIXED;")
}

// TestMessagesInPlace checks that a message is listed under its line,
// with a pointer to its column, and the summary at the end; with
// /SHOW=NOSOURCE only the line with the message is listed.
func TestMessagesInPlace(t *testing.T) {
	t.Parallel()

	program := []string{
		"METRIC: PROCEDURE OPTIONS(MAIN);",
		"    K = 1;",
		"END METRIC;",
	}
	expected := []string{
		"    2   1        K = 1;",
		"                 ^",
		"%PLIG-W-IMPLICIT, K is used but never declared, and is FIXED BINARY(31) AUTOMATIC",
	}

	got := body(list(t, listing.DefaultShow(), nil, program...))
	want(t, got[2:5], expected...)
	want(t, got[len(got)-1:], "%PLIG-I-SUMMARY, Completed with 0 error(s), 1 warning(s), 0 informational message(s)")

	got = body(list(t, listing.Show{}, nil, program...))
	want(t, got[1:4], expected...)

	if len(got) != 6 {
		t.Errorf("/SHOW=NOSOURCE listed\n%s", strings.Join(got, "\n"))
	}
}

// TestListingControls checks %NOLIST_SOURCE and %LIST_SOURCE, which take
// effect on the line after their own, %PAGE, which starts a page, and
// %TITLE and %SBTTL: one before the first statement heads the first page,
// one later the page after its own.
func TestListingControls(t *testing.T) {
	t.Parallel()

	out := list(t, listing.DefaultShow(), nil,
		"%TITLE 'FIRST';",
		"METRIC: PROCEDURE OPTIONS(MAIN);",
		"    %NOLIST_SOURCE;",
		"    DCL I FIXED;",
		"    %LIST_SOURCE;",
		"    I = 1;",
		"    %SBTTL 'LATER'; %PAGE;",
		"END METRIC;")

	if !strings.HasPrefix(out[0], "\fMETRIC  FIRST ") {
		t.Errorf("the first heading is %q", out[0])
	}

	want(t, body(out),
		"<page>",
		"    1        %TITLE 'FIRST';",
		"    2   1    METRIC: PROCEDURE OPTIONS(MAIN);",
		"    3            %NOLIST_SOURCE;",
		"    6   1        I = 1;",
		"    7            %SBTTL 'LATER'; %PAGE;",
		"<page>",
		"    8   1    END METRIC;")

	second := out[len(out)-3]
	if !strings.HasPrefix(second, "V001  LATER ") {
		t.Errorf("the second page's line 2 is %q", second)
	}
}

// TestIncludeSwitch checks %NOLIST_INCLUDE: with /SHOW=INCLUDE, an
// included file's lines are listed until it.
func TestIncludeSwitch(t *testing.T) {
	t.Parallel()

	got := body(list(t, listing.Show{Source: true, Include: true}, memOpener{"A": {"DCL A FIXED;"}, "B": {"DCL B FIXED;"}},
		"METRIC: PROCEDURE OPTIONS(MAIN);",
		"    %INCLUDE 'A';",
		"    %NOLIST_INCLUDE;",
		"    %INCLUDE 'B';",
		"END METRIC;"))
	want(t, got,
		"<page>",
		"    1   1    METRIC: PROCEDURE OPTIONS(MAIN);",
		"    2            %INCLUDE 'A';",
		"    3   1 I  DCL A FIXED;",
		"    4            %NOLIST_INCLUDE;",
		"    5            %INCLUDE 'B';",
		"    7   1    END METRIC;")
}

// TestStatistics checks /SHOW=STATISTICS's page: each pass, then the lines
// compiled.
func TestStatistics(t *testing.T) {
	t.Parallel()

	out := body(list(t, listing.Show{Statistics: true}, nil, "METRIC: PROCEDURE OPTIONS(MAIN);", "END;"))
	text := strings.Join(out, "\n")

	for _, part := range []string{"COMPILER STATISTICS", "Preprocessor", "tokens", "Parser", "2 statements",
		"Lowering", "Code generator", "instructions", "2 lines compiled"} {
		if !strings.Contains(text, part) {
			t.Errorf("the statistics have no %q:\n%s", part, text)
		}
	}
}

// TestShowKeywords checks /SHOW's keywords: the defaults, ALL and NONE,
// NO forms, cut short, and the errors.
func TestShowKeywords(t *testing.T) {
	t.Parallel()

	s, err := listing.DefaultShow().With([]string{"INC", "NOSOURCE", "STAT"})
	if err != nil || s != (listing.Show{Include: true, Terminal: true, Statistics: true}) {
		t.Errorf("got %+v, %v", s, err)
	}

	if s, _ := listing.DefaultShow().With(nil); s != (listing.Show{true, true, true, true, true, true, true, true}) {
		t.Errorf("/SHOW alone is %+v", s)
	}

	if s, _ := listing.DefaultShow().With([]string{"NONE", "TERMINAL"}); s != (listing.Show{Terminal: true}) {
		t.Errorf("NONE,TERMINAL is %+v", s)
	}

	if _, err := listing.DefaultShow().With([]string{"BOGUS"}); err == nil || !strings.Contains(err.Error(), "no keyword BOGUS") {
		t.Errorf("BOGUS: %v", err)
	}

	if _, err := listing.DefaultShow().With([]string{"NOS"}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("NOS: %v", err)
	}
}

// TestReplacements checks /SHOW=TRACE's and EXPANSION's lines: each
// replacement, outermost first, a name replaced in turn shown by its name,
// then the line as the parser reads it; a line without one has neither.
func TestReplacements(t *testing.T) {
	t.Parallel()

	program := []string{
		"METRIC: PROCEDURE OPTIONS(MAIN);",
		"    %REPLACE MAX BY 6;",
		"    %DECLARE (V, W) CHARACTER; %W = 'MAX - 1'; %V = 'PUT SKIP LIST(W)'; %ACTIVATE V, W;",
		"    DCL I FIXED;",
		"    DO I = 1 TO W; V; END;",
		"END METRIC;",
	}

	got := body(list(t, listing.Show{Source: true, Trace: true, Expansion: true}, nil, program...))
	want(t, got[4:11],
		"    4   1        DCL I FIXED;",
		"    5   2        DO I = 1 TO W; V; END;",
		"          T  W -> MAX - 1",
		"          T  V -> PUT SKIP LIST(W)",
		"          T  MAX -> 6",
		"          T  W -> MAX - 1",
		"          T  MAX -> 6")
	want(t, got[11:13],
		"          E  DO I = 1 TO 6 - 1; PUT SKIP LIST(6 - 1); END;",
		"    6   1    END METRIC;")

	got = body(list(t, listing.Show{Source: true, Expansion: true}, nil, program...))
	want(t, got[4:7],
		"    4   1        DCL I FIXED;",
		"    5   2        DO I = 1 TO W; V; END;",
		"          E  DO I = 1 TO 6 - 1; PUT SKIP LIST(6 - 1); END;")

	if got := body(list(t, listing.DefaultShow(), nil, program...)); len(got) != 7 {
		t.Errorf("without TRACE or EXPANSION the listing is\n%s", strings.Join(got, "\n"))
	}
}

// shapes is a program with a structure, an array, an internal procedure,
// and a begin block, for the map's and the cross reference's tests.
var shapes = []string{
	"SHAPES: PROCEDURE OPTIONS(MAIN);",
	"    DECLARE 1 POINT STATIC,",
	"              2 X FIXED BINARY(31),",
	"              2 FLAGS BIT(3);",
	"    DECLARE NAMES(3) CHARACTER(10) VARYING INITIAL('A', 'B', 'C');",
	"    DECLARE I FIXED BINARY(15);",
	"    DO I = 1 TO 3;",
	"        POINT.X = I; CALL SHOW(NAMES(I));",
	"    END;",
	"SHOW: PROCEDURE(S);",
	"    DECLARE S CHARACTER(*) VARYING;",
	"    BEGIN;",
	"        PUT SKIP LIST(S, X);",
	"    END;",
	"END SHOW;",
	"END SHAPES;",
}

// compileShapes compiles shapes with /SHOW=MAP and /CROSS_REFERENCE as
// asked, and the psects given, the listing without its source lines.
func compileShapes(t *testing.T, cross bool, psects []listing.Psect, program []string) string {
	t.Helper()

	result := pli.Compile(pli.Options{
		Version: "1.0-1", Compiled: compiled, List: true, Show: listing.Show{Map: true}, CrossReference: cross,
		CommandLine: "PLI/LIST SHAPES",
	}, []pli.File{{Spec: "SHAPES.PLI", Name: "SHAPES", Lines: program}})

	return strings.Join(body(result.MakeListing(pli.Assembly{Psects: psects})), "\n")
}

// TestStorageMap checks the storage map: each block's names with their
// storage, size, line, and attributes, a structure's members under it;
// the psect synopsis; the definition map; the command line.
func TestStorageMap(t *testing.T) {
	t.Parallel()

	text := compileShapes(t, false, []listing.Psect{{Name: "$CODE", Size: 315, Attributes: "PIC"}}, shapes)

	for _, part := range []string{
		"Procedure SHAPES, on line 1\n\n  Identifier Name",
		"  POINT                            static          5 by     2  structure\n" +
			"    X                                              4 by     3  offset 0 by, fixed binary(31)\n" +
			"    FLAGS                                          3 bi     4  offset 4 by, bit(3) unaligned\n" +
			"  NAMES                            automatic      36 by     5  dimension(1:3), character(10) varying, initial\n" +
			"  I                                automatic       2 by     6  fixed binary(15)\n" +
			"  SHOW                             constant                10  entry",
		"Internal procedure SHOW, on line 10",
		"  S                                parameter               11  character(*) varying",
		"Begin block BEGIN%12, on line 12",
		"  $CODE                           315 bytes           PIC",
		"      1  SHAPES\n     10    SHOW\n     12      BEGIN%12",
		"COMMAND LINE\n\n  PLI/LIST SHAPES",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("the map has no\n%s\nin\n%s", part, text)
		}
	}

	if strings.Contains(text, "Cross reference") || strings.Contains(text, "PROCEDURE OPTIONS") {
		t.Errorf("the map without /CROSS_REFERENCE or SOURCE is\n%s", text)
	}
}

// TestSizedStructureMap: a structure whose members' sizes are found when
// its block starts has no constant size, and a name after such a member
// is counted from that member's end, where it is.
func TestSizedStructureMap(t *testing.T) {
	t.Parallel()

	text := compileShapes(t, false, nil, []string{
		"SIZED: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE N FIXED BINARY(31) INITIAL(3);",
		"    CALL WORK;",
		"WORK: PROCEDURE;",
		"    DECLARE 1 S, 2 HEAD FIXED BINARY(31), 2 MID(N) FIXED BINARY(15),",
		"              2 TAIL CHARACTER(2), 2 NAME CHARACTER(N), 2 LAST FIXED BINARY(15);",
		"    S.HEAD = 1; S.TAIL = 'tt'; S.NAME = 'n'; S.LAST = 2; S.MID(1) = 3;",
		"END WORK;",
		"END SIZED;",
	})

	for _, part := range []string{
		"  S                                automatic                5  structure\n" +
			"    HEAD                                           4 by     5  offset 0 by, fixed binary(31)\n" +
			"    MID                                                     5  offset 4 by, dimension(variable), fixed binary(15)\n" +
			"    TAIL                                           2 by     6  offset 0 by after MID, character(2)\n" +
			"    NAME                                                    6  offset 2 by after MID, character(*)\n" +
			"    LAST                                           2 by     6  offset 0 by after NAME, fixed binary(15)",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("the map has no\n%s\nin\n%s", part, text)
		}
	}
}

// TestCrossReference checks the cross reference: each block's names in
// order, a structure's members after it, D where declared, A where
// assigned, a CALL's entry once; an empty block has none; and after an
// error there is a cross reference but no map.
func TestCrossReference(t *testing.T) {
	t.Parallel()

	text := compileShapes(t, true, nil, shapes)

	for _, part := range []string{
		"Cross reference for Procedure SHAPES, on line 1  (D declared, A assigned, a blank is used)\n\n" +
			"  I       variable         6D   7A   8    8\n" +
			"  NAMES   variable         5D   8\n" +
			"  POINT   variable         2D   8\n" +
			"  X       member of POINT  3D   8A   13\n" +
			"  FLAGS   member of POINT  4D\n" +
			"  SHOW    entry            10D  8",
		"Cross reference for Internal procedure SHOW, on line 10  (D declared, A assigned, a blank is used)\n\n" +
			"  S   variable  11D  13",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("the cross reference has no\n%s\nin\n%s", part, text)
		}
	}

	if strings.Contains(text, "Cross reference for Begin block") || strings.Contains(text, "PSECT SYNOPSIS") {
		t.Errorf("an empty block's cross reference, or a synopsis without psects:\n%s", text)
	}

	broken := append([]string{}, shapes...)
	broken[7] = "        POINT.X = I; CALL SHOW(NAMES(I)); GOTO NOWHERE;"

	text = compileShapes(t, true, nil, broken)
	if strings.Contains(text, "Identifier Name") || !strings.Contains(text, "Cross reference for Procedure SHAPES") {
		t.Errorf("after an error the listing ends\n%s", text)
	}
}

// machineListing compiles a program with /MACHINE_CODE placed as given,
// the code's offsets all 0 and each line's bytes one 01.
func machineListing(t *testing.T, place string, program ...string) []string {
	t.Helper()

	result := pli.Compile(pli.Options{
		Version: "1.0-1", Compiled: compiled, List: true, Show: listing.DefaultShow(), MachineCode: place,
	}, []pli.File{{Spec: "M.PLI", Name: "M", Lines: program}})

	return body(result.MakeListing(pli.Assembly{Code: func(int) (uint32, []byte, bool) { return 0, []byte{1}, true }}))
}

// TestMachineCode checks /MACHINE_CODE: interspersed, a line's code under
// it (a begin block's under its own lines); %NOLIST_MACHINE hiding the
// code of the lines after it; AFTER putting it all after the source, under
// each line's number.
func TestMachineCode(t *testing.T) {
	t.Parallel()

	program := []string{
		"M: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE I FIXED BINARY(31);",
		"    I = 5;",
		"    BEGIN;",
		"        I = 6;",
		"    END;",
		"    %NOLIST_MACHINE;",
		"    I = 7;",
		"END M;",
	}

	got := machineListing(t, listing.MachineInterspersed, program...)
	text := strings.Join(got, "\n")

	// after is the line after the one that is line.
	after := func(line string) string {
		for i, l := range got[:len(got)-1] {
			if l == line {
				return got[i+1]
			}
		}

		return ""
	}

	for line, code := range map[string]string{"    3   1        I = 5;": "MOVL    #5,", "    5   2            I = 6;": "MOVL    M.BEGIN$4.$LINK(FP),R0"} {
		if next := after(line); !strings.HasPrefix(next, "             00000000  01  ") || !strings.Contains(next, code) {
			t.Errorf("the line after %q is %q, in\n%s", line, next, text)
		}
	}

	if strings.Contains(text, "#7,") {
		t.Errorf("%%NOLIST_MACHINE's line's code is listed:\n%s", text)
	}

	got = machineListing(t, listing.MachineAfter, program...)
	text = strings.Join(got, "\n")

	if i, j := strings.Index(text, "END M;"), strings.Index(text, "MACHINE CODE\n\n    1\n"); i < 0 || j < i ||
		strings.Contains(text[:j], "MOVL    #5,") || strings.Contains(text, "#7,") {
		t.Errorf("AFTER's code isn't after the source:\n%s", text)
	}
}

// TestPageLength checks a page's length: 60 lines by default (LIB$LP_LINES
// less six, so a page prints on one sheet of the DEFAULT form), or what
// Options.PageLines gives, the heading's three lines included.
func TestPageLength(t *testing.T) {
	t.Parallel()

	program := []string{"METRIC: PROCEDURE OPTIONS(MAIN);"}
	for range 200 {
		program = append(program, "    /* a comment */")
	}

	program = append(program, "END METRIC;")

	for _, tc := range []struct{ pageLines, want int }{{0, 60}, {66, 66}, {40, 40}} {
		result := pli.Compile(pli.Options{
			Version: "1.0-1", Compiled: compiled, List: true, Show: listing.DefaultShow(), PageLines: tc.pageLines,
		}, []pli.File{{Spec: "DUA0:[WORK]METRIC.PLI;1", Name: "METRIC", Lines: program, Revised: compiled}})
		out := result.MakeListing(pli.Assembly{})

		// The source pages: every page but the last, which may be short,
		// is full, up to the first page after the source (the statistics).
		var pages []int

		for i, start := 1, 0; i <= len(out); i++ {
			if i == len(out) || strings.HasPrefix(out[i], "\f") {
				pages = append(pages, i-start)
				start = i
			}
		}

		if len(pages) < 4 || pages[0] != tc.want || pages[1] != tc.want {
			t.Errorf("PageLines %d: pages of %v lines, want the first two %d", tc.pageLines, pages, tc.want)
		}

		for i, n := range pages {
			if n > tc.want {
				t.Errorf("PageLines %d: page %d has %d lines", tc.pageLines, i+1, n)
			}
		}
	}
}
