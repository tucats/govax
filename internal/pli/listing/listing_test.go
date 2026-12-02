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

	return result.Listing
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
