package dcl

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The model's CLD features, part 2 (docs/planning/PHASE-142 - DCL API
// support.md, subtask 4): DISALLOW expressions, keywords with values of
// their own and keyword paths, and CLD's value types, each through the
// grammar's own form for it (Decision 3's table).

const cldModel2Grammar = `grammar t

! The CDU manual's COLOR examples (1.4.4.1): a keyword named alone, and
! one two types share, named by its keyword path.
verb color
    qualifier red/type=red_amount/optional_value
    qualifier blue
    qualifier green/type=green_amount/optional_value
    disallow red and green.all
    disallow green and red.all
    disallow blue and half

type red_amount
    keyword all
    keyword mixed

type green_amount
    keyword all
    keyword half

! The operators, their precedence, and NOT's view of a default.
verb ops
    qualifier fast
    qualifier slow
    qualifier still
    qualifier dflt/present
    qualifier ng
    qualifier one
    qualifier two
    disallow fast and (slow or still)
    disallow neg ng and one
    disallow not dflt and two

! The CDU manual's TEST: a local qualifier counts wherever it stands.
verb test
    parameter p1
    parameter p2
    qualifier qual1
    qualifier qual2/placement=local
    qualifier qual3/placement=local
    disallow p1 and qual1
    disallow qual2 and qual3

! Keywords with values: the CDU manual's NEWCOMMAND (1.4.4.1).
verb newcommand
    parameter what/type=ptype
    qualifier qual1/type=range/list
    qualifier qual2/type=range/list
    qualifier qual3
    qualifier one/type=range
    disallow qual1.start and qual3

type range
    keyword start/type=$number/nonegatable
    keyword end/type=$number/required
    keyword step/type=$any/default="1"
    keyword mode/type=modes/list
    keyword names/type=$any/list
    keyword flag/negatable

type modes
    keyword fast/present
    keyword slow
    keyword depth/type=$number

type ptype
    keyword size/type=$number
    keyword kind/syntax=nc_kind

syntax nc_kind
    parameter what/type=ptype
    qualifier small

verb nclist
    parameter what/type=ptype/list

! A definition path from a syntax back to its verb's entity.
verb file
    qualifier bills/syntax=file_bills
    qualifier receipts
syntax file_bills/inherit
    qualifier notes
    disallow <file>receipts and notes

! The grammar's "NOX" is NEG X, unless the entry has a NOX of its own.
verb neg
    qualifier node
    qualifier de
    qualifier x
    disallow node and x
    disallow nox and de

! CLD's value types.
verb types
    qualifier num/type=$number
    qualifier quoted/type=$quoted_string
    qualifier quotes/type=$quoted_string/list
    qualifier paren/type=$parenthesized_value
    qualifier when/type=$datetime
    qualifier delta/type=$deltatime
    qualifier expr/type=$dcl_expression
    qualifier text/type=$any
`

func cldModel2(t *testing.T) *Grammar {
	t.Helper()

	g, err := ParseGrammar(cldModel2Grammar)
	if err != nil {
		t.Fatalf("ParseGrammar: %v", err)
	}

	return g
}

// given reports whether r's command gives the entity path names (as
// DISALLOW sees it), negated or not, in the entry the parse ended in.
func given(t *testing.T, r *Result, path string, negated bool) bool {
	t.Helper()

	found := r.entry.findEntities(upcase(path))
	if len(found) != 1 {
		t.Fatalf("%s names %d entities", path, len(found))
	}

	_, ok := r.given(found[0], negated)

	return ok
}

// keywordValue is the value of the keyword path names below entity's
// value in r: the matchedValue of its last keyword's own value.
func keywordValue(r *Result, entity string, path ...string) *matchedValue {
	v := r.values[upcase(entity)]

	for _, name := range path {
		if v == nil {
			return nil
		}

		var next *matchedValue

		for _, k := range v.keys {
			if k.Str == upcase(name) {
				next = k.sub
			}
		}

		v = next
	}

	return v
}

func TestCLDDisallowKeywordPaths(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	for _, line := range []string{"COLOR/RED/GREEN=ALL", "COLOR/GREEN/RED=ALL", "COLOR/BLUE/GREEN=HALF", "COLOR/RED=MIXED/GREEN=ALL"} {
		_, err := g.Parse(line)
		wantStatus(t, err, vmserrors.CLI_CONFLICT, line)
	}

	for _, line := range []string{"COLOR/RED/GREEN=HALF", "COLOR/RED=MIXED/GREEN", "COLOR/BLUE/GREEN=ALL", "COLOR/BLUE/RED=ALL"} {
		if _, err := g.Parse(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}

	// The refusal names the first entity that made it true.
	_, err := g.Parse("COLOR/RED/GREEN=ALL")
	if got := err.Error(); !strings.Contains(got, `\RED\`) {
		t.Errorf("message %q", got)
	}
}

func TestCLDDisallowOperators(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	refused := []string{
		"OPS/FAST/SLOW", "OPS/STILL/FAST", // AND over a parenthesized OR
		"OPS/NONG/ONE", // NEG
		"OPS/NODFLT/TWO", "OPS/TWO",
	}
	for _, line := range refused {
		if _, err := g.Parse(line); err == nil {
			t.Errorf("%s: accepted", line)
		}
	}

	accepted := []string{
		"OPS/FAST", "OPS/SLOW/STILL",
		"OPS/NG/ONE",   // NEG X is false for /X
		"OPS/DFLT/TWO", // NOT DFLT is false only when DFLT is given
	}
	for _, line := range accepted {
		if _, err := g.Parse(line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}

	// A default counts as absent: NOT DFLT is true when DFLT is there
	// only by default, which with one other entity is CLI$_CONFLICT.
	_, err := g.Parse("OPS/TWO")
	wantStatus(t, err, vmserrors.CLI_CONFLICT, "OPS/TWO")
}

func TestCLDDisallowLocalAnywhere(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	for _, line := range []string{"TEST A B/QUAL1", "TEST A/QUAL2 B/QUAL3", "TEST A/QUAL3/QUAL2 B"} {
		_, err := g.Parse(line)
		wantStatus(t, err, vmserrors.CLI_CONFLICT, line)
	}

	if _, err := g.Parse("TEST A/QUAL2 B/QUAL2"); err != nil {
		t.Errorf("TEST A/QUAL2 B/QUAL2: %v", err)
	}
}

func TestCLDDisallowDefinitionPath(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	// FILE_BILLS has qualifiers of its own, so a /RECEIPTS before /BILLS
	// is dropped (CLI$_IGNQUAL, Part B's B.4) and the DISALLOW, whose
	// <FILE>RECEIPTS is then absent, is false. (A definition path that
	// refuses is the probe's D15, in cld_test.go.)
	r, err := g.Parse("FILE/RECEIPTS/BILLS/NOTES")
	if err != nil || r.Present("RECEIPTS") || len(r.Info) != 1 {
		t.Errorf("FILE/RECEIPTS/BILLS/NOTES: %v", err)
	}

	if _, err := g.Parse("FILE/BILLS/NOTES"); err != nil {
		t.Errorf("FILE/BILLS/NOTES: %v", err)
	}
}

func TestCLDDisallowNoPrefix(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	// NODE is the entry's own; NOX, which it doesn't have, is NEG X.
	_, err := g.Parse("NEG/NODE/X")
	wantStatus(t, err, vmserrors.CLI_CONFLICT, "NEG/NODE/X")

	_, err = g.Parse("NEG/NOX/DE")
	wantStatus(t, err, vmserrors.CLI_CONFLICT, "NEG/NOX/DE")

	if _, err := g.Parse("NEG/X/DE"); err != nil {
		t.Errorf("NEG/X/DE: %v", err)
	}
}

func TestCLDDisallowConflict(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	_, err := g.Parse("COLOR/RED/GREEN=ALL")
	wantStatus(t, err, vmserrors.CLI_CONFLICT, "a CLD table's DISALLOW")
}

// TestDisallowConflict: a DISALLOW in the grammar's dialect refuses as a
// CLD's does, CLI$_CONFLICT naming the expression's first true entity
// (REPLY's /SHUTDOWN with /URGENT, as VMS V7.1 named \SHUTDOWN\:
// testdata/mu151, case O08; MOUNT's \SYSTEM\ for /GROUP/SYSTEM,
// testdata/dcl211's C02). A DISALLOW takes no switch.
func TestDisallowConflict(t *testing.T) {
	t.Parallel()

	g, err := ParseGrammar("grammar g\nverb say\nqualifier urgent\nqualifier shutdown\ndisallow shutdown and urgent\n" +
		"verb mnt\nqualifier system\nqualifier group\nqualifier share\ndisallow any2(system, group, share)\n")
	if err != nil {
		t.Fatalf("ParseGrammar: %v", err)
	}

	for _, tc := range []struct{ line, segment string }{
		{"SAY/URGENT/SHUTDOWN", `\SHUTDOWN\`},
		{"MNT/SYSTEM/GROUP", `\SYSTEM\`},
		{"MNT/GROUP/SYSTEM", `\SYSTEM\`},
		{"MNT/SHARE/GROUP/SYS", `\SYS\`},
		{"MNT/SHARE/GROUP", `\GROUP\`},
	} {
		_, err = g.Parse(tc.line)
		wantStatus(t, err, vmserrors.CLI_CONFLICT, tc.line)

		if err == nil || !strings.Contains(err.Error(), tc.segment) {
			t.Errorf("%s: %v; want the segment %s", tc.line, err, tc.segment)
		}
	}

	if _, err := ParseGrammar("grammar g\nverb say\nqualifier a\nqualifier b\ndisallow a and b /other\n"); err == nil {
		t.Error("disallow /OTHER: no error")
	}
}

// TestResultLast: which of several qualifiers the line gave last.
func TestResultLast(t *testing.T) {
	t.Parallel()

	g, err := ParseGrammar("grammar g\nverb def\nqualifier process\nqualifier job\nqualifier table/type=$any\nqualifier log/default\n")
	if err != nil {
		t.Fatalf("ParseGrammar: %v", err)
	}

	for _, tc := range []struct{ line, want string }{
		{"DEF", ""},
		{"DEF/PROCESS", "PROCESS"},
		{"DEF/PROCESS/JOB", "JOB"},
		{"DEF/JOB/PROCESS", "PROCESS"},
		{"DEF/TABLE=LNM$JOB/PROCESS", "PROCESS"},
		{"DEF/PROCESS/LOG/TABLE=X", "TABLE"},
	} {
		r, err := g.Parse(tc.line)
		if err != nil {
			t.Fatalf("%s: %v", tc.line, err)
		}

		if got := r.Last("PROCESS", "JOB", "TABLE"); got != tc.want {
			t.Errorf("%s: Last is %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestCLDDisallowGrammarErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		disallow string
		status   uint32
	}{
		{"a and", vmserrors.CLI_BADDISALLOW},
		{"a b", vmserrors.CLI_BADDISALLOW},
		{"(a and b", vmserrors.CLI_BADDISALLOW},
		{"neg (a)", vmserrors.CLI_BADDISALLOW},
		{"any2(a)", vmserrors.CLI_BADDISALLOW},
		{"<v a", vmserrors.CLI_BADDISALLOW},
		{"a and zz", vmserrors.CLI_DISALLOWNOTFOUND},
		{"<nosuch>a and b", vmserrors.CLI_DISALLOWNOTFOUND},
		{"a and all", vmserrors.CLI_DISALLOWAMBIGUOUS}, // A.ALL and B.ALL
		{"a.all and b.all", 0},
		{"not a or neg b and any2(a, b.all, c)", 0},
	}

	for _, c := range cases {
		src := "grammar g\nverb v\n    qualifier a/type=k\n    qualifier b/type=k\n    qualifier c\n" +
			"    disallow " + c.disallow + "\ntype k\n    keyword all\n"

		_, err := ParseGrammar(src)

		switch {
		case c.status == 0 && err != nil:
			t.Errorf("%s: %v", c.disallow, err)
		case c.status != 0:
			wantStatus(t, err, c.status, c.disallow)
		}
	}
}

func TestCLDKeywordValues(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	r := mustParse(t, g, "NEWCOMMAND/QUAL1=(START=5,END=10)/QUAL2=(START=2,END=%X10)")

	if v := keywordValue(r, "QUAL1", "START"); v == nil || v.str != "5" {
		t.Errorf("QUAL1.START = %+v", v)
	}

	if v := keywordValue(r, "QUAL2", "END"); v == nil || v.str != "16" || v.i != 16 {
		t.Errorf("QUAL2.END = %+v", v)
	}

	// A keyword path names one keyword where its name alone is two.
	if !given(t, r, "qual1.start", false) || !given(t, r, "qual2.end", false) || given(t, r, "qual1.step", false) {
		t.Error("keyword paths")
	}

	if found := r.entry.findEntities("START"); len(found) != 3 {
		t.Errorf("START names %d entities, want QUAL1's, QUAL2's, and ONE's", len(found))
	}

	// The keywords are still the qualifier's list.
	if got := r.List("QUAL1"); len(got) != 2 || got[0] != "START" || got[1] != "END" {
		t.Errorf("List(QUAL1) = %v", got)
	}

	_, err := g.Parse("NEWCOMMAND/QUAL1=(START=1)/QUAL3")
	wantStatus(t, err, vmserrors.CLI_CONFLICT, "QUAL1.START with QUAL3")

	if _, err := g.Parse("NEWCOMMAND/QUAL2=START=1/QUAL3"); err != nil {
		t.Errorf("QUAL2.START with QUAL3: %v", err)
	}
}

func TestCLDKeywordValueDefaults(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	// STEP has a default value; MODE's default is its type's default
	// keyword; both are there by default, which a path doesn't count.
	r := mustParse(t, g, "NEWCOMMAND/ONE=STEP")
	if v := keywordValue(r, "ONE", "STEP"); v == nil || v.str != "1" || !v.defaulted {
		t.Errorf("ONE.STEP = %+v", v)
	}

	r = mustParse(t, g, "NEWCOMMAND/ONE=MODE")
	if !given(t, r, "one.mode", false) || given(t, r, "one.mode.fast", false) {
		t.Error("ONE.MODE given, its default FAST not")
	}

	if v := keywordValue(r, "ONE", "MODE"); v == nil || len(v.keys) != 1 || v.keys[0].Str != "FAST" {
		t.Errorf("ONE.MODE's value %+v", v)
	}

	// Nested: a keyword's value is keywords of another type, which take
	// values too.
	r = mustParse(t, g, "NEWCOMMAND/ONE=MODE=(SLOW,DEPTH=3)")
	if v := keywordValue(r, "ONE", "MODE", "DEPTH"); v == nil || v.str != "3" {
		t.Errorf("ONE.MODE.DEPTH = %+v", v)
	}

	if !given(t, r, "one.mode.slow", false) || !given(t, r, "one.mode.depth", false) {
		t.Error("MODE.SLOW and ONE.MODE.DEPTH")
	}

	// A list value, one value in parentheses, and a negated keyword.
	if r := mustParse(t, g, "NEWCOMMAND/QUAL1=(STEP=(5),END=1)"); keywordValue(r, "QUAL1", "STEP").str != "5" {
		t.Errorf("QUAL1.STEP = %+v", keywordValue(r, "QUAL1", "STEP"))
	}

	r = mustParse(t, g, "NEWCOMMAND/ONE=NAMES=(a,b)")
	if v := keywordValue(r, "ONE", "NAMES"); v == nil || len(v.list) != 2 || v.list[1] != "B" {
		t.Errorf("ONE.NAMES = %+v", v)
	}

	r = mustParse(t, g, "NEWCOMMAND/QUAL1=(NOFLAG,START=1)")
	if !given(t, r, "qual1.flag", true) || given(t, r, "qual1.flag", false) {
		t.Error("QUAL1.FLAG negated")
	}
}

func TestCLDKeywordValueErrors(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	cases := []struct {
		line   string
		status uint32
	}{
		{"NEWCOMMAND/ONE=END", vmserrors.CLI_VALREQ},             // a required value left out
		{"NEWCOMMAND/ONE=FLAG=3", vmserrors.CLI_NOVALU},          // a value for a keyword without one
		{"NEWCOMMAND/ONE=(START=1,END=2)", vmserrors.CLI_ONEVAL}, // a list for one
		{"NEWCOMMAND/ONE=START=X", vmserrors.CLI_NUMBER},
		{"NEWCOMMAND/ONE=(START=1", vmserrors.CLI_NEEDPAREN},
		{"NEWCOMMAND/ONE=BOGUS", vmserrors.CLI_UNRECOGNIZED},
		{"NEWCOMMAND/ONE=NOSTART", vmserrors.CLI_NONEGATE},
		{"NEWCOMMAND/ONE=MODE=(SLOW,DEPTH=1)/QUAL1=(START=1,START=2)/ONE=STEP=(A,B)", vmserrors.CLI_ONEVAL},
	}

	for _, c := range cases {
		_, err := g.Parse(c.line)
		wantStatus(t, err, c.status, c.line)
	}
}

func TestCLDKeywordValueParameters(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	r := mustParse(t, g, "NCLIST SIZE=4,SIZE=%O10")
	if got := r.List("WHAT"); len(got) != 2 || got[0] != "SIZE" {
		t.Errorf("WHAT = %v", got)
	}

	if v := r.values["WHAT"]; len(v.keys) != 2 || v.keys[1].sub.str != "8" {
		t.Errorf("WHAT's keywords %+v", v.keys)
	}

	// A keyword with a syntax still changes to it.
	r = mustParse(t, g, "NEWCOMMAND KIND SIZE=2/SMALL")
	if r.Active != "NC_KIND" || !r.Present("SMALL") {
		t.Errorf("active %s, SMALL %v", r.Active, r.Present("SMALL"))
	}

	if v := keywordValue(r, "WHAT", "SIZE"); v == nil || v.str != "2" {
		t.Errorf("NC_KIND's WHAT.SIZE = %+v", v)
	}
}

func TestCLDValueTypes(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	cases := []struct{ line, entity, want string }{
		{"TYPES/NUM=42", "NUM", "42"},
		{"TYPES/NUM=%X1F", "NUM", "31"},
		{"TYPES/NUM=%O17", "NUM", "15"},
		{"TYPES/NUM=-%D9", "NUM", "-9"},
		{`TYPES/QUOTED="a ""b"" c"`, "QUOTED", `"a ""b"" c"`},
		{"TYPES/PAREN=(a, (b) ,\")\")", "PAREN", `(A, (B) ,")")`},
		// A delta time's fields as typed, the missing ones filled (VMS
		// 7.1: "0:10" was "0 0:10:00.00", the probe's T13).
		{"TYPES/DELTA=3-4", "DELTA", "3 4:00:00.00"},
		{"TYPES/DELTA=12:5:1.5", "DELTA", "0 12:5:1.5"},
		{"TYPES/DELTA=0:10", "DELTA", "0 0:10:00.00"},
		{"TYPES/DELTA=1-", "DELTA", "1 0:00:00.00"}, // round 2's R02
		// Without its quotation marks or parentheses, a plain value (T23,
		// T25).
		{"TYPES/QUOTED=abc", "QUOTED", "ABC"},
		{"TYPES/PAREN=abc", "PAREN", "ABC"},
		{"TYPES/WHEN=today", "WHEN", "TODAY"}, // kept as typed without a ParseTime
		{"TYPES/EXPR=1+2", "EXPR", "1+2"},     // and without an Evaluate
	}

	for _, c := range cases {
		r, err := g.Parse(c.line)
		if err != nil {
			t.Errorf("%s: %v", c.line, err)

			continue
		}

		if got := r.String(c.entity); got != c.want {
			t.Errorf("%s: %s = %q, want %q", c.line, c.entity, got, c.want)
		}
	}

	if r := mustParse(t, g, "TYPES/NUM=%X10"); r.Int("NUM") != 16 {
		t.Errorf("Int(NUM) = %d", r.Int("NUM"))
	}

	if r := mustParse(t, g, `TYPES/QUOTES=("a,b","c")/TEXT=x`); len(r.List("QUOTES")) != 2 || r.List("QUOTES")[0] != `"a,b"` {
		t.Errorf("QUOTES = %v", r.List("QUOTES"))
	}

	errs := []struct {
		line   string
		status uint32
	}{
		{"TYPES/NUM=12X", vmserrors.CLI_NUMBER},
		{"TYPES/NUM=%Z12", vmserrors.CLI_NUMBER},
		{"TYPES/NUM=1+2", vmserrors.CLI_PARMDEL}, // T06
		{`TYPES/QUOTED="abc`, vmserrors.CLI_UNTERMSTR},
		{"TYPES/PAREN=(abc", vmserrors.CLI_NOPAREN},
		{"TYPES/DELTA=X", vmserrors.CLI_IVDTIME}, // T14
		{"TYPES/DELTA=10000-0", vmserrors.CLI_IVDTIME},
		{"TYPES/DELTA=1-25:00", vmserrors.CLI_IVDTIME},
		{"TYPES/DELTA=1:2.5", vmserrors.CLI_IVDTIME},
	}

	for _, e := range errs {
		_, err := g.Parse(e.line)
		wantStatus(t, err, e.status, e.line)
	}
}

func TestCLDValueTypesConverted(t *testing.T) {
	t.Parallel()

	g := cldModel2(t)

	when := vmsdef.Time(time.Date(2026, time.October, 9, 14, 23, 45, 120_000_000, time.UTC))

	opts := ParseOptions{
		ParseTime: func(text string) (uint64, bool) { return when, text == "TODAY+14:23:45.12" },
		Evaluate: func(text string) (string, error) {
			if text == "1+2" {
				return "3", nil
			}

			return "", errors.New("bad expression")
		},
	}

	r, err := g.ParseWith("TYPES/WHEN=today+14:23:45.12/EXPR=1+2", opts)
	if err != nil {
		t.Fatal(err)
	}

	if r.String("WHEN") != "9-OCT-2026 14:23:45.12" || r.String("EXPR") != "3" {
		t.Errorf("WHEN %q, EXPR %q", r.String("WHEN"), r.String("EXPR"))
	}

	_, err = g.ParseWith("TYPES/WHEN=yesterday", opts)
	wantStatus(t, err, vmserrors.CLI_IVATIME, "an absolute time ParseTime can't read")

	if _, err = g.ParseWith("TYPES/EXPR=1+", opts); err == nil {
		t.Error("an expression Evaluate refuses: no error")
	}
}

func TestKeywordValueSwitches(t *testing.T) {
	t.Parallel()

	bad := []string{
		"keyword k/list",
		"keyword k/required",
		"keyword k/default=3",
		"keyword k/type=$number/required/default=3",
		"keyword k/type=$number/value",
	}

	for _, kw := range bad {
		if _, err := ParseGrammar("grammar g\nverb v\ntype t\n    " + kw + "\n"); err == nil {
			t.Errorf("%s: no error", kw)
		}
	}

	_, err := ParseGrammar("grammar g\nverb v\n    qualifier q/type=t\ntype t\n    keyword k/type=nosuch\n")
	wantStatus(t, err, vmserrors.CLI_TYPENOTFOUND, "a keyword's value of an unknown type")
}

// TestDateTimeDefaultConverted: a $DATETIME qualifier given without a
// value takes its default converted to the absolute time it names, as a
// value typed is, wherever the qualifier is put (after the verb, or
// after a parameter); a default ParseTime can't read is kept as written.
func TestDateTimeDefaultConverted(t *testing.T) {
	t.Parallel()

	g, err := ParseGrammar(`grammar t
    verb list
        parameter files/type=$file/list
        qualifier since/type=$datetime/default=TODAY
        qualifier before/type=$datetime/default=SOON
end`)
	if err != nil {
		t.Fatal(err)
	}

	when := vmsdef.Time(time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC))
	opts := ParseOptions{ParseTime: func(text string) (uint64, bool) { return when, text == "TODAY" }}

	for _, line := range []string{"LIST/SINCE A.TXT", "LIST A.TXT/SINCE"} {
		r, err := g.ParseWith(line, opts)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if got := r.String("SINCE"); got != "7-DEC-2026 00:00:00.00" {
			t.Errorf("%s: SINCE %q, want the absolute time", line, got)
		}
	}

	r, err := g.ParseWith("LIST/BEFORE A.TXT", opts)
	if err != nil || r.String("BEFORE") != "SOON" {
		t.Errorf("a default ParseTime refuses: %v, BEFORE %q", err, r.String("BEFORE"))
	}
}

// TestValuedListSegment: CLI$_ONEVAL's segment for a list of keywords
// given a qualifier that takes one keyword: from the second keyword's
// value on ("\1)\" for SET MAGTAPE/SKIP=(FILES:1,BLOCK:1), VMS 7.1's in
// testdata/mag202's K04), from the second keyword on when it has none.
func TestValuedListSegment(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ s, want string }{
		{"(FILES:1,BLOCK:1)", "1)"},
		{"(START=1,END=2)", "2)"},
		{"(A,B)", "B)"},
		{"(A,B:2,C)", "2,C)"},
		{"FILES:1", "SKIP"},
	} {
		if got := valuedListSegment(c.s, "SKIP"); got != c.want {
			t.Errorf("valuedListSegment(%q) = %q, want %q", c.s, got, c.want)
		}
	}
}
