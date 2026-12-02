package sema

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/diag"
	"github.com/tucats/govax/internal/fortran/lex"
	"github.com/tucats/govax/internal/fortran/parse"
	"github.com/tucats/govax/internal/fortran/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// update rewrites the golden files from what semantic analysis
// produces: go test ./internal/fortran/sema -update. Review the diff
// before committing it.
var update = flag.Bool("update", false, "rewrite the golden .sema files")

// analyzeLines runs the first four passes over lines as the fixed-format
// file spec, a main program without PROGRAM being named T$MAIN.
func analyzeLines(t *testing.T, spec string, lines ...string) (*Program, []diag.Message) {
	t.Helper()

	var messages diag.List

	program := source.Read(source.Form{}, &source.File{Spec: spec, Lines: lines}, nil, &messages)
	file := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
	prog := Analyze(file, "T$MAIN", Options{}, &messages)

	return prog, messages.Messages()
}

// TestKeyListLimit holds OPEN's KEY= to the manual's 85 keys (section 9.1.15),
// on continuation lines, since so many keys don't fit on one.
func TestKeyListLimit(t *testing.T) {
	for n, want := range map[int]string{85: "", 86: "KEYLISTLONG"} {
		lines := []string{"      OPEN (1, KEY=(1:2"}
		for i := 1; i < n; i += 15 {
			count := min(15, n-i)
			lines = append(lines, "     1"+strings.Repeat(",1:2", count))
		}

		lines = append(lines, "     1))", "      END")

		var got string

		_, ms := analyzeLines(t, "T.FOR", lines...)
		for _, m := range ms {
			got += m.Ident
		}

		if got != want {
			t.Errorf("%d keys: got %q, want %q", n, got, want)
		}
	}
}

// TestGolden analyzes each program in testdata and compares its dump
// and messages with the .sema file beside it.
func TestGolden(t *testing.T) {
	sources, err := filepath.Glob(filepath.Join("testdata", "*.for"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no programs in testdata: %v", err)
	}

	for _, src := range sources {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}

		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		prog, ms := analyzeLines(t, strings.ToUpper(filepath.Base(src)), lines...)

		var b strings.Builder

		b.WriteString(Dump(prog))

		for _, m := range ms {
			b.WriteString("\n" + m.String() + "\n")
		}

		golden := strings.TrimSuffix(src, ".for") + ".sema"

		if *update {
			if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
				t.Fatal(err)
			}

			continue
		}

		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatalf("%v (run with -update to write it)", err)
		}

		if b.String() != string(want) {
			t.Errorf("%s:\n%s\nwant:\n%s", src, b.String(), want)
		}
	}
}

// TestErrors checks each of semantic analysis's messages: each case is a
// program (the statements of a main program, in fixed form, unless the
// case gives its own header) and the messages it gets, each as
// IDENT@line:column.
// structS is lines with the structure S declared before them, in lines 1
// to 7: INTEGER A, B(3); CHARACTER*4 C; and T(2), a nested structure of a
// REAL X.
func structS(lines ...string) []string {
	return append([]string{"STRUCTURE /S/", "INTEGER A, B(3)", "CHARACTER*4 C", "STRUCTURE T(2)", "REAL X",
		"END STRUCTURE", "END STRUCTURE"}, lines...)
}

// structF90 is a structure /F/ whose one field declaration is decl, and a
// record of it.
func structF90(decl string) []string {
	return []string{"STRUCTURE /F/", decl, "END STRUCTURE", "RECORD /F/ R", "R.V = 1", "END"}
}

// recordArgs is a program that passes arg, in a unit with a record R of the
// fields first and second, to a dummy record of the fields third and fourth.
func recordArgs(first, second, third, fourth, arg string) []string {
	return []string{"STRUCTURE /S/", first, second, "END STRUCTURE", "RECORD /S/ R", "CALL Y(" + arg + ")", "END",
		"SUBROUTINE Y(Q)", "STRUCTURE /P/", third, fourth, "END STRUCTURE", "RECORD /P/ Q", "END"}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		// Fortran 90's array forms, read by the parser (Phase 102, subtask 2):
		// a substring is still one, and the rest is NOTIMPL.
		{"a substring through a triplet", []string{"CHARACTER*8 C", "C(2:3) = C(1:2)", "PRINT *, C(:4), C(5:)", "END"}, ""},
		{"a substring of an element", []string{"CHARACTER*8 C(3)", "C(1)(2:3) = 'AB'", "END"}, ""},
		{"a substring read", []string{"CHARACTER*8 C", "READ *, C(1:2)", "END"}, ""},
		{"a substring with a stride", []string{"CHARACTER*8 C", "C(1:4:2) = 'AB'", "END"}, "NOTARRAY@2:7"},
		{"a section", []string{"DIMENSION A(10)", "A(1:5) = 0", "END"}, ""},
		{"a section's value", []string{"DIMENSION A(10)", "X = A(:)", "END"}, "NOTSCALAR@2:11"},
		{"a section with a stride", []string{"DIMENSION A(10,10)", "X = A(1:10:2, J)", "END"}, "NOTSCALAR@2:11"},
		{"a triplet to a function", []string{"X = F(1, 2:3)", "END"}, "NOTIMPL@1:16"},
		{"an array constructor", []string{"X = SUM((/ 1.0, 2.0 /))", "END"}, ""},
		{"WHERE", []string{"DIMENSION A(3)", "WHERE (A .GT. 0) A = 1", "END"}, ""},
		{"a WHERE construct's scalar targets", []string{"DIMENSION A(3)", "WHERE (A .GT. 0)", "A(1) = 1", "ELSEWHERE", "A(2) = 2", "END WHERE", "END"}, "WHERETARGET@3:7 WHERETARGET@5:7"},

		// CDEC$ OPTIONS and END OPTIONS (the HP manual's 14.14).
		{"a group in a main program", []string{"CDEC$ OPTIONS /ALIGN", "COMMON /B/ X", "CDEC$ END OPTIONS", "X = 1", "END"}, ""},
		{"blanks don't count", []string{"CDEC$ OPTIONS / ALIGN = RECO = NATU / WARN = NOALIGNMENT", "CDEC$ ENDOPTIONS", "END"}, ""},
		{"every form", []string{"CDEC$ OPTIONS /ALIGN=(RECORDS=NATURAL,COMMONS=STANDARD) /WARN=ALIGNMENT", "CDEC$ OPTIONS /NOALIGN", "CDEC$ OPTIONS /ALIGN=ALL", "CDEC$ END OPTIONS", "CDEC$ END OPTIONS", "CDEC$ END OPTIONS", "END"}, ""},
		{"a group after a header", []string{"SUBROUTINE S", "CDEC$ OPTIONS /ALIGN", "CDEC$ END OPTIONS", "END"}, ""},
		{"a group before PROGRAM", []string{"CDEC$ OPTIONS /ALIGN", "PROGRAM P", "CDEC$ END OPTIONS", "END"}, ""},
		{"a group before SUBROUTINE", []string{"CDEC$ OPTIONS /ALIGN", "SUBROUTINE S", "END"}, "OPTIONSPLACE@1:7"},
		{"a group before FUNCTION", []string{"CDEC$ END OPTIONS", "FUNCTION F()", "F = 1", "END"}, "OPTIONSPLACE@1:7"},
		{"a group before BLOCK DATA", []string{"CDEC$ OPTIONS /ALIGN", "BLOCK DATA", "END"}, "OPTIONSPLACE@1:7"},
		{"a group in BLOCK DATA", []string{"BLOCK DATA", "CDEC$ OPTIONS /ALIGN", "COMMON /B/ X", "CDEC$ END OPTIONS", "END"}, ""},
		{"a group after the last unit", []string{"END", "CDEC$ OPTIONS /ALIGN"}, "OPTIONSPLACE@2:7"},
		{"no END OPTIONS", []string{"CDEC$ OPTIONS /ALIGN", "CDEC$ OPTIONS /NOALIGN", "END"}, "OPTIONSOPEN@1:7 OPTIONSOPEN@2:7"},
		{"a group doesn't pass END", []string{"CDEC$ OPTIONS /ALIGN", "END", "CDEC$ END OPTIONS", "SUBROUTINE S", "END"}, "OPTIONSOPEN@1:7 OPTIONSPLACE@3:7"},
		{"no OPTIONS", []string{"CDEC$ END OPTIONS", "END"}, "NOOPTIONS@1:7"},
		{"OPTIONS after a statement", []string{"X = 1", "CDEC$ OPTIONS /ALIGN", "CDEC$ END OPTIONS", "END"}, "OPTIONSLATE@2:7 OPTIONSLATE@3:7"},
		{"END OPTIONS after a statement", []string{"CDEC$ OPTIONS /ALIGN", "X = 1", "CDEC$ END OPTIONS", "END"}, "OPTIONSLATE@3:7"},
		{"OPTIONS in a structure", []string{"STRUCTURE /S/", "CDEC$ OPTIONS /ALIGN", "BYTE F", "CDEC$ END OPTIONS", "END STRUCTURE", "END"}, "OPTIONSSTRUCT@2:7 OPTIONSSTRUCT@4:7"},
		{"OPTIONS in a union", []string{"STRUCTURE /S/", "UNION", "CDEC$ OPTIONS /ALIGN", "MAP", "BYTE F", "END MAP", "END UNION", "END STRUCTURE", "END"}, "OPTIONSSTRUCT@3:7"},
		{"no option", []string{"CDEC$ OPTIONS", "END"}, "SYNTAX@1:14"},
		{"no such option", []string{"CDEC$ OPTIONS /BOGUS", "CDEC$ END OPTIONS", "END"}, "OPTIONSBAD@1:16"},
		{"no such rule", []string{"CDEC$ OPTIONS /ALIGN=BOGUS", "CDEC$ END OPTIONS", "END"}, "OPTIONSBAD@1:16"},
		{"STANDARD alone", []string{"CDEC$ OPTIONS /ALIGN=STANDARD", "CDEC$ END OPTIONS", "END"}, "OPTIONSBAD@1:16"},
		{"STANDARD for records", []string{"CDEC$ OPTIONS /ALIGN=RECORDS=STANDARD", "CDEC$ END OPTIONS", "END"}, "OPTIONSBAD@1:16"},
		{"NOALIGN with a value", []string{"CDEC$ OPTIONS /NOALIGN=ALL", "CDEC$ END OPTIONS", "END"}, "OPTIONSBAD@1:16"},
		{"WARN alone", []string{"CDEC$ OPTIONS /WARN", "CDEC$ END OPTIONS", "END"}, "OPTIONSBAD@1:16"},
		{"WARN of something else", []string{"CDEC$ OPTIONS /WARN=BOGUS", "CDEC$ END OPTIONS", "END"}, "OPTIONSBAD@1:16"},
		{"the OPTIONS statement takes no /ALIGN", []string{"OPTIONS /ALIGN", "END"}, "NOTIMPL@1:7"},
		{"a PSECT ALIGN= too small", []string{"CDEC$ OPTIONS /ALIGN", "COMMON /B/ D", "CDEC$ END OPTIONS", "REAL*8 D", "CDEC$ PSECT /B/ ALIGN=2", "END"}, "PSECTSMALL@5:14"},
		{"a PSECT ALIGN= large enough", []string{"CDEC$ OPTIONS /ALIGN", "COMMON /B/ D", "CDEC$ END OPTIONS", "REAL*8 D", "CDEC$ PSECT /B/ ALIGN=3", "END"}, ""},
		{"a PSECT ALIGN= under STANDARD", []string{"CDEC$ OPTIONS /ALIGN=COMMONS=STANDARD", "COMMON /B/ D", "CDEC$ END OPTIONS", "REAL*8 D", "CDEC$ PSECT /B/ ALIGN=1", "END"}, "PSECTSMALL@5:14"},
		{"a PSECT with no ALIGN= over a packed block", []string{"COMMON /B/ D", "REAL*8 D", "CDEC$ PSECT /B/ ALIGN=0", "END"}, ""},
		{"a field off its boundary", []string{"CDEC$ OPTIONS /WARN=ALIGNMENT", "STRUCTURE /S/", "BYTE F", "INTEGER N", "CHARACTER*3 T", "END STRUCTURE", "CDEC$ END OPTIONS", "END"}, "ALIGNFIELD@4:15"},
		{"no remark with /NOWARN's form", []string{"CDEC$ OPTIONS /WARN=NOALIGNMENT", "STRUCTURE /S/", "BYTE F", "INTEGER N", "END STRUCTURE", "CDEC$ END OPTIONS", "END"}, ""},
		{"no remark for aligned fields", []string{"CDEC$ OPTIONS /WARN=ALIGNMENT /ALIGN", "STRUCTURE /S/", "BYTE F", "INTEGER N", "END STRUCTURE", "CDEC$ END OPTIONS", "END"}, ""},
		{"no remark for %FILL", []string{"CDEC$ OPTIONS /WARN=ALIGNMENT", "STRUCTURE /S/", "BYTE F", "INTEGER*2 %FILL", "END STRUCTURE", "CDEC$ END OPTIONS", "END"}, ""},
		{"a common name off its boundary", []string{"CDEC$ OPTIONS /WARN=ALIGN", "BYTE B", "COMMON /C/ B, X", "CDEC$ END OPTIONS", "END"}, "ALIGNCOMMON@3:21"},
		{"a remark under STANDARD", []string{"CDEC$ OPTIONS /WARN=ALIGNMENT /ALIGN=COMMONS=STANDARD", "REAL*8 D", "COMMON /C/ X, D", "CDEC$ END OPTIONS", "END"}, "ALIGNCOMMON@3:21"},
		{"one block aligned differently", []string{"CDEC$ OPTIONS /ALIGN", "BYTE B", "COMMON /C/ B, X", "CDEC$ END OPTIONS", "END", "SUBROUTINE S", "BYTE B", "COMMON /C/ B, X", "END"}, "COMMONLAYOUT@8:15"},
		{"one block declared differently", []string{"CDEC$ OPTIONS /ALIGN", "BYTE B", "COMMON /C/ B, X", "CDEC$ END OPTIONS", "END", "SUBROUTINE S", "COMMON /C/ X, Y", "END"}, ""},
		{"one layout under two settings", []string{"CDEC$ OPTIONS /ALIGN", "COMMON /C/ X, Y", "CDEC$ END OPTIONS", "END", "SUBROUTINE S", "COMMON /C/ X, Y", "END"}, ""},
		{"a record argument of another layout", []string{"CDEC$ OPTIONS /ALIGN", "STRUCTURE /S/", "BYTE F", "INTEGER N", "END STRUCTURE", "CDEC$ END OPTIONS", "RECORD /S/ R", "CALL Y(R)", "END",
			"SUBROUTINE Y(Q)", "STRUCTURE /S/", "BYTE F", "INTEGER N", "END STRUCTURE", "RECORD /S/ Q", "END"}, "RECORDARG@8:14"},

		// The general directives (section 10.3).
		{"directives before, in, and after a unit", []string{"CDEC$ IDENT 'A'", "CDEC$ PSECT /B/ NOWRT", "CDEC$ TITLE 'T'", "COMMON /B/ X", "CDEC$ SUBTITLE",
			"X2 = X", "CDEC$ TITLE 'AGAIN'", "END", "CDEC$ IDENT 'B'"}, ""},
		{"a directive inside blocks", []string{"DO 10 I = 1, 2", "CDEC$ TITLE 'T'", "IF (I .EQ. 1) THEN", "CDEC$ SUBTITLE 'S'", "END IF", "10 CONTINUE", "END"}, ""},
		{"a directive in a structure, a union, and a map", []string{"COMMON /B/ X", "STRUCTURE /S/", "CDEC$ PSECT /B/ NOSHR", "UNION", "CDEC$ TITLE 'T'", "MAP", "CDEC$ SUBTITLE 'U'", "INTEGER I",
			"END MAP", "END UNION", "END STRUCTURE", "END"}, ""},
		{"a directive in a structure with an error", []string{"COMMON /B/ X", "STRUCTURE /S/", "INTEGER I", "CDEC$ PSECT /C/ NOSHR", "END STRUCTURE", "END"}, "PSECTBLOCK@4:14"},
		{"a directive in a block data subprogram", []string{"BLOCK DATA", "COMMON /B/ X", "CDEC$ PSECT /B/ ALIGN=0", "END"}, ""},
		{"a string of 31 characters", []string{"CDEC$ IDENT '" + strings.Repeat("X", 31) + "'", "END"}, ""},
		{"an empty string", []string{"CDEC$ IDENT ''", "CDEC$ TITLE ''", "END"}, ""},
		{"an IDENT of 32 characters", []string{"CDEC$ IDENT '" + strings.Repeat("X", 32) + "'", "END"}, "DIRSTRING@1:7"},
		{"a later IDENT of 32 characters", []string{"CDEC$ IDENT 'A'", "CDEC$ IDENT '" + strings.Repeat("X", 32) + "'", "END"}, "DIRSTRING@2:7"},
		{"a TITLE of 32 characters", []string{"X = 1", "CDEC$ TITLE '" + strings.Repeat("X", 32) + "'", "END"}, "DIRSTRING@2:7"},
		{"a SUBTITLE after the last unit, of 32", []string{"END", "CDEC$ SUBTITLE '" + strings.Repeat("X", 32) + "'"}, "DIRSTRING@2:7"},
		{"an IDENT with a tab", []string{"CDEC$ IDENT 'A\tB'", "END"}, "DIRSTRING@1:7"},
		{"no IDENT string", []string{"CDEC$ IDENT", "END"}, "SYNTAX@1:12"},
		{"no such directive", []string{"CDEC$ OPTIMIZE", "END"}, "BADDIRECTIVE@1:7"},
		{"every PSECT attribute", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ LCL, NOWRT, NOSHR, ALIGN=9", "END"}, ""},
		{"the defaults' attributes", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ GBL, WRT, SHR, ALIGN=2", "END"}, ""},
		{"ALIGN from 0 to 9", []string{"COMMON /A/ X /B/ Y", "CDEC$ PSECT /A/ ALIGN=0", "CDEC$ PSECT /B/ ALIGN = 9", "END"}, ""},
		{"blank common", []string{"COMMON X", "CDEC$ PSECT // ALIGN=3", "CDEC$ PSECT / / NOSHR", "END"}, ""},
		{"a block named after the directive", []string{"CDEC$ PSECT /B/ NOWRT", "X = 1", "COMMON /B/ Y", "END"}, "LATEDECL@3:7"},
		{"an attribute repeated alike", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ NOWRT, NOWRT", "CDEC$ PSECT /B/ NOWRT, ALIGN=3", "CDEC$ PSECT /B/ ALIGN=3", "END"}, ""},
		{"LCL with GBL", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ LCL, GBL", "END"}, "PSECTCLASH@2:22"},
		{"NOWRT with WRT", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ NOWRT", "CDEC$ PSECT /B/ WRT", "END"}, "PSECTCLASH@3:17"},
		{"NOSHR with SHR", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ SHR, NOSHR", "END"}, "PSECTCLASH@2:22"},
		{"two alignments", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ ALIGN=2, ALIGN=3", "END"}, "PSECTCLASH@2:26"},
		{"a choice before the unit, and in it", []string{"CDEC$ PSECT /B/ NOWRT", "COMMON /B/ X", "CDEC$ PSECT /B/ WRT", "END"}, "PSECTCLASH@3:17"},
		{"no attribute", []string{"COMMON /B/ X", "CDEC$ PSECT /B/", "END"}, "SYNTAX@2:16"},
		{"no block: blanks don't count, so one word", []string{"COMMON /B/ X", "CDEC$ PSECT NOWRT", "END"}, "BADDIRECTIVE@2:7"},
		{"nothing after PSECT", []string{"COMMON /B/ X", "CDEC$ PSECT", "END"}, "SYNTAX@2:12"},
		{"an unknown attribute", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ RD", "END"}, "PSECTATTR@2:17"},
		{"attributes without a comma", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ NOWRT NOSHR", "END"}, "PSECTATTR@2:17"},
		{"a value for NOWRT", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ NOWRT=1", "END"}, "PSECTVALUE@2:17"},
		{"ALIGN with no value", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ ALIGN", "END"}, "PSECTALIGN@2:17"},
		{"ALIGN of 10", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ ALIGN=10", "END"}, "PSECTALIGN@2:17"},
		{"ALIGN of a name", []string{"PARAMETER (K = 2)", "COMMON /B/ X", "CDEC$ PSECT /B/ ALIGN=K", "END"}, "PSECTALIGN@3:17"},
		{"ALIGN of a list", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ ALIGN=(1,2)", "END"}, "PSECTALIGN@2:17"},
		{"a block no COMMON names", []string{"CDEC$ PSECT /B/ NOWRT", "END"}, "PSECTBLOCK@1:14"},
		{"blank common no COMMON names", []string{"COMMON /B/ X", "CDEC$ PSECT // NOWRT", "END"}, "PSECTBLOCK@2:13"},
		{"a bad attribute of a block no COMMON names", []string{"CDEC$ PSECT /B/ RD", "END"}, "PSECTBLOCK@1:14 PSECTATTR@1:17"},
		{"a variable's name, not a block's", []string{"B = 1", "CDEC$ PSECT /B/ NOWRT", "END"}, "PSECTBLOCK@2:14"},
		{"PSECT after the last unit", []string{"END", "CDEC$ PSECT /B/ NOWRT"}, "PSECTBLOCK@2:14"},
		{"PSECT in a file with no units", []string{"CDEC$ PSECT /B/ NOWRT"}, "PSECTBLOCK@1:14"},
		{"PSECT for the last unit, but not the next", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ NOWRT", "END", "SUBROUTINE Y", "CDEC$ PSECT /B/ NOWRT", "END"}, "PSECTBLOCK@5:14"},
		{"a block alike in two units", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ NOWRT, ALIGN=3", "END", "CDEC$ PSECT /B/ ALIGN=3", "SUBROUTINE Y", "COMMON /B/ Z", "CDEC$ PSECT /B/ NOWRT", "END"}, ""},
		{"a default written in one unit only", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ GBL, WRT, SHR, ALIGN=2", "END", "SUBROUTINE Y", "COMMON /B/ Z", "END"}, ""},
		{"a directive in one unit only", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ NOWRT", "END", "SUBROUTINE Y", "COMMON /B/ Z", "END"}, "PSECTDIFFER@5:15"},
		{"a directive in the second unit only", []string{"COMMON /B/ X", "END", "SUBROUTINE Y", "COMMON /B/ Z", "CDEC$ PSECT /B/ NOSHR", "END"}, "PSECTDIFFER@5:14"},
		{"alignments that differ", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ ALIGN=3", "END", "SUBROUTINE Y", "COMMON /B/ Z", "CDEC$ PSECT /B/ ALIGN=4", "END"}, "PSECTDIFFER@6:14"},
		{"scopes that differ, in blank common", []string{"COMMON X", "CDEC$ PSECT // LCL", "END", "SUBROUTINE Y", "COMMON Z", "CDEC$ PSECT // GBL", "END"}, "PSECTDIFFER@6:13"},
		{"three units, each compared with the first", []string{"COMMON /B/ X", "END", "SUBROUTINE Y", "COMMON /B/ Z", "CDEC$ PSECT /B/ NOWRT", "END", "SUBROUTINE W", "COMMON /B/ V", "CDEC$ PSECT /B/ NOWRT", "END"},
			"PSECTDIFFER@5:14 PSECTDIFFER@9:14"},
		{"no second message after a bad attribute", []string{"COMMON /B/ X", "CDEC$ PSECT /B/ RD", "END", "SUBROUTINE Y", "COMMON /B/ Z", "CDEC$ PSECT /B/ NOWRT", "END"}, "PSECTATTR@2:17"},
		{"no second message after a directive that won't parse", []string{"COMMON /B/ X", "CDEC$ PSECT /B/", "END", "SUBROUTINE Y", "COMMON /B/ Z", "CDEC$ PSECT /B/ NOWRT", "END"}, "SYNTAX@2:16"},

		// VOLATILE (section 4.16, the HP manual's 5.19).
		{"VOLATILE of names and a block", []string{"COMMON /B/ A, C", "VOLATILE /B/, D, E", "EQUIVALENCE (A, P1), (P1, P4)", "END"}, ""},
		{"VOLATILE of a dummy", []string{"SUBROUTINE S(A)", "VOLATILE A", "END"}, ""},
		{"VOLATILE of a record", structS("RECORD /S/ R", "VOLATILE R", "R.A = 1", "END"), ""},
		{"VOLATILE of an array, twice", []string{"DIMENSION A(3)", "VOLATILE A, A", "END"}, ""},
		{"VOLATILE of a name otherwise unused", []string{"VOLATILE V", "V = 1", "END"}, ""},
		{"VOLATILE of an AUTOMATIC variable", []string{"VOLATILE V", "AUTOMATIC V", "END"}, ""},
		{"VOLATILE in a block with no such block", []string{"VOLATILE /B/", "END"}, "SAVEBLOCK@1:17"},
		{"VOLATILE of blank common", []string{"COMMON A", "VOLATILE //", "END"}, "VOLATILEBLANK@2:16"},
		{"VOLATILE of the function's value", []string{"FUNCTION F()", "VOLATILE F", "END"}, "BADUSE@2:16"},
		{"VOLATILE of an entry point's value", []string{"FUNCTION F()", "VOLATILE G", "ENTRY G", "END"}, "BADUSE@2:16"},
		{"VOLATILE of the subroutine", []string{"SUBROUTINE S", "VOLATILE S", "END"}, "BADUSE@2:16"},
		{"VOLATILE of a procedure", []string{"EXTERNAL P", "VOLATILE P", "END"}, "BADUSE@2:16"},
		{"VOLATILE of a dummy procedure", []string{"SUBROUTINE S(P)", "EXTERNAL P", "VOLATILE P", "END"}, "BADUSE@3:16"},
		{"VOLATILE of an intrinsic", []string{"INTRINSIC SIN", "VOLATILE SIN", "END"}, "BADUSE@2:16"},
		{"VOLATILE of a statement function", []string{"F(X) = X", "VOLATILE F", "END"}, "ORDER@2:7 BADUSE@2:16"},
		{"VOLATILE of a constant", []string{"PARAMETER (K = 1)", "VOLATILE K", "END"}, "BADUSE@2:16"},
		{"VOLATILE of a namelist group", []string{"NAMELIST /G/ A", "VOLATILE G", "END"}, "VOLATILEGROUP@2:16"},
		{"VOLATILE in a block data subprogram", []string{"BLOCK DATA", "VOLATILE A", "END"}, "BLOCKSTMT@2:7"},
		{"a function call of a VOLATILE name", []string{"VOLATILE A", "X = A(1)", "END"}, "NOTARRAY@2:11"},
		{"VOLATILE after an executable statement", []string{"X = 1", "VOLATILE Y", "END"}, "LATEDECL@2:7"},

		// AUTOMATIC and STATIC (the HP manual's 5.3).
		{"the HP manual's example", []string{"INTEGER FUNCTION F()", "INTEGER I, J(10), K", "REAL C, D, E(30)", "AUTOMATIC I, J, K(20)", "STATIC C, D, E", "F = K(2)", "END"}, ""},
		{"AUTOMATIC of a record", structS("RECORD /S/ R, RA(2)", "AUTOMATIC R, RA", "R.A = 1", "END"), ""},
		{"AUTOMATIC in a main program", []string{"AUTOMATIC A", "A = 1", "END"}, ""},
		{"STATIC in a common block, with SAVE, and with DATA", []string{"COMMON /B/ A", "STATIC A, C, D", "SAVE C", "DATA D /1.0/", "END"}, ""},
		{"a SAVE statement with no list", []string{"AUTOMATIC A", "SAVE", "END"}, ""},
		{"AUTOMATIC's group", []string{"AUTOMATIC A", "EQUIVALENCE (A, B), (B, C)", "END"}, ""},
		{"a name AUTOMATIC twice", []string{"AUTOMATIC A, A", "END"}, "DUPSTORAGE@1:20"},
		{"a name STATIC twice", []string{"STATIC A", "STATIC A", "END"}, "DUPSTORAGE@2:14"},
		{"a name in both", []string{"AUTOMATIC A", "STATIC A", "END"}, "DUPSTORAGE@2:14"},
		{"AUTOMATIC of a dummy", []string{"SUBROUTINE S(A)", "AUTOMATIC A", "END"}, "STORAGEDUMMY@2:17"},
		{"STATIC of a dummy", []string{"SUBROUTINE S(A)", "STATIC A", "END"}, "STORAGEDUMMY@2:14"},
		{"AUTOMATIC of an ENTRY's dummy", []string{"SUBROUTINE S", "AUTOMATIC A", "ENTRY E(A)", "END"}, "STORAGEDUMMY@2:17"},
		{"AUTOMATIC of the function's value", []string{"FUNCTION F()", "AUTOMATIC F", "END"}, "BADUSE@2:17"},
		{"STATIC of the function's value", []string{"FUNCTION F()", "STATIC F", "END"}, "BADUSE@2:14"},
		{"AUTOMATIC of a constant", []string{"PARAMETER (K = 1)", "AUTOMATIC K", "END"}, "BADUSE@2:17"},
		{"STATIC of a procedure", []string{"EXTERNAL P", "STATIC P", "END"}, "BADUSE@2:14"},
		{"AUTOMATIC of a common name", []string{"COMMON A", "AUTOMATIC A", "END"}, "AUTOCOMMON@2:17"},
		{"AUTOMATIC with SAVE", []string{"SAVE A", "AUTOMATIC A", "END"}, "AUTOSAVE@2:17"},
		{"AUTOMATIC with DATA", []string{"AUTOMATIC A", "DATA A /1.0/", "END"}, "AUTOINIT@1:17"},
		{"AUTOMATIC with an initial value", []string{"AUTOMATIC I", "INTEGER I /1/", "END"}, "AUTOINIT@1:17"},
		{"AUTOMATIC of a record with initial values", []string{"STRUCTURE /S/", "INTEGER A /1/", "END STRUCTURE", "RECORD /S/ R", "AUTOMATIC R", "END"}, "AUTOINIT@5:17"},
		{"AUTOMATIC's group in a common block", []string{"COMMON C", "AUTOMATIC A", "EQUIVALENCE (A, C)", "END"}, "AUTOCOMMON@2:17"},
		{"AUTOMATIC's group with SAVE", []string{"SAVE B", "AUTOMATIC A", "EQUIVALENCE (A, B)", "END"}, "AUTOSAVE@2:17"},
		{"AUTOMATIC's group with STATIC", []string{"AUTOMATIC A", "STATIC B", "EQUIVALENCE (A, B)", "END"}, "AUTOEQUIVALENT@1:17"},
		{"AUTOMATIC's group with DATA", []string{"AUTOMATIC A", "EQUIVALENCE (A, B)", "DATA B /1.0/", "END"}, "AUTOINIT@1:17"},
		{"AUTOMATIC in a NAMELIST group", []string{"AUTOMATIC A", "NAMELIST /G/ A", "A = 1", "WRITE (6, G)", "END"}, ""},
		{"AUTOMATIC as an associated variable", []string{"AUTOMATIC N", "OPEN (1, ACCESS='DIRECT', RECL=4, ASSOCIATEVARIABLE=N)", "END"}, "ASSOCFRAME@2:59"},
		{"a recursive unit's associated variable", []string{"RECURSIVE SUBROUTINE S", "DEFINE FILE 1(10, 4, U, N)", "END"}, "ASSOCFRAME@2:31"},
		{"a recursive unit's SAVE'd associated variable", []string{"RECURSIVE SUBROUTINE S", "SAVE N", "DEFINE FILE 1(10, 4, U, N)", "END"}, ""},
		{"an automatic array AUTOMATIC", []string{"SUBROUTINE S(N)", "AUTOMATIC A(N)", "END"}, ""},
		{"an adjustable AUTOMATIC array in a main program", []string{"AUTOMATIC A(N)", "END"}, "ADJNOTDUMMY@1:19"},
		{"AUTOMATIC with dimensions twice", []string{"DIMENSION A(2)", "AUTOMATIC A(3)", "END"}, "DUPDIM@2:17"},
		{"AUTOMATIC as an attribute", []string{"REAL, AUTOMATIC :: A", "END"}, ""},
		{"AUTOMATIC in a block data subprogram", []string{"BLOCK DATA", "AUTOMATIC A", "END"}, "BLOCKSTMT@2:7"},
		{"AUTOMATIC with no list", []string{"AUTOMATIC", "END"}, "SYNTAX@1:16"},

		// Fortran 90's declarations (docs/planning/PHASE-100 - Fortran 90
		// declarations and kinds.md, subtask 3).
		{"a :: declaration", []string{"INTEGER :: N", "N = 1", "END"}, ""},
		{"a PARAMETER with ::", []string{"INTEGER, PARAMETER :: N = 10", "REAL A(N)", "A(1) = N", "END"}, ""},
		{"a passed-length PARAMETER", []string{"CHARACTER*(*), PARAMETER :: NAME = 'XYZ'", "PRINT *, NAME", "END"}, ""},
		{"a PARAMETER with no value", []string{"INTEGER, PARAMETER :: N", "END"}, "PARAMNOVALUE@1:29"},
		{"a PARAMETER's value not constant", []string{"INTEGER, PARAMETER :: N = K", "END"}, "NOTCONST@1:33"},
		{"an array that is a PARAMETER", []string{"INTEGER, PARAMETER :: A(2) = 1", "END"}, ""},
		{"a PARAMETER and DIMENSION", []string{"INTEGER, DIMENSION(2), PARAMETER :: A = 1", "END"}, ""},
		{"a dummy that is a PARAMETER", []string{"SUBROUTINE S(N)", "INTEGER, PARAMETER :: N = 1", "END"}, "BADUSE@2:29"},
		{"an attribute twice in a list", []string{"REAL, SAVE, SAVE :: X", "END"}, "ATTRTWICE@1:19"},
		{"two attributes that can't go together", []string{"REAL, EXTERNAL, INTRINSIC :: X", "END"}, "ATTRPAIR@1:23"},
		{"AUTOMATIC and STATIC", []string{"REAL, STATIC, AUTOMATIC :: X", "END"}, "ATTRPAIR@1:21"},
		{"an attribute against a statement's", []string{"REAL, PARAMETER :: X = 1.0", "SAVE :: X", "END"}, "ATTRCONFLICT@2:15"},
		{"a statement's attribute against a declaration's", []string{"EXTERNAL F", "REAL, SAVE :: F", "END"}, "ATTRCONFLICT@2:21"},
		{"no such attribute", []string{"REAL, BOGUS :: X", "END"}, "BADATTR@1:13"},
		{"INTENT on a name that isn't a dummy", []string{"SUBROUTINE S(A)", "REAL, INTENT(IN) :: A, B", "END"}, "ATTRDUMMY@2:30"},
		{"OPTIONAL on a name that isn't a dummy", []string{"OPTIONAL X", "END"}, "ATTRDUMMY@1:16"},
		{"INTENT and OPTIONAL statements", []string{"SUBROUTINE S(A)", "INTENT(INOUT) A", "OPTIONAL :: A", "A = 1", "END"}, ""},
		{"INTENT twice", []string{"SUBROUTINE S(A)", "INTENT(IN) A", "INTENT(OUT) :: A", "END"}, "ATTRAGAIN@3:22"},
		{"TARGET with bounds", []string{"TARGET :: T(4)", "T(1) = 1", "END"}, ""},
		{"PUBLIC outside a module", []string{"REAL, PUBLIC :: X", "END"}, "NOTINMODULE@1:13"},
		{"a PRIVATE statement outside a module", []string{"PRIVATE", "END"}, "NOTINMODULE@1:7"},
		{"POINTER", []string{"REAL, POINTER :: P", "END"}, ""},
		{"an array POINTER", []string{"REAL, POINTER :: P(:)", "END"}, ""},
		{"ALLOCATABLE with a deferred shape", []string{"REAL, ALLOCATABLE :: A(:)", "END"}, ""},
		{"an assumed-shape dummy", []string{"SUBROUTINE S(A)", "REAL A(0:)", "END"}, ""},
		{"an assumed shape not a dummy's", []string{"SUBROUTINE S", "REAL A(0:)", "END"}, "SHAPENOTDUMMY@2:12"},
		{"initial values in slashes after ::", []string{"REAL :: X /1.0/", "END"}, "SLASHINIT@1:17"},
		{"a character value for a REAL", []string{"REAL :: X = 'AB'", "END"}, "INITTYPE@1:19"},
		{"a number for a CHARACTER", []string{"CHARACTER :: C = 7", "END"}, "INITTYPE@1:24"},
		{"a dummy given a value", []string{"SUBROUTINE S(X)", "REAL :: X = 1.0", "END"}, "DATADUMMY@2:15"},
		{"an array constructor", []string{"INTEGER :: A(2) = (/1, 2/)", "END"}, ""},
		{"an AUTOMATIC name given a value", []string{"REAL, AUTOMATIC :: A = 1.0", "END"}, "AUTOINIT@1:26"},
		{"a value twice", []string{"REAL :: X = 1.0", "DATA X /2.0/", "END"}, "DATATWICE@2:12"},
		{"a field with a value", structF90("REAL :: V = 2.0"), ""},
		{"a field with attributes", structF90("REAL, SAVE :: V"), "FIELDATTR@2:13"},

		// Fortran 90's kinds (subtask 4).
		{"a kind the type lacks", []string{"REAL(3) X", "END"}, "NOSUCHKIND@1:12"},
		{"a CHARACTER kind the type lacks", []string{"CHARACTER(5, KIND=2) C", "END"}, "NOSUCHKIND@1:25"},
		{"COMPLEX(16), subtask 7's", []string{"COMPLEX(16) Z", "END"}, ""},
		{"COMPLEX*32, COMPLEX(16)'s old form", []string{"COMPLEX*32 Z", "END"}, ""},
		{"COMPLEX*64", []string{"COMPLEX*64 Z", "END"}, "BADLENGTH@1:7"},
		{"a kind on DOUBLE PRECISION", []string{"DOUBLE PRECISION(8) X", "END"}, "NOKIND@1:24"},
		{"a kind that isn't constant", []string{"SUBROUTINE S(K)", "REAL(K) X", "END"}, "KINDNOTCONST@2:12"},
		{"a negative kind", []string{"REAL(-4) X", "END"}, "KINDNOTCONST@1:12"},
		{"a REAL kind", []string{"REAL(4.0) X", "END"}, "KINDNOTCONST@1:12"},
		{"a kind selector after FUNCTION's type", []string{"LOGICAL(2) FUNCTION F()", "F = .TRUE._2", "END"}, ""},
		{"a bad kind in IMPLICIT", []string{"IMPLICIT INTEGER(8) (I-N)", "END"}, "NOSUCHKIND@1:24"},
		{"a kind and an entity's length", []string{"REAL(8) :: X*4", "X = 1", "END"}, ""},
		{"LEN= and KIND= the other way round", []string{"CHARACTER(KIND=1, LEN=3) C", "C = 'ABC'", "END"}, ""},
		{"a kind unnamed after LEN=", []string{"CHARACTER(LEN=3, 1) C", "END"}, "SYNTAX@1:24"},
		{"a CHARACTER length that isn't constant", []string{"SUBROUTINE S(N)", "CHARACTER(LEN=N) C", "END"}, ""},
		{"a CHARACTER length of zero", []string{"CHARACTER(0) C", "END"}, ""},
		{"a CHARACTER length too long", []string{"CHARACTER(LEN=70000) C", "END"}, "BADCHARLEN@1:21"},
		{"a kind named by a PARAMETER", []string{"PARAMETER (K = 2)", "I = 7_K", "END"}, ""},
		{"a kind naming no constant", []string{"X = 1.0_K", "END"}, "KINDNAME@1:11"},
		{"a kind naming a REAL constant", []string{"PARAMETER (R = 8.0)", "X = 1.0_R", "END"}, "KINDNAME@2:11"},
		{"a kind after a D exponent", []string{"X = 1.0D0_8", "END"}, "KINDEXPONENT@1:11"},
		{"an integer outside its kind's range", []string{"I = 40000_2", "END"}, "INTRANGE@1:11"},
		{"a constant's kind the type lacks", []string{"L = .TRUE._8", "END"}, "NOSUCHKIND@1:11"},
		{"a CHARACTER constant's kind", []string{"CHARACTER*2 C", "C = 2_'AB'", "END"}, "NOSUCHKIND@2:11"},
		{"a kind in a complex constant", []string{"COMPLEX*16 Z", "Z = (1.0_8, 2.0_4)", "END"}, ""},

		// Program units.
		{"two units, one name", []string{"SUBROUTINE S", "END", "SUBROUTINE S", "END"}, "DUPUNIT@3:7"},
		{"two main programs", []string{"PROGRAM A", "END", "PROGRAM B", "END"}, "TWOMAINS@3:7"},
		{"a dummy twice", []string{"SUBROUTINE S(A, B, A)", "END"}, "DUPDUMMY@1:26"},
		{"the routine's own name as a dummy", []string{"SUBROUTINE S(S)", "END"}, "BADUSE@1:20"},

		// ENTRY statements (section 6.2.4).
		{"entry points", []string{"SUBROUTINE S(A)", "A = 1", "ENTRY T(B, A)", "B = A", "ENTRY U", "END",
			"SUBROUTINE M", "CALL T(X, Y)", "CALL U", "END"}, ""},
		{"ENTRY in a main program", []string{"ENTRY E", "END"}, "ENTRYUNIT@1:7"},
		{"ENTRY in a block", []string{"SUBROUTINE S", "IF (L) THEN", "ENTRY E", "END IF", "END"}, "ENTRYBLOCK@3:7"},
		{"ENTRY in a loop", []string{"SUBROUTINE S", "DO 10 I = 1, 2", "ENTRY E", "10 CONTINUE", "END"}, "ENTRYBLOCK@3:7"},
		{"an entry point with the unit's name", []string{"SUBROUTINE S", "ENTRY S", "END"}, "DUPUNIT@2:7"},
		{"two entry points with one name", []string{"FUNCTION F()", "ENTRY G", "ENTRY G", "END"}, "DUPUNIT@3:7"},
		{"an entry point named for another unit", []string{"SUBROUTINE S", "ENTRY T", "END", "SUBROUTINE T", "END"}, "DUPUNIT@2:7"},
		{"an entry point that is a dummy", []string{"SUBROUTINE S(E)", "ENTRY E", "END"}, "BADUSE@2:7"},
		{"a dummy that is an entry point", []string{"SUBROUTINE S", "ENTRY E(G)", "ENTRY G", "END"}, "BADUSE@2:15"},
		{"a dummy twice in a list", []string{"SUBROUTINE S", "ENTRY E(A, A)", "END"}, "DUPDUMMY@2:18"},
		{"a * in a function's ENTRY", []string{"FUNCTION F()", "ENTRY G(*)", "END"}, "ENTRYRETURN@2:15"},
		{"a * in a subroutine's ENTRY", []string{"SUBROUTINE S", "ENTRY E(*)", "END"}, ""},
		{"a dummy before its ENTRY", []string{"SUBROUTINE S", "A = 1", "ENTRY E(A)", "A = 2", "END"}, "ENTRYLATE@2:7"},
		{"a dummy before a later ENTRY only", []string{"SUBROUTINE S(A)", "A = 1", "ENTRY E(A)", "END"}, ""},
		{"an entry name before its ENTRY", []string{"FUNCTION F()", "G = 1", "F = 2", "ENTRY G", "END"}, "ENTRYLATE@2:7"},
		{"declaring a dummy before its ENTRY", []string{"SUBROUTINE S", "REAL A", "ENTRY E(A)", "A = 1", "END"}, ""},
		{"an entry point called in its unit", []string{"SUBROUTINE S", "ENTRY E", "CALL E", "END"}, "RECURSIVE@3:12"},
		{"a function's entry point referenced in its unit", []string{"FUNCTION F()", "ENTRY G", "F = G(1)", "END"}, "RECURSIVE@3:11"},
		{"group 1 types together", []string{"REAL FUNCTION F()", "INTEGER*2 G", "REAL*8 H", "COMPLEX C", "BYTE B", "ENTRY G",
			"ENTRY H", "ENTRY C", "ENTRY B", "END"}, ""},
		{"group 2 types together", []string{"REAL*16 FUNCTION F()", "COMPLEX*16 G", "ENTRY G", "END"}, ""},
		{"types of two groups", []string{"REAL FUNCTION F()", "REAL*16 G", "ENTRY G", "END"}, "ENTRYTYPE@3:7"},
		{"a CHARACTER entry of a numeric function", []string{"FUNCTION F()", "CHARACTER G", "ENTRY G", "END"}, "ENTRYTYPE@3:7"},
		{"CHARACTER of two lengths", []string{"CHARACTER*4 FUNCTION F()", "CHARACTER*5 G", "ENTRY G", "END"}, "ENTRYTYPE@3:7"},
		{"CHARACTER of one length", []string{"CHARACTER*(*) FUNCTION F()", "CHARACTER*(*) G", "ENTRY G", "END"}, ""},
		{"an entry point's arguments counted", []string{"SUBROUTINE S", "ENTRY E(A)", "END", "PROGRAM M", "CALL E", "END"}, "ARGCOUNT@5:12"},
		{"an entry point's type checked", []string{"FUNCTION F()", "ENTRY G", "END", "PROGRAM M", "INTEGER G", "I = G()", "END"}, "FUNCTYPE@5:15"},
		{"a function entry point called", []string{"FUNCTION F()", "ENTRY G", "END", "PROGRAM M", "CALL G", "END"}, "BADUSE@5:12"},
		{"an entry point's name as a variable elsewhere", []string{"SUBROUTINE S", "ENTRY E", "END", "PROGRAM M", "E = 1", "END"}, "BADUSE@5:7"},
		{"a function's name only declared elsewhere", []string{"LOGICAL FUNCTION F()", "F = .TRUE.", "END",
			"SUBROUTINE S", "LOGICAL F", "END"}, ""},

		// The jumps of sections 5.6 and 5.7.1, and ASSIGN (3.5).
		{"every jump", []string{"INTEGER*2 N", "ASSIGN 10 TO K", "GO TO K", "GO TO K, (10)", "10 GO TO (10, 20), X",
			"20 IF (N) 10, 20, 30", "30 IF (X) 10, 10, 10", "END"}, ""},
		{"an arithmetic IF of the wrong type", []string{"COMPLEX C", "LOGICAL L", "CHARACTER S", "IF (C) 10, 10, 10",
			"IF (L) 10, 10, 10", "IF (S) 10, 10, 10", "10 END"}, "ARITHIF@4:11 ARITHIF@5:11 ARITHIF@6:11"},
		{"ASSIGN to the wrong kind of variable", []string{"INTEGER*2 N", "DIMENSION L(2)", "ASSIGN 10 TO N", "ASSIGN 10 TO X",
			"ASSIGN 10 TO L", "GO TO N", "10 END"}, "ASSIGNVAR@3:20 ASSIGNVAR@4:20 NEEDSUBSCRIPT@5:20 ASSIGNVAR@6:13"},
		{"ASSIGN of a missing label", []string{"ASSIGN 10 TO K", "END"}, "UNDEFLBL@1:14"},
		{"ASSIGN of a declaration's label", []string{"10 INTEGER J", "ASSIGN 10 TO K", "END"}, "NOTEXEC@2:14"},
		{"ASSIGN to a DO variable", []string{"DO 10 K = 1, 2", "ASSIGN 10 TO K", "10 CONTINUE", "END"}, "DOVARSET@2:20"},
		{"a computed GO TO into a block", []string{"GO TO (10, 20), I", "IF (I .GT. 0) THEN", "10 I = 1", "END IF",
			"20 END"}, "INTOBLOCK@1:14"},
		{"an assigned GO TO's list into a block", []string{"ASSIGN 20 TO K", "GO TO K, (10)", "IF (I .GT. 0) THEN",
			"10 I = 1", "END IF", "20 END"}, "INTOBLOCK@2:17"},
		{"an arithmetic IF into a block", []string{"IF (I) 10, 20, 20", "IF (I .GT. 0) THEN", "10 I = 1", "END IF",
			"20 END"}, "INTOBLOCK@1:14"},
		{"a computed GO TO's CHARACTER index", []string{"CHARACTER S", "GO TO (10), S", "10 END"}, "CHARNUMBER@2:19"},
		{"an arithmetic IF ending a DO loop", []string{"DO 10 I = 1, 2", "10 IF (I) 20, 20, 20", "20 END"}, "DOTERM@2:7"},

		// Declarations.
		{"typed twice", []string{"INTEGER I", "REAL I", "END"}, "DUPDECL@2:12"},
		{"typed twice in one statement", []string{"INTEGER I, J, I", "END"}, "DUPDECL@1:21"},
		{"a typed function's type declared", []string{"REAL FUNCTION F(X)", "INTEGER F", "END"}, "DUPDECL@2:15"},
		{"dimensioned twice", []string{"DIMENSION A(5)", "INTEGER A(5)", "END"}, "DUPDIM@2:15"},
		{"declaration after an executable", []string{"I = 1", "INTEGER J", "END"}, "LATEDECL@2:7"},
		{"a length INTEGER doesn't have", []string{"INTEGER*3 I, J", "END"}, "BADLENGTH@1:7"},
		{"a length after the name", []string{"REAL X*5", "END"}, "BADLENGTH@1:12"},
		{"every type and length", []string{"BYTE B", "LOGICAL*1 L1", "LOGICAL*2 L2", "LOGICAL*4 L4",
			"INTEGER*2 I2", "INTEGER*4 I4", "REAL*4 R4", "REAL*8 R8", "REAL*16 R16", "DOUBLE PRECISION D",
			"COMPLEX*8 X8", "COMPLEX*16 X16", "DOUBLE COMPLEX DX", "CHARACTER C", "CHARACTER*65535 C2", "END"}, ""},
		{"CHARACTER and numbers assigned", []string{"CHARACTER*4 I", "I = 1", "X = I", "END"}, "ASSIGNTYPE@2:7 ASSIGNTYPE@3:7"},
		{"CHARACTER values assigned", []string{"CHARACTER*4 A, B*8", "A = B", "B = A", "A = 'TOO LONG'", "END"}, ""},
		{"CHARACTER values compared", []string{"CHARACTER*4 A, B*8", "L = A .LT. B .OR. 'X' .GE. A", "END"}, ""},
		{"CHARACTER compared with a number", []string{"CHARACTER*4 A", "L = A .EQ. 1", "END"}, "COMPARETYPE@2:13"},
		{"a Hollerith constant compared", []string{"L = 'AB' .EQ. 1", "END"}, ""},
		{"CHARACTER in arithmetic", []string{"CHARACTER*4 A", "I = A + 1", "J = -A", "END"}, "CHARNUMBER@2:11 CHARNUMBER@3:12"},
		{"CHARACTER as a condition", []string{"CHARACTER*4 A", "IF (A) STOP", "IF (.NOT. A) STOP", "END"}, "NOTLOGICAL@2:11 CHARNUMBER@3:17"},
		{"a CHARACTER dummy argument", []string{"SUBROUTINE S(A)", "CHARACTER*4 A", "PRINT *, A", "A = 'X'", "END"}, ""},
		{"a COMPLEX used", []string{"COMPLEX I", "I = 1", "X = I", "END"}, ""},
		{"COMPLEX values compared for equality", []string{"COMPLEX C, D", "L = C .EQ. D .OR. C .NE. 1", "END"}, ""},
		{"COMPLEX values ordered", []string{"COMPLEX C, D", "L = C .LT. D", "END"}, "BADOPERAND@2:13"},
		{"a COMPLEX value ordered with a REAL", []string{"COMPLEX C", "L = X .GE. C", "END"}, "BADOPERAND@2:13"},
		{"a BYTE holds 255", []string{"BYTE B", "B = 255", "END"}, ""},
		{"a BYTE doesn't hold 256", []string{"BYTE B", "B = 256", "END"}, "INTRANGE@2:11"},
		{"a BYTE doesn't hold -129", []string{"BYTE B", "B = -129", "END"}, "INTRANGE@2:11"},
		{"an INTEGER*2 holds 65535", []string{"INTEGER*2 I", "I = 65535", "END"}, ""},
		{"an INTEGER*2 doesn't hold 65536", []string{"INTEGER*2 I", "I = 65536", "END"}, "INTRANGE@2:11"},
		{"a LOGICAL*2 doesn't hold 65536", []string{"LOGICAL*2 L", "L = 65536", "END"}, "INTRANGE@2:11"},
		{"a REAL constant to a LOGICAL truncates", []string{"LOGICAL L", "L = 1.5", "END"}, ""},
		{"two short constants overflow a word", []string{"INTEGER*2 I", "PARAMETER (I = 30000)", "J = I + I", "END"}, "INTRANGE@3:13"},
		{"LOGICAL*8", []string{"LOGICAL*8 L", "END"}, "BADLENGTH@1:7"},
		{"COMPLEX*4", []string{"COMPLEX C*4", "END"}, "BADLENGTH@1:15"},
		{"BYTE with a length", []string{"BYTE*1 B", "END"}, "NOLENGTH@1:7"},
		{"DOUBLE PRECISION with a length", []string{"DOUBLE PRECISION D*8", "END"}, "NOLENGTH@1:24"},
		{"CHARACTER lengths", []string{"CHARACTER*(2*4) C", "CHARACTER C2*(10/2), C3(2)*3", "END"}, ""},
		{"a CHARACTER length too long", []string{"CHARACTER*70000 C", "END"}, "BADCHARLEN@1:7"},
		{"a CHARACTER length of zero", []string{"CHARACTER*(1-1) C", "END"}, "BADCHARLEN@1:19"},
		{"a CHARACTER length naming a variable", []string{"CHARACTER*(N) C", "END"}, "LENNOTDUMMY@1:18"},
		{"a passed length on a local", []string{"CHARACTER*(*) C", "END"}, "PASSEDLEN@1:21"},
		{"a passed length on a dummy", []string{"SUBROUTINE S(C)", "CHARACTER*(*) C", "END"}, ""},
		{"a passed-length function", []string{"CHARACTER*(*) FUNCTION F(X)", "END"}, ""},
		{"a passed-length function's substring", []string{"CHARACTER*(*) FUNCTION F(X)", "F(1:1) = 'A'", "N = LEN(F)", "END"}, ""},
		{"a passed-length external function", []string{"CHARACTER*(*) F", "CALL S(F(1))", "END"}, "PASSEDLEN@1:21"},
		{"a CHARACTER function's length after its name", []string{"CHARACTER FUNCTION F*4(X)", "F = 'X'", "END"}, ""},
		{"a CHARACTER function's two lengths", []string{"CHARACTER*2 FUNCTION F*4(X)", "F = 'X'", "END"}, "TWOLENGTHS@1:29"},
		{"a passed-length function, any length", []string{"CHARACTER*2 F, S", "S = F(1)", "END", "CHARACTER*(*) FUNCTION F(X)", "END"}, ""},
		{"a CHARACTER function of another length", []string{"CHARACTER*2 F, S", "S = F(1)", "END", "CHARACTER*3 FUNCTION F(X)", "END"}, "FUNCTYPE@1:19"},
		{"a REAL*16 function as a REAL", []string{"X = F(1)", "END", "REAL*16 FUNCTION F(X)", "END"}, "FUNCTYPE@1:11"},
		{"a passed-length function as a REAL", []string{"X = F(1)", "END", "CHARACTER*(*) FUNCTION F(X)", "END"}, "FUNCTYPE@1:11"},
		{"a hidden argument isn't counted", []string{"REAL*16 D, F", "D = F(1.0)", "END", "REAL*16 FUNCTION F(X)", "END"}, ""},
		{"a hidden argument isn't counted, too few", []string{"REAL*16 F", "D = F()", "END", "REAL*16 FUNCTION F(X)", "END"}, "ARGCOUNT@2:11"},
		{"a bound naming a variable", []string{"DIMENSION A(N)", "END"}, "ADJNOTDUMMY@1:19"},
		{"a variable bound on a local array: automatic", []string{"SUBROUTINE S(N)", "DIMENSION A(N)", "END"}, ""},
		{"a variable bound on a main program's array", []string{"DIMENSION A(N)", "END"}, "ADJNOTDUMMY@1:19"},
		{"a REAL bound is converted", []string{"DIMENSION A(2.5)", "A(2) = 1", "END"}, ""},
		{"a LOGICAL bound", []string{"DIMENSION A(.TRUE.)", "END"}, "BADBOUND@1:19"},
		{"a CHARACTER bound", []string{"DIMENSION A('X')", "END"}, "BADBOUND@1:19"},
		{"an adjustable array", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N)", "END"}, ""},
		{"an adjustable lower bound", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N:5)", "END"}, ""},
		{"both bounds, and an expression", []string{"SUBROUTINE S(X, I, J)", "DIMENSION X(-I/2:I/2, J)", "END"}, ""},
		{"adjustable and assumed-size", []string{"SUBROUTINE S(A, N)", "DIMENSION A(1:N, 1:*)", "END"}, ""},
		{"adjustable arrays in a type statement", []string{"SUBROUTINE S(A, N)", "REAL A(N)", "END"}, ""},
		{"a REAL dummy in a bound", []string{"SUBROUTINE S(A, X)", "DIMENSION A(X)", "END"}, ""},
		{"a bound's name declared after, with its type", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N)", "INTEGER N", "END"}, ""},
		{"a bound's type changed", []string{"SUBROUTINE S(A, X)", "DIMENSION A(X)", "INTEGER X", "END"}, "BOUNDTYPE@3:15"},
		{"a bound's name not a dummy", []string{"SUBROUTINE S(A)", "DIMENSION A(N)", "END"}, "BOUNDVAR@2:19"},
		{"a bound's name an array", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N), N(3)", "END"}, "BOUNDREF@2:19"},
		{"a bound's name its own array", []string{"SUBROUTINE S(A)", "DIMENSION A(A)", "END"}, "BOUNDREF@2:19"},
		{"a bound's name a CHARACTER dummy", []string{"SUBROUTINE S(A, C)", "CHARACTER C", "DIMENSION A(C)", "END"}, "BADBOUND@3:19"},
		{"a bound's name a constant defined after", []string{"SUBROUTINE S(A)", "DIMENSION A(N)", "PARAMETER (N = 2)", "END"}, "BOUNDVAR@2:19"},
		{"a function in a bound", []string{"SUBROUTINE S(A, N)", "DIMENSION A(F(N))", "END"}, "BOUNDREF@2:19"},
		{"an array element in a bound", []string{"SUBROUTINE S(A, N)", "DIMENSION N(3), A(N(1))", "END"}, "BOUNDREF@2:25"},
		{"a comparison in a bound", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N .GT. 1)", "END"}, "BADBOUND@2:21"},
		{"a real power, not constant, no name", []string{"SUBROUTINE S(A)", "DIMENSION A(2.0 ** 0.5)", "END"}, "BADBOUND@2:23"},
		{"an adjustable array's subscripts counted", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N)", "A(1, 2) = 0", "END"}, "SUBSCRIPTS@3:7"},
		{"a bound's name with no type", []string{"SUBROUTINE S(A, N)", "IMPLICIT NONE", "REAL A", "DIMENSION A(N)", "END"}, "NOTYPE@1:23"},
		{"SIZEOF of an adjustable array", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N)", "I = SIZEOF(A)", "END"}, ""},
		{"SIZEOF of a passed-length adjustable array", []string{"SUBROUTINE S(A, N)", "CHARACTER*(*) A(N)", "I = SIZEOF(A)", "END"}, "BADARG@3:18"},
		{"an adjustable array written", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N)", "PRINT *, A", "END"}, ""},
		{"adjustable with an assumed size, written", []string{"SUBROUTINE S(A, N)", "DIMENSION A(N, *)", "PRINT *, A", "END"}, "NOSIZE@3:16"},
		{"a bound's name in COMMON", []string{"SUBROUTINE S(A)", "COMMON N", "DIMENSION A(N)", "END"}, ""},
		{"a bound's name in COMMON after it", []string{"SUBROUTINE S(A)", "DIMENSION A(N)", "COMMON N", "END"}, ""},
		{"a bound's name EQUIVALENCE puts in COMMON", []string{"SUBROUTINE S(A)", "COMMON K", "DIMENSION A(N)", "EQUIVALENCE (N, K)", "END"}, ""},
		{"a bound's array in COMMON", []string{"SUBROUTINE S(A)", "COMMON N(2)", "DIMENSION A(N)", "END"}, "BOUNDREF@3:19"},
		{"an ENTRY's dummies in bounds", []string{"SUBROUTINE S", "DIMENSION A(N), B(*)", "RETURN", "ENTRY E(A, B, N)", "END"}, ""},
		{"seven dimensions", []string{"DIMENSION A(2,2,2,2,2,2,2)", "A(1,1,1,1,1,1,1) = 1", "END"}, ""},
		{"eight dimensions", []string{"DIMENSION A(2,2,2,2,2,2,2,2)", "END"}, "TOOMANYDIMS@1:17"},
		{"too large an array", []string{"DIMENSION A(1000000000)", "END"}, "ARRAYSIZE@1:17"},
		{"too large once its type is known", []string{"DIMENSION A(300000000)", "REAL*8 A", "END"}, "ARRAYSIZE@1:17"},
		{"too large in seven dimensions", []string{"DIMENSION A(5000,5000,5000,5000,5000,5000,5000)", "END"}, "ARRAYSIZE@1:17"},
		{"the largest array", []string{"BYTE A(2147483647)", "END"}, ""},
		{"too large before its assumed size", []string{"SUBROUTINE S(A)", "DIMENSION A(1000000000, *)", "END"}, "ARRAYSIZE@2:17"},
		{"bounds out of order", []string{"DIMENSION A(5:1)", "END"}, "BOUNDORDER@1:21"},
		{"assumed size, not a dummy", []string{"DIMENSION A(*)", "END"}, "ASSUMEDSIZE@1:17"},
		{"assumed size, not the last", []string{"SUBROUTINE S(A)", "DIMENSION A(*, 2)", "END"}, "ASSUMEDSIZE@2:17"},
		{"a constant bound folded", []string{"DIMENSION A(2*3-1:10/2)", "A(5) = 1", "END"}, ""},
		{"the program's name typed", []string{"PROGRAM P", "INTEGER P", "END"}, "BADUSE@2:15"},
		{"the result dimensioned", []string{"FUNCTION F(X)", "DIMENSION F(3)", "F = X", "END"}, ""},
		{"the name with RESULT dimensioned", []string{"FUNCTION F(X) RESULT(R)", "DIMENSION F(3)", "R = X", "END"}, "BADUSE@2:17"},

		// IMPLICIT.
		{"IMPLICIT types names", []string{"IMPLICIT INTEGER (A-C), LOGICAL (L)", "A = 1.5", "IF (L) STOP", "END"}, ""},
		{"IMPLICIT types a dummy", []string{"SUBROUTINE S(D)", "IMPLICIT LOGICAL (D)", "IF (D) RETURN", "END"}, ""},
		{"IMPLICIT and a type statement", []string{"IMPLICIT LOGICAL (X)", "REAL X", "X = 1.5", "END"}, ""},
		{"IMPLICIT COMPLEX", []string{"IMPLICIT COMPLEX (D)", "D = 1", "END"}, ""},
		{"IMPLICIT CHARACTER", []string{"IMPLICIT CHARACTER*8 (T-V)", "PRINT *, T", "END"}, ""},
		{"IMPLICIT with a bad length", []string{"IMPLICIT INTEGER*3 (A)", "END"}, "BADLENGTH@1:16"},
		{"a letter typed twice", []string{"IMPLICIT INTEGER (A-C), REAL (B)", "END"}, "DUPIMPLICIT@1:37"},
		{"a letter typed twice by two statements", []string{"IMPLICIT INTEGER (A)", "IMPLICIT REAL (A)", "END"}, "DUPIMPLICIT@2:22"},
		{"IMPLICIT NONE and IMPLICIT", []string{"IMPLICIT NONE", "IMPLICIT REAL (A)", "END"}, "IMPLNONE@2:7"},
		{"IMPLICIT and IMPLICIT NONE", []string{"IMPLICIT REAL (A)", "IMPLICIT NONE", "END"}, "IMPLNONE@2:7"},
		{"IMPLICIT NONE twice", []string{"IMPLICIT NONE", "IMPLICIT NONE", "END"}, "IMPLNONE@2:7"},
		{"IMPLICIT NONE, all declared", []string{"IMPLICIT NONE", "INTEGER I", "REAL X", "I = 1", "X = I", "CALL S(X)", "END"}, ""},
		{"an undeclared name", []string{"IMPLICIT NONE", "INTEGER I", "I = J + 1", "I = J", "END"}, "NOTYPE@3:11"},
		{"an undeclared DO variable", []string{"IMPLICIT NONE", "DO 10 K = 1, 2", "10 CONTINUE", "END"}, "NOTYPE@2:13"},
		{"an undeclared function", []string{"IMPLICIT NONE", "REAL X", "X = F(1.0)", "END"}, "NOTYPE@3:11"},
		{"undeclared dummies and result", []string{"FUNCTION F(X)", "IMPLICIT NONE", "END"}, "NOTYPE@1:7 NOTYPE@1:18"},
		{"an undeclared statement function", []string{"IMPLICIT NONE", "F(X) = 1", "END"}, "NOTYPE@2:9 NOTYPE@2:7"},
		{"an untyped function's length, IMPLICIT NONE", []string{"FUNCTION F*4(X)", "IMPLICIT NONE", "REAL X", "END"}, "NOTYPE@1:7"},

		// Statement order (Figure 1-1).
		{"IMPLICIT after a type statement", []string{"INTEGER I", "IMPLICIT REAL (A)", "END"}, "ORDER@2:7"},
		{"IMPLICIT NONE after PARAMETER", []string{"PARAMETER (N = 1)", "IMPLICIT NONE", "END"}, "ORDER@2:7 NOTYPE@1:18"},
		{"PARAMETER between IMPLICITs", []string{"IMPLICIT REAL (A)", "PARAMETER (N = 1)", "IMPLICIT REAL (B)", "END"}, ""},
		{"IMPLICIT after an executable", []string{"X = 1", "IMPLICIT REAL (A)", "END"}, "LATEDECL@2:7"},
		{"DATA before IMPLICIT", []string{"DATA X /1.0/", "IMPLICIT INTEGER (I)", "END"}, "ORDER@2:7"},
		{"DATA among the specifications", []string{"REAL X", "DATA X /1.0/", "INTEGER I", "END"}, ""},
		{"DATA among the executables", []string{"X = 1", "DATA Y /2.0/", "END"}, ""},
		{"a declaration after a statement function", []string{"F(X) = X", "REAL Y", "END"}, "ORDER@2:7"},
		{"FORMAT and NAMELIST anywhere", []string{"10 FORMAT (I5)", "IMPLICIT REAL (A)", "NAMELIST /G/ A", "X = 1", "END"}, ""},
		{"COMMON after an executable", []string{"X = 1", "COMMON /C/ Y", "END"}, "LATEDECL@2:7"},

		// PARAMETER and constant expressions (section 4.11, appendix A.4).
		{"constants in declarations", []string{"PARAMETER (N = 10, L = N * 2)", "DIMENSION A(N), B(-N:L)", "CHARACTER*(L) C", "END"}, ""},
		{"constants in expressions", []string{"PARAMETER (N = 10, PI = 3.1415927)", "X = PI * N", "PRINT *, N, 2 ** N, MAX(N, 3)", "END"}, ""},
		{"a CHARACTER constant printed", []string{"CHARACTER*(*) T", "PARAMETER (T = 'HI')", "PRINT *, T, T // '!'", "END"}, ""},
		{"a COMPLEX constant used", []string{"COMPLEX D", "PARAMETER (D = (1.0, 2.0))", "X = D", "Y = D", "END"}, ""},
		{"a COMPLEX constant expression used", []string{"X = CMPLX(1.0, 2.0)", "END"}, ""},
		{"a constant defined twice", []string{"PARAMETER (N = 1)", "PARAMETER (N = 2)", "END"}, "DUPPARAM@2:18"},
		{"a constant assigned", []string{"PARAMETER (N = 1)", "N = 2", "END"}, "BADUSE@2:7"},
		{"a constant as a DO variable", []string{"PARAMETER (N = 1)", "DO 10 N = 1, 2", "10 CONTINUE", "END"}, "BADUSE@2:13"},
		{"a constant called", []string{"PARAMETER (N = 1)", "CALL N", "END"}, "BADUSE@2:12"},
		{"a constant with subscripts", []string{"PARAMETER (N = 1)", "I = N(1)", "END"}, "BADUSE@2:11"},
		{"a constant dimensioned", []string{"PARAMETER (N = 1)", "DIMENSION N(3)", "END"}, "BADUSE@2:17"},
		{"an array as a constant", []string{"DIMENSION N(3)", "PARAMETER (N = 1)", "END"}, ""},
		{"a dummy as a constant", []string{"SUBROUTINE S(N)", "PARAMETER (N = 1)", "END"}, "BADUSE@2:18"},
		{"a constant's type after it", []string{"PARAMETER (N = 1)", "REAL N", "END"}, "TYPEAFTER@2:12"},
		{"the old form's constant typed", []string{"REAL P", "PARAMETER P = 1", "END"}, "OLDPARAMTYPE@2:17"},
		{"the old form's constant typed after", []string{"PARAMETER P = 1", "REAL P", "END"}, "OLDPARAMTYPE@2:12"},
		{"the old form's type is its value's", []string{"IMPLICIT NONE", "PARAMETER P = 1, Q = 2.5", "INTEGER I", "I = P", "END"}, ""},
		{"a variable in a value", []string{"PARAMETER (N = M + 1)", "END"}, "NOTCONST@1:22"},
		{"a function in a value", []string{"PARAMETER (X = SQRT(2.0))", "END"}, "NOTCONST@1:22"},
		{"a REAL exponent in a value", []string{"PARAMETER (X = 2.0 ** 0.5)", "END"}, "NOTCONST@1:29"},
		{"a constant's value too large", []string{"PARAMETER (N = 2 ** 31)", "END"}, "INTRANGE@1:24"},
		{"zero to the power zero", []string{"PARAMETER (N = 0 ** 0)", "END"}, "UNDEFPOW@1:24"},
		{"a division by zero", []string{"PARAMETER (X = 1.0 / 0)", "END"}, "DIVZERO@1:26"},
		{"a power's reciprocal squared too far", []string{"PARAMETER (X = 0.5 ** (-100000))", "END"}, "REALRANGE@1:26"},
		{"a REAL*8 value out of range", []string{"PARAMETER (D = 1D39)", "END"}, "REALRANGE@1:22"},
		{"a CHARACTER value for an INTEGER", []string{"PARAMETER (N = 'AB')", "END"}, ""},
		{"an INTEGER value for a CHARACTER", []string{"CHARACTER*2 C", "PARAMETER (C = 1)", "END"}, "PARAMTYPE@2:22"},
		{"a REAL value for a LOGICAL", []string{"LOGICAL L", "PARAMETER (L = 1.0)", "END"}, "PARAMTYPE@2:22"},
		{"a variable in a COMPLEX constant", []string{"PARAMETER (C = (X, 1.0))", "END"}, "BADCOMPLEX@1:23"},
		{"an expression in a COMPLEX constant", []string{"PARAMETER (C = (1.0 + 1, 1.0))", "END"}, "BADCOMPLEX@1:27"},
		{"constants in a COMPLEX constant", []string{"COMPLEX C", "PARAMETER (R = 1.0, C = (R, -R))", "END"}, ""},
		{"a variable in a COMPLEX constant, executed", []string{"Y = 1", "C = (Y, 1.0)", "END"}, "BADCOMPLEX@2:12"},
		{"a COMPLEX comparison", []string{"PARAMETER (L = (1.0, 2.0) .LT. (1.0, 2.0))", "END"}, "BADOPERAND@1:33"},
		{"an intrinsic's arguments counted", []string{"PARAMETER (N = MOD(1))", "END"}, "INTRINARGS@1:22"},
		{"an intrinsic's arguments of two types", []string{"PARAMETER (N = MAX(1, 2.0))", "END"}, "BADARG@1:29"},
		{"ICHAR of a long string", []string{"PARAMETER (N = ICHAR('AB'))", "END"}, "BADARG@1:28"},
		{"CHAR out of range", []string{"CHARACTER C", "PARAMETER (C = CHAR(256))", "END"}, "BADARG@2:27"},
		{"a reserved operand's bits", []string{"PARAMETER (X = '8000'X)", "END"}, "BADTYPELESS@1:22"},
		{"a typeless constant executed", []string{"I = '1F'X", "END"}, ""},
		{"a constant under IMPLICIT NONE", []string{"IMPLICIT NONE", "PARAMETER (N = 1)", "END"}, "NOTYPE@2:18"},
		{"a constant as an adjustable bound", []string{"SUBROUTINE S(A)", "PARAMETER (N = 3)", "DIMENSION A(N)", "END"}, ""},

		// Names.
		{"a variable called", []string{"X = 1", "CALL X", "END"}, "BADUSE@2:12"},
		{"an array called", []string{"DIMENSION A(3)", "CALL A(1)", "END"}, "BADUSE@2:12"},
		{"a subroutine as a variable", []string{"CALL S", "S = 1", "END"}, "BADUSE@2:7"},
		{"a subroutine as a function", []string{"CALL S", "X = S(1)", "END"}, "BADUSE@2:11"},
		{"a function called", []string{"X = F(1)", "CALL F(2)", "END"}, "BADUSE@2:12"},
		{"a function as a variable", []string{"X = F(1)", "Y = F", "END"}, "BADUSE@2:11"},
		{"the program's name as a variable", []string{"PROGRAM P", "P = 1", "END"}, "BADUSE@2:7"},
		{"a subroutine calling itself", []string{"SUBROUTINE S", "CALL S", "END"}, "RECURSIVE@2:12"},
		{"a function referring to itself", []string{"FUNCTION F(X)", "F = F(X - 1)", "END"}, "RECURSIVE@2:11"},
		{"a function calling itself", []string{"FUNCTION F(X)", "CALL F", "END"}, "RECURSIVE@2:12"},

		// RECURSIVE and RESULT (the HP Fortran manual's 8.5.1.1, 8.5.2.1, 8.11;
		// docs/planning/PHASE-89).
		{"a recursive subroutine calling itself", []string{"RECURSIVE SUBROUTINE S(N)", "IF (N .GT. 0) CALL S(N - 1)", "END"}, ""},
		{"a recursive subroutine calling its entry point", []string{"RECURSIVE SUBROUTINE S(N)", "CALL E(N)", "ENTRY E(M)", "CALL S(M)", "END"}, ""},
		{"a recursive subroutine's call counted", []string{"RECURSIVE SUBROUTINE S(N)", "CALL S", "END"}, "ARGCOUNT@2:12"},
		{"a recursive subroutine as a function", []string{"RECURSIVE SUBROUTINE S(N)", "X = S(N)", "END"}, "BADUSE@2:11"},
		{"a recursive function referring to itself", []string{"RECURSIVE FUNCTION F(X)", "F = X * F(X - 1)", "END"}, ""},
		{"a recursive function's value", []string{"INTEGER RECURSIVE FUNCTION F(N)", "F = 1", "IF (N .GT. 1) F = N * F(N - 1)", "END"}, ""},
		{"a recursive function's reference counted", []string{"RECURSIVE FUNCTION F(X)", "F = F(X, X)", "END"}, "ARGCOUNT@2:11"},
		{"a recursive function's substring is its value", []string{"RECURSIVE CHARACTER*4 FUNCTION C(N)", "C = 'ABCD'", "C(1:1) = C(N:N)", "END"}, ""},
		{"a recursive function's entry point", []string{"RECURSIVE FUNCTION F(X)", "F = G(X)", "ENTRY G(Y)", "G = Y", "END"}, ""},
		{"a recursive function called", []string{"RECURSIVE FUNCTION F(X)", "CALL F(X)", "END"}, "BADUSE@2:12"},
		{"RESULT's variable", []string{"RECURSIVE FUNCTION FACT(P) RESULT(L)", "INTEGER P, L", "L = 1", "IF (P .GT. 1) L = P * FACT(P - 1)", "END"}, ""},
		{"RESULT's variable has the header's type", []string{"RECURSIVE INTEGER*2 FUNCTION F(P) RESULT(L)", "L = F(P)", "END"}, ""},
		{"RESULT in a function that isn't recursive", []string{"FUNCTION F(P) RESULT(L)", "L = F(P)", "END"}, "RECURSIVE@2:11"},
		{"RESULT's function as a variable", []string{"RECURSIVE FUNCTION F(P) RESULT(L)", "F = 1", "END"}, "BADUSE@2:7"},
		{"RESULT's variable with subscripts", []string{"RECURSIVE FUNCTION F(P) RESULT(L)", "L = L(1)", "END"}, "NOTARRAY@2:11"},
		{"RESULT's function declared", []string{"RECURSIVE FUNCTION F(P) RESULT(L)", "INTEGER F", "L = 1", "END"}, "RESULTDECL@2:15"},
		{"RESULT named for its function", []string{"FUNCTION F(P) RESULT(F)", "F = 1", "END"}, "RESULTSAME@1:28"},
		{"RESULT named for a dummy", []string{"FUNCTION F(P) RESULT(P)", "P = 1", "END"}, "BADUSE@1:18"},
		{"RESULT on a subroutine's ENTRY", []string{"SUBROUTINE S", "ENTRY E() RESULT(R)", "END"}, "RESULTSUB@2:24"},
		{"RESULT on an ENTRY", []string{"RECURSIVE FUNCTION F(X)", "F = 1", "RETURN", "ENTRY G(Y) RESULT(R)", "R = G(Y - 1)", "END"}, ""},
		{"RESULT on an ENTRY named for another result", []string{"FUNCTION F(X) RESULT(R)", "R = 1", "ENTRY G(Y) RESULT(R)", "END"}, "RESULTNAME@3:25"},
		{"a recursive statement function", []string{"RECURSIVE FUNCTION F(X)", "G(Y) = G(Y) + 1", "F = 1", "END"}, "RECURSIVE@2:14"},
		{"a variable with subscripts", []string{"X = 1", "Y = X(2)", "END"}, "NOTARRAY@2:11"},
		{"assignment to a non-array element", []string{"X = 1", "B(2) = 1", "END"}, "NOTARRAY@2:7"},
		{"a statement function", []string{"F(X) = X + 1", "Y = F(2.0)", "END"}, ""},
		{"a statement function after declarations", []string{"DIMENSION A(3)", "F(X) = X + 1", "A(1) = F(2.0)", "END"}, ""},
		{"a statement function's dummy named for an array", []string{"DIMENSION A(3)", "F(A) = A + 1", "Y = F(1.0)", "END"}, ""},
		{"a statement function's dummy with subscripts", []string{"DIMENSION A(3)", "F(A) = A(1)", "END"}, "NOTARRAY@2:14"},
		{"a statement function's dummy isn't the unit's name", []string{"F(N) = N", "PRINT *, N", "END"}, ""},
		{"a statement function's dummy is left no symbol", []string{"IMPLICIT NONE", "REAL F, N", "F(N) = N", "Y = 1", "END"}, "NOTYPE@4:7"},
		{"a statement function's dummy under IMPLICIT NONE", []string{"IMPLICIT NONE", "REAL F", "F(X) = 1.0", "END"}, "NOTYPE@3:9"},
		{"a statement function's dummy of a passed length", []string{"SUBROUTINE S(C)", "CHARACTER*(*) C", "L(C) = 1", "END"}, "STMTFUNCLEN@3:9"},
		{"a statement function of a passed length", []string{"CHARACTER*(*) F", "F(X) = 'A'", "END"}, "PASSEDLEN@1:21"},
		{"a statement function's value of another kind", []string{"CHARACTER*3 S", "F(S) = S", "END"}, "ASSIGNTYPE@2:7"},
		{"a statement function's CHARACTER value from a number", []string{"CHARACTER*3 F", "F(X) = X", "END"}, "ASSIGNTYPE@2:7"},
		{"a statement function's constant out of range", []string{"BYTE F", "F(X) = 300", "Y = F(1.0)", "END"}, "INTRANGE@2:14"},
		{"a statement function's error is reported once", []string{"F(X) = X + G", "G(Y) = Y", "END"}, "BADUSE@1:18"},
		{"a statement function using itself", []string{"F(X) = F(X) + 1", "END"}, "RECURSIVE@1:14"},
		{"a statement function using a later one", []string{"F(X) = G(X)", "G(X) = X", "END"}, "STMTFUNCLATE@1:14"},
		{"a statement function using an earlier one", []string{"F(X) = X", "G(X) = F(X) + 1", "Y = G(F(1.0))", "END"}, ""},
		{"a statement function given too few", []string{"F(X, Y) = X + Y", "Z = F(1.0)", "END"}, "ARGCOUNT@2:11"},
		{"a statement function given too many", []string{"F(X) = X", "Z = F(1.0, 2.0)", "END"}, "ARGCOUNT@2:11"},
		{"a statement function given another type", []string{"AVG(A, B, C) = (A + B + C) / 3.", "INTEGER LAB2", "FINAL = AVG(1., 2., LAB2)", "END"}, "ORDER@2:7 STMTFUNCARG@3:27"},
		{"a statement function given INTEGER for REAL", []string{"F(X) = X", "Y = F(1)", "END"}, "STMTFUNCARG@2:13"},
		{"a statement function given REAL*8 for REAL", []string{"F(X) = X", "Y = F(1D0)", "END"}, "STMTFUNCARG@2:13"},
		{"a statement function given a long constant", []string{"INTEGER*2 N", "F(N) = N", "Y = F(70000)", "END"}, "STMTFUNCARG@3:13"},
		{"a statement function given a word constant", []string{"INTEGER*2 N", "F(N) = N", "Y = F(7)", "END"}, ""},
		{"a statement function given another CHARACTER length", []string{"CHARACTER*3 S", "CHARACTER*9 T", "L(S) = 1", "Y = L(T)", "END"}, ""},
		{"a statement function given no argument", []string{"F(X, Y) = X + Y", "Z = F(1.0, )", "END"}, "NULLSTMTARG@2:11"},
		{"a statement function given a label", []string{"F(X) = X", "Z = F(*10)", "10 END"}, "SYNTAX@2:13"},
		{"a statement function given an array", []string{"DIMENSION A(3)", "F(X) = X", "Z = F(A)", "END"}, "NEEDSUBSCRIPT@3:13"},
		{"a statement function passed", []string{"F(X) = X", "CALL S(F)", "END"}, "BADUSE@2:14"},
		{"a statement function's argument %VAL", []string{"F(X) = X", "Z = F(%VAL(1.0))", "END"}, "BUILTINPLACE@2:13"},
		{"a statement function's definition labeled", []string{"F(X) = X", "GO TO 10", "END"}, "UNDEFLBL@2:13"},
		{"a statement function, with no arguments", []string{"F() = 2.0", "Y = F()", "END"}, ""},
		{"a statement function in a PARAMETER", []string{"F(X) = X", "PARAMETER (P = F(1.0))", "END"}, "ORDER@2:7 NOTCONST@2:22"},
		{"a statement function with a constant argument", []string{"AVG(A, B, 3.) = (A + B) / 3.", "END"}, "NOTARRAY@1:7"},
		{"a statement function after an executable", []string{"Y = 1", "F(X) = X", "END"}, "NOTARRAY@2:7"},
		{"a statement function defined twice", []string{"F(X) = X", "F(Y) = Y", "END"}, "DUPSTMTFUNC@2:7"},
		{"a statement function's dummy twice", []string{"F(X, X) = X", "END"}, "DUPDUMMY@1:12"},
		{"a statement function called", []string{"F(X) = X", "CALL F(1.0)", "END"}, "BADUSE@2:12"},
		{"a statement function as a variable", []string{"F(X) = X", "Y = F", "END"}, "BADUSE@2:11"},
		{"a statement function assigned", []string{"F(X) = X", "Y = 1", "F(2) = 3", "END"}, "BADUSE@3:7"},
		{"an intrinsic's name as a statement function", []string{"SINH(X) = X", "Y = SINH(1.0)", "END"}, ""},
		{"the result as a statement function", []string{"FUNCTION F(X)", "F(Y) = Y", "END"}, "BADUSE@2:7"},
		{"a dummy's element assigned first", []string{"SUBROUTINE S(A)", "A(1) = 2", "END"}, "NOTARRAY@2:7"},
		{"a whole array in an expression", []string{"DIMENSION A(3)", "X = A + 1", "END"}, "NOTSCALAR@2:13"},
		{"a whole array assigned", []string{"DIMENSION A(3)", "A = 1", "END"}, ""},
		{"too many subscripts", []string{"DIMENSION A(3)", "X = A(1, 2)", "END"}, "SUBSCRIPTS@2:11"},
		{"too few subscripts", []string{"DIMENSION A(3, 3)", "X = A(1)", "END"}, "SUBSCRIPTS@2:11"},
		{"an intrinsic function", []string{"X = SQRT(2.0)", "END"}, ""},
		{"an intrinsic as an array", []string{"DIMENSION SQRT(3)", "X = SQRT(2)", "END"}, ""},
		{"a system subroutine", []string{"CALL EXIT", "END"}, ""},
		{"a system function", []string{"X = RAN(I)", "END"}, ""},
		{"a dummy procedure called", []string{"SUBROUTINE S(P)", "CALL P", "END"}, ""},
		{"a dummy function", []string{"SUBROUTINE S(P)", "X = P(1)", "END"}, ""},
		{"a dummy procedure named as a unit of the file", []string{"SUBROUTINE S(P)", "INTEGER P", "EXTERNAL P", "I = P(1, 2)", "END", "REAL FUNCTION P(X)", "P = X", "END"}, ""},
		{"a dummy function passed on with EXTERNAL", []string{"SUBROUTINE S(P)", "EXTERNAL P", "X = P(1)", "CALL T(P)", "END"}, ""},
		{"a dummy function passed on after a reference", []string{"SUBROUTINE S(P)", "X = P(1)", "CALL T(P)", "END"}, ""},
		{"a dummy function that is also a variable", []string{"SUBROUTINE S(P)", "X = P(1)", "Y = P", "END"}, "BADUSE@3:11"},
		{"a dummy procedure both called and a function", []string{"SUBROUTINE S(P)", "CALL P", "X = P(1)", "END"}, "BADUSE@3:11"},
		{"an EXTERNAL name under IMPLICIT NONE", []string{"IMPLICIT NONE", "EXTERNAL F", "CALL S(F)", "END"}, ""},
		{"an EXTERNAL function under IMPLICIT NONE", []string{"IMPLICIT NONE", "EXTERNAL F", "CALL S(F(1))", "END"}, "NOTYPE@2:16"},
		{"an EXTERNAL name in a list", []string{"EXTERNAL F", "PRINT *, F", "END"}, "BADUSE@2:16"},
		{"a function not EXTERNAL passed", []string{"X = F(1)", "CALL S(F)", "END"}, "BADUSE@2:14"},
		{"a Hollerith constant passed", []string{"CALL S(4HABCD)", "END"}, ""},
		{"a Hollerith constant passed to a number", []string{"CALL S(4HABCD)", "END", "SUBROUTINE S(X)", "END"}, ""},
		{"a Hollerith constant passed to a CHARACTER dummy", []string{"CALL S(4HABCD)", "END", "SUBROUTINE S(X)", "CHARACTER*(*) X", "END"}, "HOLLCHAR@1:14"},
		{"a Hollerith constant in an expression", []string{"X = 4HABCD + 1", "END"}, ""},
		{"%VAL of an integer, a logical, and a REAL*4", []string{"LOGICAL*1 L", "INTEGER*2 N", "CALL S(%VAL(I), %VAL(L), %VAL(N), %VAL(X), %VAL(1.5), %VAL(I+1))", "END"}, ""},
		{"%VAL of a REAL*8", []string{"REAL*8 D", "CALL S(%VAL(D))", "END"}, "BUILTINARG@2:14"},
		{"%VAL of a REAL*16", []string{"REAL*16 D", "CALL S(%VAL(D))", "END"}, "BUILTINARG@2:14"},
		{"%VAL of a COMPLEX", []string{"COMPLEX Z", "CALL S(%VAL(Z))", "END"}, "BUILTINARG@2:14"},
		{"%VAL of a CHARACTER", []string{"CALL S(%VAL('A'))", "END"}, "BUILTINARG@1:14"},
		{"%VAL of an array", []string{"DIMENSION A(3)", "CALL S(%VAL(A))", "END"}, "BUILTINARG@2:14"},
		{"%VAL of a procedure", []string{"EXTERNAL F", "CALL S(%VAL(F))", "END"}, "BUILTINARG@2:14"},
		{"%REF and %DESCR of anything else", []string{"REAL*8 D", "COMPLEX Z", "DIMENSION A(3)", "EXTERNAL F", "CALL S(%REF(D), %REF(Z), %REF('A'), %REF(A), %REF(F))", "CALL S(%DESCR(D), %DESCR(Z), %DESCR('A'), %DESCR(A), %DESCR(F))", "END"}, ""},
		{"%VAL of a Hollerith constant", []string{"CALL S(%VAL(4HABCD))", "END"}, "BUILTINARG@1:14"},
		{"%REF of a Hollerith constant", []string{"CALL S(%REF(4HABCD))", "END"}, "BUILTINARG@1:14"},
		{"%DESCR of a Hollerith constant", []string{"CALL S(%DESCR(4HABCD))", "END"}, "BUILTINARG@1:14"},
		{"%VAL of a value", []string{"X = %VAL(Y)", "END"}, "BUILTINPLACE@1:11"},
		{"%REF in an expression", []string{"X = F(1 + %REF(Y))", "END"}, "BUILTINPLACE@1:17"},
		{"%DESCR in an intrinsic's list", []string{"X = SQRT(%DESCR(Y))", "END"}, "BUILTINPLACE@1:16"},
		{"%VAL of %REF", []string{"CALL S(%VAL(%REF(I)))", "END"}, "BUILTINPLACE@1:19"},
		{"%VAL of %LOC", []string{"CALL S(%VAL(%LOC(I)))", "END"}, ""},
		{"%LOC in an expression", []string{"DIMENSION A(3)", "EXTERNAL F", "I = %LOC(X) + %LOC(A) + %LOC(A(2)) + %LOC(F)", "END"}, ""},
		{"%LOC of a substring", []string{"CHARACTER*4 S", "I = %LOC(S(2:3))", "END"}, ""},
		{"%LOC of an expression", []string{"I = %LOC(X+1)", "END"}, "LOCARG@1:11"},
		{"%LOC of a constant", []string{"I = %LOC(1)", "END"}, "LOCARG@1:11"},
		{"%LOC of a parenthesized variable", []string{"I = %LOC((X))", "END"}, "LOCARG@1:11"},
		{"%LOC isn't a constant", []string{"PARAMETER (P = %LOC(X))", "END"}, "NOTCONST@1:22"},

		// Expressions.
		{"** of a CHARACTER", []string{"CHARACTER S", "X = S ** 3", "END"}, "CHARNUMBER@2:11"},
		{"** compiles", []string{"X = Y ** 3 + 2 ** I + Y ** Y", "END"}, ""},
		{"//", []string{"PRINT *, 'A' // C", "END"}, "BADOPERAND@1:20"},
		{"// of a number", []string{"CHARACTER*2 S", "PRINT *, S // 1", "END"}, "BADOPERAND@2:18"},
		{"// of variables", []string{"CHARACTER*2 S, T", "PRINT *, S // T // 'X'", "END"}, ""},
		{".EQV.", []string{"L = L .EQV. L", "END"}, ""},
		{".XOR. of REALs", []string{"L = X .XOR. Y", "END"}, "BADOPERAND@1:13"},
		{".NEQV. of a logical and a REAL", []string{"LOGICAL L", "L = L .NEQV. Y", "END"}, "BADOPERAND@2:13"},
		{".AND. of REALs", []string{"L = X .AND. Y", "END"}, "BADOPERAND@1:13"},
		{".NOT. of a REAL", []string{"L = .NOT. X", "END"}, "BADOPERAND@1:11"},
		{"a character constant assigned", []string{"X = 'AB'", "END"}, ""},
		{"a character constant added", []string{"X = 1 + 'AB'", "END"}, ""},
		{"a character constant passed", []string{"CALL S('AB')", "END"}, ""},
		{"a character constant passed to a numeric dummy", []string{"CALL S('AB')", "END", "SUBROUTINE S(X)", "END"}, ""},
		{"a character constant passed to a CHARACTER dummy", []string{"CALL S('AB')", "END", "SUBROUTINE S(X)", "CHARACTER*(*) X", "END"}, ""},
		{"a passed-length substring", []string{"SUBROUTINE S(X)", "CHARACTER*(*) X", "PRINT *, X(2:), X(I:3), X(:I)", "END"}, ""},
		{"a passed-length substring from 0", []string{"SUBROUTINE S(X)", "CHARACTER*(*) X", "PRINT *, X(0:2)", "END"}, "SUBLOW@3:16"},
		{"a passed-length substring backward", []string{"SUBROUTINE S(X)", "CHARACTER*(*) X", "PRINT *, X(3:2)", "END"}, "SUBORDER@3:16"},
		{"a REAL condition", []string{"IF (X) STOP", "END"}, "NOTLOGICAL@1:11"},
		{"an INTEGER too big", []string{"I = 2147483648", "END"}, "INTRANGE@1:11"},
		{"INTEGER's smallest", []string{"I = -2147483648", "END"}, ""},
		{"an overflow folded", []string{"I = 2147483647 + 1", "END"}, "INTRANGE@1:22"},
		{"a REAL too big", []string{"X = 1E39", "END"}, "REALRANGE@1:11"},
		{"a REAL too small", []string{"X = 1E-39", "END"}, "REALRANGE@1:11"},
		{"a COMPLEX constant", []string{"X = (1.0, 2.0)", "END"}, ""},
		{"a REAL product too big", []string{"X = 1E38 * 10", "END"}, "REALRANGE@1:16"},
		{"a REAL quotient too small", []string{"X = 1E-38 / 1E10", "END"}, ""},
		{"divide by zero", []string{"I = 1 / 0", "END"}, "DIVZERO@1:13"},
		{"divide by zero, REAL", []string{"X = 1.0 / 0", "END"}, "DIVZERO@1:15"},
		{"a REAL too big for INTEGER", []string{"I = 3E9", "END"}, "INTRANGE@1:11"},

		// Statements.
		{"RETURN in a main program", []string{"RETURN", "END"}, "MAINRETURN@1:7"},
		{"formatted PRINT", []string{"PRINT 10, X", "10 FORMAT (F8.2)", "END"}, ""},
		{"a unit number", []string{"WRITE (6,*) X", "END"}, ""},
		{"unformatted WRITE", []string{"DIMENSION A(2)", "WRITE (1) X, 'AB', (A(I), I = 1, 2)", "END"}, ""},
		{"unformatted READ", []string{"DIMENSION A(2)", "READ (1, END=10, ERR=10, IOSTAT=I) X, A", "READ (1)", "10 END"}, ""},
		{"unformatted WRITE to *", []string{"WRITE (*) X", "END"}, "UNFUNIT@1:14"},
		{"unformatted WRITE to an internal file", []string{"CHARACTER*8 S", "WRITE (S) X", "END"}, "UNFUNIT@2:14"},
		{"a REAL format", []string{"WRITE (*,F) X", "END"}, "BADFORMAT@1:16"},
		{"an assumed-size array written", []string{"SUBROUTINE S(A)", "DIMENSION A(*)", "PRINT *, A", "END"}, "NOSIZE@3:16"},

		// I/O statements, FORMAT, and NAMELIST (Phase 80).
		{"a FORMAT's syntax", []string{"10 FORMAT (1X I3)", "END"}, "FMTSYNTAX@1:18"},
		{"a FORMAT after its last parenthesis", []string{"10 FORMAT (I3) X", "END"}, "FMTSYNTAX@1:19"},
		{"a FORMAT without a label", []string{"FORMAT (I5)", "END"}, "FMTLABEL@1:7"},
		{"a FORMAT ending a loop", []string{"DO 10 I = 1, 2", "10 FORMAT (I5)", "END"}, "DOTERM@2:7"},
		{"a format label on a CONTINUE", []string{"PRINT 10, X", "10 CONTINUE", "END"}, "NOTFORMAT@1:13"},
		{"an undefined format label", []string{"PRINT 10, X", "END"}, "UNDEFLBL@1:13"},
		{"a REAL unit", []string{"WRITE (1.5, *) X", "END"}, "BADUNIT@1:14"},
		{"a constant read into", []string{"PARAMETER (N = 3)", "READ *, 3, N, X + 1", "END"}, "BADINPUT@2:15 BADINPUT@2:18 BADINPUT@2:23"},
		{"a whole array and a substring read", []string{"CHARACTER*8 S", "DIMENSION A(3)", "READ *, A, S(2:3)", "END"}, ""},
		{"a DO variable read in its loop", []string{"DO 10 I = 1, 2", "READ *, I", "10 CONTINUE", "END"}, "DOVARSET@2:15"},
		{"a REAL IOSTAT", []string{"READ (5, *, IOSTAT=X) I", "END"}, "BADIOSTAT@1:19"},
		{"END= and ERR= as jumps", []string{"READ (5, *, END=10, ERR=20) I", "IF (L) THEN", "10 CONTINUE", "END IF", "20 FORMAT (I5)", "END"}, "INTOBLOCK@1:23 NOTEXEC@1:31"},
		{"namelist to an internal file", []string{"CHARACTER*80 S", "NAMELIST /G/ X", "WRITE (S, NML=G)", "END"}, "NMLINTERNAL@3:14"},
		{"a namelist that isn't one", []string{"READ (5, NML=Q)", "END"}, "NOTNAMELIST@1:20"},
		{"ERRSNS", []string{"INTEGER*2 J(2)", "CALL ERRSNS(I, , K, L, M)", "CALL ERRSNS(J(1), J(2))", "CALL ERRSNS", "END"}, ""},
		{"ERRSNS of a REAL", []string{"CALL ERRSNS(X)", "END"}, "ERRSNSARG@1:19"},
		{"ERRSNS of an expression", []string{"CALL ERRSNS(I + 1, (J))", "END"}, "ERRSNSARG@1:21 ERRSNSARG@1:27"},
		{"ERRSNS of both lengths", []string{"INTEGER*2 J", "CALL ERRSNS(I, J)", "END"}, "ERRSNSLEN@2:22"},
		{"ERRSNS of six", []string{"CALL ERRSNS(I, J, K, L, M, N)", "END"}, "ERRSNSCOUNT@1:12"},
		{"ERRSNS a unit of the file", []string{"CALL ERRSNS(X)", "END", "SUBROUTINE ERRSNS(Y)", "END"}, ""},
		{"DATE and TIME", []string{"BYTE B(9)", "CHARACTER*9 C(2)", "CALL DATE(B)", "CALL DATE(B(1))", "CALL DATE(C)", "CALL TIME(C(1)(2:4))", "CALL TIME(R8)", "END"}, ""},
		{"DATE of a constant", []string{"CALL DATE('ABC')", "END"}, "SYSARG@1:17"},
		{"DATE of an expression", []string{"CALL TIME((A))", "END"}, "SYSARG@1:18"},
		{"DATE of nothing", []string{"CALL DATE", "END"}, "SYSCOUNT@1:12"},
		{"DATE of null", []string{"CALL DATE(,)", "END"}, "SYSCOUNT@1:12"},
		{"IDATE", []string{"INTEGER*2 J(3)", "CALL IDATE(I, K, L)", "CALL IDATE(J(1), J(2), J(3))", "END"}, ""},
		{"IDATE of both lengths", []string{"INTEGER*2 J", "CALL IDATE(I, J, K)", "END"}, "SYSLEN@2:21"},
		{"IDATE of a REAL", []string{"CALL IDATE(I, X, K)", "END"}, "SYSARG@1:21"},
		{"IDATE of two", []string{"CALL IDATE(I, J)", "END"}, "SYSCOUNT@1:12"},
		{"IDATE with a null", []string{"CALL IDATE(I, , K)", "END"}, "SYSARG@1:12"},
		{"EXIT", []string{"INTEGER*2 J", "CALL EXIT", "CALL EXIT(3)", "CALL EXIT(I + 1)", "CALL EXIT(J)", "END"}, ""},
		{"EXIT of a REAL", []string{"CALL EXIT(X)", "END"}, "SYSARG@1:17"},
		{"EXIT of two", []string{"CALL EXIT(1, 2)", "END"}, "SYSCOUNT@1:12"},
		{"MVBITS", []string{"INTEGER*2 K, L, M", "CALL MVBITS(I, 1, 3, J, 4)", "CALL MVBITS(K, 1, I + 1, L, M)", "END"}, ""},
		{"MVBITS of both lengths", []string{"INTEGER*2 K", "CALL MVBITS(I, 1, 3, K, 4)", "END"}, "SYSLEN@2:19"},
		{"MVBITS of an expression", []string{"INTEGER*2 K", "CALL MVBITS(K + 1, 1, 3, K, 4)", "CALL MVBITS(7, 1, 3, K, 4)", "END"}, ""},
		{"MVBITS of a word constant", []string{"INTEGER*2 K", "CALL MVBITS(70000, 1, 3, K, 4)", "END"}, "INTRANGE@2:19"},
		{"MVBITS by keyword", []string{"CALL MVBITS(TO=J, FROM=I, LEN=3, FROMPOS=1, TOPOS=4)", "END"}, ""},
		{"MVBITS without TOPOS", []string{"CALL MVBITS(TO=J, FROM=I, LEN=3, FROMPOS=1)", "END"}, "MISSINGARG@1:12"},
		{"MVBITS on arrays", []string{"DIMENSION IA(4), IB(4)", "CALL MVBITS(IA, 0, 4, IB(1:4), IA)", "CALL MVBITS(1, 0, 4, IB, 2)", "END"}, ""},
		{"MVBITS to a scalar of an array", []string{"DIMENSION IA(4)", "CALL MVBITS(IA, 0, 4, J, 0)", "END"}, "SYSARG@2:29"},
		{"MVBITS of arrays not conforming", []string{"DIMENSION IA(4), IB(5)", "CALL MVBITS(IA, 0, 4, IB, 0)", "END"}, "NOTCONFORM@2:12"},
		{"MVBITS to a constant", []string{"CALL MVBITS(I, 1, 3, 4, 5)", "END"}, "SYSARG@1:28"},
		{"MVBITS of a REAL length", []string{"CALL MVBITS(I, 1, 3.0, J, 5)", "END"}, "SYSARG@1:25"},
		{"MVBITS of four", []string{"CALL MVBITS(I, 1, 3, J)", "END"}, "INTRINSUBARGS@1:12"},
		{"RAN and SECNDS", []string{"REAL SECNDS", "DIMENSION L(2)", "X = RAN(I) + RAN(L(2))", "Y = SECNDS(0.0)", "Z = SECNDS(Y + 1.0)", "END"}, ""},
		{"INTEGER RAN", []string{"INTEGER RAN", "I = RAN(K)", "END"}, ""},
		{"RAN of a constant", []string{"X = RAN(1)", "END"}, "SYSARG@1:11"},
		{"RAN of a word", []string{"INTEGER*2 J", "X = RAN(J)", "END"}, "SYSARG@2:11"},
		{"SECNDS of an integer", []string{"X = SECNDS(0)", "END"}, "SYSARG@1:11"},
		{"SECNDS of nothing", []string{"X = SECNDS()", "END"}, "SYSCOUNT@1:11"},
		{"system subroutine with an EXTERNAL", []string{"EXTERNAL DATE", "CALL DATE(1, 2, 3)", "END"}, ""},
		{"system function with an EXTERNAL", []string{"EXTERNAL SECNDS", "X = SECNDS(1, 2)", "END"}, ""},
		{"system function a unit of the file", []string{"X = RAN(1.0)", "END", "FUNCTION RAN(Y)", "RAN = Y", "END"}, ""},
		{"a namelist defined twice", []string{"NAMELIST /G/ X, /G/ Y", "END"}, "NMLTWICE@1:24"},
		{"a namelist's dummy", []string{"SUBROUTINE S(X)", "NAMELIST /G/ X", "END"}, "NMLDUMMY@2:17"},
		{"a namelist's constant", []string{"PARAMETER (N = 3)", "NAMELIST /G/ N", "END"}, "NMLITEM@2:17"},
		{"ENCODE with *", []string{"DIMENSION B(5)", "ENCODE (5, *, B) I", "END"}, "CODEFORMAT@2:18"},
		{"ENCODE into a constant", []string{"10 FORMAT (I5)", "ENCODE (5, 10, 'ABC') I", "END"}, "BADBUFFER@2:22"},
		{"ENCODE with a REAL count", []string{"10 FORMAT (I5)", "DIMENSION B(5)", "ENCODE (X, 10, B) I", "END"}, "BADCOUNT@3:15"},
		{"a CHARACTER format expression", []string{"CHARACTER*2 S", "10 FORMAT (I<S>)", "PRINT 10, 1", "END"}, "BADVFE@2:17"},
		{"a LOGICAL format expression", []string{"LOGICAL L", "10 FORMAT (I<L>)", "PRINT 10, 1", "END"}, "BADVFE@2:17"},
		{"an array as a format expression", []string{"DIMENSION A(2)", "10 FORMAT (I<A>)", "PRINT 10, 1", "END"}, "NEEDSUBSCRIPT@2:17"},
		{"a format expression with an error", []string{"10 FORMAT (I<J+>)", "END"}, "SYNTAX@1:21"},
		{"a format expression as H's count", []string{"10 FORMAT (<N>HA)", "END"}, "FMTSYNTAX@1:15"},
		{"format expressions that are fine", []string{"10 FORMAT (<N>(I<J+1>.<K>), F<X>.<F(Y)>, <M>X, T<M>, -<M>P)", "PRINT 10, 1", "END"}, ""},
		{"a format in an INTEGER*2", []string{"INTEGER*2 K", "PRINT K, 1", "END"}, "BADFORMAT@2:13"},

		// IF blocks.
		{"ELSE with no IF", []string{"ELSE", "END"}, "NOIF@1:7"},
		{"END IF with no IF", []string{"END IF", "END"}, "NOIF@1:7"},
		{"an IF with no END IF", []string{"IF (L) THEN", "X = 1", "END"}, "NOENDIF@1:7"},
		{"ELSE IF after ELSE", []string{"IF (L) THEN", "ELSE", "ELSE IF (L) THEN", "END IF", "END"}, "ELSEORDER@3:7"},
		{"two ELSEs", []string{"IF (L) THEN", "ELSE", "ELSE", "END IF", "END"}, "ELSEORDER@3:7"},
		{"a loop across ELSE", []string{"IF (L) THEN", "DO 10 I = 1, 2", "ELSE", "10 CONTINUE", "END IF", "END"}, "DONEST@3:7"},
		{"a block IF with an error", []string{"IF (X .GT.) THEN", "X = 1", "END IF", "END"}, "SYNTAX@1:17"},

		// DO loops.
		{"a loop whose label never comes", []string{"DO 10 I = 1, 2", "END"}, "NODO@1:7"},
		{"a loop whose label is behind it", []string{"10 CONTINUE", "DO 10 I = 1, 2", "END"}, "NODO@2:7"},
		{"a loop ending at GO TO", []string{"DO 10 I = 1, 2", "10 GO TO 20", "20 END"}, "DOTERM@2:7"},
		{"a loop ending at RETURN", []string{"SUBROUTINE S", "DO 10 I = 1, 2", "10 RETURN", "END"}, "DOTERM@3:7"},
		{"a loop ending at END IF", []string{"IF (L) THEN", "DO 10 I = 1, 2", "10 END IF", "END"}, "DOTERM@3:7"},
		{"a loop ending at END", []string{"DO 10 I = 1, 2", "10 END"}, "DOTERM@2:7"},
		{"a loop ending at a declaration", []string{"DO 10 I = 1, 2", "10 INTEGER J", "END"}, "LATEDECL@2:7 DOTERM@2:7"},
		{"a loop ending at a logical IF", []string{"DO 10 I = 1, 2", "10 IF (I .EQ. 1) X = 1", "END"}, ""},
		{"loops crossing", []string{"DO 10 I = 1, 2", "DO 20 J = 1, 2", "10 CONTINUE", "20 CONTINUE", "END"}, "DONEST@3:7"},
		{"a loop ending in an IF block", []string{"DO 10 I = 1, 2", "IF (L) THEN", "10 CONTINUE", "END IF", "END"}, "DONEST@3:7"},
		{"a LOGICAL DO variable", []string{"LOGICAL L", "DO 10 L = 1, 2", "10 CONTINUE", "END"}, "DOVAR@2:13"},
		{"an array as DO variable", []string{"DIMENSION A(3)", "DO 10 A = 1, 2", "10 CONTINUE", "END"}, "DOVAR@2:13"},
		{"a DO variable assigned", []string{"DO 10 I = 1, 2", "I = 5", "10 CONTINUE", "END"}, "DOVARSET@2:7"},
		{"a DO variable reused", []string{"DO 10 I = 1, 2", "DO 10 I = 1, 2", "10 CONTINUE", "END"}, "DOVARSET@2:13"},
		{"a zero step", []string{"DO 10 I = 1, 2, 0", "10 CONTINUE", "END"}, "DOSTEP0@1:23"},
		{"a zero REAL step", []string{"DO 10 X = 1, 2, 0.0", "10 CONTINUE", "END"}, "DOSTEP0@1:23"},

		// Loops END DO ends, and DO WHILE (sections 5.3.1, 5.3.2, 5.4).
		{"every loop END DO ends", []string{"DO I = 1, 2", "DO WHILE (L)", "DO 10 WHILE (L)", "DO 20 J = 1, 2",
			"20 END DO", "10 CONTINUE", "END DO", "END DO", "END"}, ""},
		{"a loop with no END DO", []string{"DO I = 1, 2", "X = 1", "END"}, "NOENDDO@1:7"},
		{"a DO WHILE with no END DO", []string{"DO WHILE (L)", "END"}, "NOENDDO@1:7"},
		{"a DO WHILE whose label never comes", []string{"DO 10 WHILE (L)", "END"}, "NODO@1:7"},
		{"END DO with no loop", []string{"END DO", "END"}, "NOLOOP@1:7"},

		// Fortran 90's construct names, DO with no loop control, EXIT, and
		// CYCLE (the standard's 8.1; Phase 101).
		{"named constructs", []string{"OUTER: DO I = 1, 2", "INNER: DO WHILE (L)", "TEST: IF (L) THEN", "EXIT OUTER",
			"ELSE IF (I .EQ. 1) THEN TEST", "CYCLE INNER", "ELSE TEST", "CYCLE", "END IF TEST", "END DO INNER", "END DO OUTER", "END"}, ""},
		{"DO with no loop control", []string{"DO", "IF (L) EXIT", "END DO", "DO 10", "IF (L) CYCLE", "10 CONTINUE", "END"}, ""},
		{"a named, labeled DO", []string{"OUTER: DO 10 I = 1, 2", "IF (L) CYCLE OUTER", "10 END DO OUTER", "END"}, ""},
		{"a named DO ending at CONTINUE", []string{"OUTER: DO 10 I = 1, 2", "10 CONTINUE", "END"}, "NAMEDEND@2:7"},
		{"END DO without the name", []string{"OUTER: DO I = 1, 2", "END DO", "END"}, "MISSINGNAME@2:7"},
		{"END IF without the name", []string{"T: IF (L) THEN", "END IF", "END"}, "MISSINGNAME@2:7"},
		{"END DO with another name", []string{"OUTER: DO I = 1, 2", "END DO INNER", "END"}, "WRONGNAME@2:14"},
		{"END DO naming an unnamed loop", []string{"DO I = 1, 2", "END DO OUTER", "END"}, "WRONGNAME@2:14"},
		{"ELSE with another name", []string{"T: IF (L) THEN", "ELSE U", "END IF T", "END"}, "WRONGNAME@2:12"},
		{"two constructs of one name", []string{"A: DO I = 1, 2", "END DO A", "A: DO I = 1, 2", "END DO A", "END"}, "DUPCONSTRUCT@3:7"},
		{"a construct named for a variable", []string{"X = 1", "X: DO I = 1, 2", "END DO X", "END"}, "NAMECLASH@2:7"},
		{"a variable named later", []string{"X: DO I = 1, 2", "END DO X", "X = 1", "END"}, "NAMECLASH@1:7"},
		{"a construct named for the program", []string{"PROGRAM P", "P: DO I = 1, 2", "END DO P", "END"}, "NAMECLASH@2:7"},
		{"a construct named for a COMMON block", []string{"COMMON /B/ Y", "B: DO I = 1, 2", "END DO B", "END"}, ""},
		{"EXIT outside a loop", []string{"EXIT", "END"}, "NOTINLOOP@1:7"},
		{"CYCLE in an IF outside a loop", []string{"IF (L) CYCLE", "END"}, "NOTINLOOP@1:14"},
		{"EXIT naming no loop", []string{"DO I = 1, 2", "EXIT OUTER", "END DO", "END"}, "NOLOOPNAME@2:12"},
		{"EXIT naming a closed loop", []string{"A: DO I = 1, 2", "END DO A", "DO J = 1, 2", "EXIT A", "END DO", "END"}, "NOLOOPNAME@4:12"},
		{"CYCLE naming an IF block", []string{"DO I = 1, 2", "T: IF (L) THEN", "CYCLE T", "END IF T", "END DO", "END"}, "NOTALOOP@3:13"},
		{"EXIT ending a labeled loop", []string{"DO 10 I = 1, 2", "10 EXIT", "END"}, "DOTERM@2:7"},
		{"a DO with no control never ended", []string{"DO", "END"}, "NOENDDO@1:7"},
		{"END DO in a labeled loop", []string{"DO 10 I = 1, 2", "END DO", "10 CONTINUE", "END"}, "ENDDOLABEL@2:7"},
		{"END DO of another label", []string{"DO 10 I = 1, 2", "20 END DO", "10 CONTINUE", "END"}, "ENDDOLABEL@2:7"},
		{"a shared END DO", []string{"DO 10 I = 1, 2", "DO 10 J = 1, 2", "10 END DO", "END"}, "SHAREDENDDO@3:7"},
		{"an END DO shared with a loop without a label", []string{"DO 10 I = 1, 2", "DO J = 1, 2", "10 END DO", "END"},
			"SHAREDENDDO@3:7"},
		{"a labeled loop ending inside one without", []string{"DO 10 I = 1, 2", "DO J = 1, 2", "10 CONTINUE", "END DO",
			"END"}, "DONEST@3:7"},
		{"END DO inside an IF block", []string{"DO I = 1, 2", "IF (L) THEN", "END DO", "END IF", "END"},
			"DONEST@3:7 NOIF@4:7"},
		{"END IF inside a loop without a label", []string{"IF (L) THEN", "DO I = 1, 2", "END IF", "END DO", "END"},
			"DONEST@3:7 NOLOOP@4:7"},
		{"a loop ending at DO WHILE", []string{"DO 10 I = 1, 2", "10 DO WHILE (L)", "END DO", "END"}, "DOTERM@2:7"},
		{"a DO WHILE that isn't LOGICAL", []string{"DO WHILE (X)", "END DO", "END"}, "NOTLOGICAL@1:17"},
		{"a DO WHILE's variable set", []string{"DO I = 1, 2", "DO WHILE (L)", "I = 3", "END DO", "END DO", "END"},
			"DOVARSET@3:7"},
		{"a jump to a loop's END DO", []string{"DO I = 1, 2", "IF (L) GO TO 10", "10 END DO", "GO TO 10", "END"}, ""},
		{"a DO WHILE with an error", []string{"DO WHILE (X .GT.)", "END DO", "END"}, "SYNTAX@1:23"},
		{"a DO with an error", []string{"DO I = 1,", "END DO", "END"}, "SYNTAX@1:16"},
		{"a step folded to zero", []string{"DO 10 I = 1, 2, 1-1", "10 CONTINUE", "END"}, "DOSTEP0@1:24"},

		// Labels.
		{"a label twice", []string{"10 CONTINUE", "10 CONTINUE", "END"}, "DUPLABEL@2:1"},
		{"a jump to nowhere", []string{"GO TO 20", "END"}, "UNDEFLBL@1:13"},
		{"a jump to a declaration", []string{"10 INTEGER I", "GO TO 10", "END"}, "NOTEXEC@2:13"},
		{"a jump to a FORMAT", []string{"10 FORMAT (I5)", "GO TO 10", "END"}, "NOTEXEC@2:13"},
		{"a jump to ELSE", []string{"IF (L) THEN", "GO TO 10", "10 ELSE", "END IF", "END"}, "NOTEXEC@2:13"},
		{"a jump to a statement with an error", []string{"10 READ (1, KEYLE=1.5) X", "GO TO 10", "END"}, "KEYEDVALUE@1:16"},
		{"a jump into an IF block", []string{"GO TO 10", "IF (L) THEN", "10 CONTINUE", "END IF", "END"}, "INTOBLOCK@1:13"},
		{"a jump between blocks", []string{"IF (L) THEN", "10 X = 1", "ELSE", "GO TO 10", "END IF", "END"}, "INTOBLOCK@4:13"},
		// Fortran 90's rule for END IF (the standard's 8.2; Phase 101's answer
		// 4), under both /F90 settings: any block of its IF, or outside it.
		{"a jump to END IF from an earlier block", []string{"IF (L) THEN", "GO TO 10", "ELSE", "X = 1", "10 END IF", "END"}, ""},
		{"a jump to END IF from outside", []string{"GO TO 10", "IF (L) THEN", "X = 1", "10 END IF", "END"}, ""},
		{"a jump to an outer END IF from an inner block", []string{"IF (L) THEN", "IF (M) THEN", "GO TO 10", "END IF", "10 END IF", "END"}, ""},
		{"a jump to an inner END IF from outside its block", []string{"IF (L) THEN", "IF (M) THEN", "X = 1", "10 END IF", "ELSE", "GO TO 10", "END IF", "END"}, "INTOBLOCK@6:13"},
		{"a jump to END IF from the last block", []string{"IF (L) THEN", "X = 2", "ELSE", "GO TO 10", "10 END IF", "END"}, ""},
		{"a jump out of a block", []string{"IF (L) THEN", "GO TO 10", "END IF", "10 CONTINUE", "END"}, ""},
		{"a jump into a loop", []string{"GO TO 10", "DO 20 I = 1, 2", "10 X = 1", "20 CONTINUE", "END"}, ""},
		{"a jump to a shared terminal from outside", []string{"DO 20 I = 1, 2", "GO TO 20", "DO 20 J = 1, 2", "20 CONTINUE", "END"}, "SHAREDTERM@2:13"},
		{"a jump to a shared terminal from inside", []string{"DO 20 I = 1, 2", "DO 20 J = 1, 2", "GO TO 20", "20 CONTINUE", "END"}, ""},

		// COMMON (section 4.2).
		{"COMMON's forms", []string{"COMMON HEAT,X /BLK1/KILO,Q / /Y", "COMMON /BLK1/R(10)", "END"}, ""},
		{"a block named as a variable", []string{"COMMON /X/ Y", "X = Y", "END"}, ""},
		{"an array's dimensions after COMMON", []string{"COMMON A", "DIMENSION A(4)", "A(1) = 1", "END"}, ""},
		{"an array's dimensions in COMMON and DIMENSION", []string{"COMMON A(3)", "DIMENSION A(4)", "END"}, "DUPDIM@2:17"},
		{"a dummy in COMMON", []string{"SUBROUTINE S(A)", "COMMON A", "A = 1", "END"}, "COMMONDUMMY@2:14"},
		{"a function's result in COMMON", []string{"FUNCTION F(X)", "COMMON F", "F = X", "END"}, "BADUSE@2:14"},
		{"a subroutine's name in COMMON", []string{"SUBROUTINE S", "COMMON S", "END"}, "BADUSE@2:14"},
		{"a constant in COMMON", []string{"PARAMETER (N = 1)", "COMMON N", "END"}, "BADUSE@2:14"},
		{"a name in two blocks", []string{"COMMON /A/ X /B/ X", "X = 1", "END"}, "DUPCOMMON@1:24"},
		{"a name twice in one block", []string{"COMMON /A/ X", "COMMON /A/ X", "END"}, "DUPCOMMON@2:18"},
		{"a name in COMMON isn't a function", []string{"COMMON F", "X = F(1.0)", "END"}, "NOTARRAY@2:11"},
		{"a name in COMMON isn't a statement function", []string{"COMMON F", "F(X) = X", "END"}, "BADUSE@2:7"},
		{"a statement function in COMMON", []string{"F(X) = X", "COMMON F", "END"}, "ORDER@2:7 BADUSE@2:14"},
		{"an automatic array in COMMON", []string{"SUBROUTINE S(N)", "COMMON A(N)", "END"}, "AUTOATTR@2:14"},
		{"an assumed-size array in COMMON", []string{"COMMON A(*)", "END"}, "ASSUMEDSIZE@1:14"},
		{"a passed length in COMMON", []string{"CHARACTER*(*) C", "COMMON C", "END"}, "PASSEDLEN@1:21"},
		{"a block as large as can be", []string{"COMMON /A/ B(2147483647)", "LOGICAL*1 B", "END"}, ""},
		{"a block too large", []string{"COMMON /A/ B(2147483647), C", "LOGICAL*1 B, C", "END"}, "COMMONSIZE@1:15"},
		{"a block named for a subroutine in the file", []string{"COMMON /S/ X", "END", "SUBROUTINE S", "END"}, "COMMONNAME@1:15"},
		{"a block named for its own function", []string{"FUNCTION F(X)", "COMMON /F/ Y", "F = X", "END"}, "COMMONNAME@2:15"},
		{"a block named for the main program", []string{"PROGRAM P", "COMMON /P/ X", "END"}, "COMMONNAME@2:15"},
		{"a block named for a routine it calls", []string{"COMMON /S/ X", "CALL S", "END"}, "COMMONNAME@1:15"},
		{"a block named for a function it references", []string{"COMMON /F/ X", "X = F(1.0)", "END"}, "COMMONNAME@1:15"},

		// EQUIVALENCE (section 4.6).
		{"the manual's forms", []string{"DOUBLE PRECISION DVAR", "INTEGER*2 IARR(4)", "EQUIVALENCE (DVAR, IARR(1))", "CHARACTER KEY*16, STAR*10", "EQUIVALENCE (KEY, STAR)", "END"}, ""},
		{"one item", []string{"EQUIVALENCE (A)", "END"}, "EQUIVONE@1:20"},
		{"a dummy", []string{"SUBROUTINE S(A)", "EQUIVALENCE (A, B)", "A = 1", "END"}, "EQUIVDUMMY@2:20"},
		{"a function's result", []string{"FUNCTION F(X)", "EQUIVALENCE (F, Y)", "END"}, "BADUSE@2:20"},
		{"a constant", []string{"PARAMETER (N = 1)", "EQUIVALENCE (N, Y)", "END"}, "BADUSE@2:20"},
		{"a record's field", []string{"EQUIVALENCE (R.F, Y)", "END"}, "EQUIVFORM@1:22"},
		{"a name in a list isn't a function", []string{"EQUIVALENCE (F, Y)", "X = F(1.0)", "END"}, "NOTARRAY@2:11"},
		{"subscripts on a scalar", []string{"EQUIVALENCE (A(1), B)", "END"}, "NOTARRAY@1:20"},
		{"a subscript that isn't constant", []string{"DIMENSION A(4)", "EQUIVALENCE (A(I), B)", "END"}, "EQUIVCONST@2:22"},
		{"a real subscript", []string{"DIMENSION A(4)", "EQUIVALENCE (A(1.5), B)", "END"}, "EQUIVCONST@2:22"},
		{"a constant's subscript", []string{"PARAMETER (K = 2)", "DIMENSION A(4)", "EQUIVALENCE (A(K+1), B)", "END"}, ""},
		{"a subscript too large", []string{"DIMENSION A(4)", "EQUIVALENCE (A(5), B)", "END"}, "EQUIVRANGE@2:20"},
		{"a subscript too small", []string{"DIMENSION A(2:4)", "EQUIVALENCE (A(1), B)", "END"}, "EQUIVRANGE@2:20"},
		{"a linear element number", []string{"DIMENSION TABLE(2,2), TRIPLE(2,2,2)", "EQUIVALENCE (TABLE(4), TRIPLE(7))", "END"}, ""},
		{"a linear element number too large", []string{"DIMENSION TABLE(2,2)", "EQUIVALENCE (TABLE(5), B)", "END"}, "EQUIVRANGE@2:20"},
		{"a linear element number from 1", []string{"DIMENSION TABLE(0:1,0:1)", "EQUIVALENCE (TABLE(0), B)", "END"}, "EQUIVRANGE@2:20"},
		{"too many subscripts", []string{"DIMENSION TABLE(2,2)", "EQUIVALENCE (TABLE(1,1,1), B)", "END"}, "SUBSCRIPTS@2:20"},
		{"a substring of a number", []string{"EQUIVALENCE (A(1:2), B)", "END"}, "EQUIVSUBSTR@1:20"},
		{"a substring of an array", []string{"CHARACTER A(3)*4", "EQUIVALENCE (A(1:2), B)", "END"}, "NEEDSUBSCRIPT@2:20"},
		{"a substring too long", []string{"CHARACTER A*4", "EQUIVALENCE (A(2:5), B)", "END"}, "EQUIVSUBRANGE@2:20"},
		{"a substring backward", []string{"CHARACTER A*4", "EQUIVALENCE (A(3:2), B)", "END"}, "EQUIVSUBRANGE@2:20"},
		{"two elements of an array", []string{"DIMENSION A(4)", "EQUIVALENCE (A(1), A(2))", "END"}, "EQUIVCONFLICT@2:26"},
		{"one element twice", []string{"DIMENSION A(4)", "EQUIVALENCE (A(2), A(2))", "END"}, ""},
		{"the manual's conflict", []string{"DIMENSION A(7), B(9)", "EQUIVALENCE (A(1), B(1)), (A(4), B(7))", "END"}, "EQUIVCONFLICT@2:40"},
		{"the same association twice", []string{"DIMENSION A(7), B(9)", "EQUIVALENCE (A(1), B(1)), (A(4), B(4))", "END"}, ""},
		{"two substrings of one variable", []string{"CHARACTER C*8", "EQUIVALENCE (C(1:2), D), (C(2:3), D)", "END"}, "EQUIVCONFLICT@2:41"},
		{"a conflict through a third name", []string{"EQUIVALENCE (A, B), (B, C), (C, A)", "END"}, ""},
		{"the manual's valid extension", []string{"DIMENSION A(4), B(6)", "COMMON A", "EQUIVALENCE (A(2), B(1))", "END"}, ""},
		{"the manual's invalid extension", []string{"DIMENSION A(4), B(6)", "COMMON A", "EQUIVALENCE (A(2), B(3))", "END"}, "EQUIVBEFORE@3:26"},
		{"two blocks", []string{"COMMON /A/ X /B/ Y", "EQUIVALENCE (X, Y)", "END"}, "EQUIVBLOCKS@2:23"},
		{"blank common and a block", []string{"COMMON X /B/ Y", "EQUIVALENCE (X, Z), (Z, Y)", "END"}, "EQUIVBLOCKS@2:31"},
		{"two names of a block", []string{"COMMON X, Y", "EQUIVALENCE (X, Y)", "END"}, "EQUIVCOMMON@2:23"},
		{"one name of a block, through an array", []string{"COMMON X, Y", "DIMENSION Z(2)", "EQUIVALENCE (X, Z(1)), (Y, Z(2))", "END"}, ""},
		{"a list's other items after an error", []string{"DIMENSION A(4)", "EQUIVALENCE (A(9), B, C), (B, D)", "B = 1", "END"}, "EQUIVRANGE@2:20"},

		// Structure declarations (section 4.15).
		{"a structure", []string{"STRUCTURE /S/", "INTEGER A", "END STRUCTURE", "S = 1", "END"}, ""},
		{"an outermost structure without a name", []string{"STRUCTURE", "INTEGER A", "END STRUCTURE", "END"}, "STRUCTNAME@1:7"},
		{"an outermost structure's field list", []string{"STRUCTURE /S/ F", "INTEGER A", "END STRUCTURE", "END"}, "STRUCTFIELDS@1:21"},
		{"a nested structure without a field list", []string{"STRUCTURE /S/", "STRUCTURE /T/", "INTEGER A", "END STRUCTURE",
			"END STRUCTURE", "END"}, "STRUCTFIELDS@2:7"},
		{"a nested structure with no name", []string{"STRUCTURE /S/", "STRUCTURE F, G(3)", "INTEGER A", "END STRUCTURE",
			"END STRUCTURE", "END"}, ""},
		{"two structures of one name", []string{"STRUCTURE /S/", "INTEGER A", "END STRUCTURE", "STRUCTURE /S/", "INTEGER B",
			"END STRUCTURE", "END"}, "DUPSTRUCT@4:7"},
		{"a nested structure's name taken", []string{"STRUCTURE /S/", "STRUCTURE /S/ F", "INTEGER A", "END STRUCTURE",
			"END STRUCTURE", "END"}, "DUPSTRUCT@2:7"},
		{"a structure with no fields", []string{"STRUCTURE /S/", "END STRUCTURE", "END"}, "STRUCTEMPTY@1:7"},
		{"a structure whose one field has an error", []string{"STRUCTURE /S/", "INTEGER A(", "END STRUCTURE", "END"}, "SYNTAX@2:17"},
		{"a RECORD of a structure not declared yet", []string{"STRUCTURE /S/", "RECORD /T/ X", "END STRUCTURE",
			"STRUCTURE /T/", "INTEGER A", "END STRUCTURE", "END"}, "NOSTRUCT@2:15"},
		{"a structure containing itself", []string{"STRUCTURE /S/", "INTEGER A", "RECORD /S/ X", "END STRUCTURE", "END"},
			"RECURSTRUCT@3:15"},
		{"a nested structure containing its outer one", []string{"STRUCTURE /S/", "STRUCTURE /T/ F", "RECORD /S/ X",
			"END STRUCTURE", "END STRUCTURE", "END"}, "RECURSTRUCT@3:15"},
		{"two fields of one name", []string{"STRUCTURE /S/", "INTEGER A", "REAL A", "END STRUCTURE", "END"}, "DUPFIELD@3:12"},
		{"two maps' fields of one name", []string{"STRUCTURE /S/", "UNION", "MAP", "INTEGER A", "END MAP", "MAP", "REAL A",
			"END MAP", "END UNION", "END STRUCTURE", "END"}, "DUPFIELD@7:12"},
		{"a map's field named for the structure's", []string{"STRUCTURE /S/", "INTEGER A", "UNION", "MAP", "INTEGER A",
			"END MAP", "END UNION", "END STRUCTURE", "END"}, "DUPFIELD@5:15"},
		{"an inner structure's field named for an outer one's", []string{"STRUCTURE /S/", "INTEGER A", "STRUCTURE F",
			"INTEGER A", "END STRUCTURE", "END STRUCTURE", "END"}, ""},
		{"%FILL twice", []string{"STRUCTURE /S/", "INTEGER %FILL, %FILL", "END STRUCTURE", "END"}, ""},
		{"an adjustable field", []string{"SUBROUTINE X(N)", "STRUCTURE /S/", "INTEGER A(N)", "END STRUCTURE", "END"},
			"FIELDDIM@3:15"},
		{"an assumed-size field", []string{"STRUCTURE /S/", "INTEGER A(*)", "END STRUCTURE", "END"}, "FIELDDIM@2:15"},
		{"a field's bounds the wrong way round", []string{"STRUCTURE /S/", "INTEGER A(3:1)", "END STRUCTURE", "END"},
			"BOUNDORDER@2:19"},
		{"a passed-length field", []string{"STRUCTURE /S/", "CHARACTER*(*) A", "END STRUCTURE", "END"}, "FIELDLEN@2:21"},
		{"a field of a length INTEGER hasn't", []string{"STRUCTURE /S/", "INTEGER*3 A", "END STRUCTURE", "END"},
			"BADLENGTH@2:7"},
		{"a field named for an operator", []string{"STRUCTURE /S/", "INTEGER EQ", "END STRUCTURE", "END"}, "FIELDOP@2:15"},
		{"%FILL with an initial value", []string{"STRUCTURE /S/", "INTEGER*4 %FILL /1980/", "END STRUCTURE", "END"},
			"FILLINIT@2:23"},
		{"a field's initial values counted", []string{"STRUCTURE /S/", "INTEGER A(3) /1, 2/, B /1, 2/", "END STRUCTURE", "END"},
			"DATACOUNT@2:15 DATACOUNT@2:34"},
		{"a field's initial value of the wrong type", []string{"STRUCTURE /S/", "CHARACTER*2 A /1/", "END STRUCTURE", "END"},
			"DATACHAR@2:22"},
		{"a PARAMETER inside a structure", []string{"STRUCTURE /S/", "PARAMETER (N = 2)", "INTEGER A(N)", "END STRUCTURE",
			"I = N", "END"}, ""},
		{"a field named for a variable", []string{"STRUCTURE /S/", "INTEGER X", "END STRUCTURE", "X = 1.5", "END"}, ""},
		{"a field's type no IMPLICIT changes", []string{"IMPLICIT NONE", "STRUCTURE /S/", "INTEGER A", "END STRUCTURE", "END"}, ""},
		{"a structure in a block data subprogram", []string{"BLOCK DATA B", "STRUCTURE /S/", "INTEGER A", "END STRUCTURE",
			"END"}, ""},

		// RECORD statements and field references (sections 2.2.5.2, 4.13);
		// structS is lines 1 to 7.
		{"records and their fields", structS("RECORD /S/ R, RA(5)", "R.A = 1", "R.B(2) = R.A", "RA(R.A).T(2).X = 1.5",
			"R.C(2:3) = 'XY'", "CALL SUB(R.A, R.C, RA(1).T(1).X, (R.A))", "PRINT *, R.A, R.C, %LOC(R.B(1))",
			"IF (R.C .EQ. 'AB') R.B(R.A) = R.B(1) + 2", "END"), ""},
		{"a record under IMPLICIT NONE", append([]string{"IMPLICIT NONE"}, structS("RECORD /S/ R", "R.A = 1", "END")...), ""},
		{"DIMENSION of a record", structS("RECORD /S/ R", "DIMENSION R(3)", "R(2).A = 1", "END"), ""},
		{"a record of a structure not declared", structS("RECORD /Q/ R", "R.A = 1", "END"), "NOSTRUCT@8:15"},
		{"a record with a type", structS("INTEGER R", "RECORD /S/ R", "END"), "RECORDTYPED@9:18"},
		{"a type for a record", structS("RECORD /S/ R", "INTEGER R", "END"), "BADUSE@9:15"},
		{"a record twice", structS("RECORD /S/ R", "RECORD /S/ R", "END"), "DUPRECORD@9:18"},
		{"a constant as a record", structS("PARAMETER (R = 1)", "RECORD /S/ R", "END"), "BADUSE@9:18"},
		{"a record as a dummy", []string{"SUBROUTINE X(R)", "STRUCTURE /S/", "INTEGER A", "END STRUCTURE", "RECORD /S/ R",
			"END"}, ""},
		{"a record in COMMON", structS("RECORD /S/ R", "COMMON /B/ R", "END"), ""},
		{"a name in COMMON made a record", structS("COMMON /B/ R", "RECORD /S/ R", "END"), ""},
		{"a record with initial values in blank common", []string{"STRUCTURE /S/", "INTEGER A /1/", "END STRUCTURE",
			"RECORD /S/ R", "COMMON R", "END"}, "DATABLANK@4:18"},
		{"a record's initial values repeated in a block", []string{"STRUCTURE /S/", "INTEGER A /1/", "END STRUCTURE",
			"RECORD /S/ R", "COMMON /B/ R", "END",
			"SUBROUTINE X", "STRUCTURE /S/", "INTEGER A /1/", "END STRUCTURE", "RECORD /S/ R", "COMMON /B/ R", "END"}, ""},
		{"a record's other initial values in a block", []string{"STRUCTURE /S/", "INTEGER A /1/", "END STRUCTURE",
			"RECORD /S/ R", "COMMON /B/ R", "END",
			"SUBROUTINE X", "STRUCTURE /S/", "INTEGER A /2/", "END STRUCTURE", "RECORD /S/ R", "COMMON /B/ R", "END"},
			"DATATWICE@9:15"},
		{"DATA repeated in a block, under other names", []string{"COMMON /B/ X", "DATA X /1.5/", "END",
			"SUBROUTINE S", "COMMON /B/ Y", "DATA Y /1.5/", "END",
			"SUBROUTINE T", "COMMON /B/ Z", "DATA Z /1.5/", "END"}, ""},
		{"DATA with another value in a block", []string{"COMMON /B/ X", "DATA X /1.5/", "END",
			"SUBROUTINE S", "COMMON /B/ Y", "DATA Y /2.5/", "END"}, "DATATWICE@6:12"},
		{"DATA at another place in a block", []string{"COMMON /B/ X, Y", "DATA Y /1.5/", "END",
			"SUBROUTINE S", "COMMON /B/ X, Y", "DATA X /1.5/", "END"}, ""},
		{"DATA overlapping a value of another shape", []string{"COMMON /B/ I", "DATA I /0/", "END",
			"SUBROUTINE S", "INTEGER*2 J", "COMMON /B/ J", "DATA J /0/", "END"}, "DATATWICE@7:12"},
		{"DATA repeated in one unit of a block", []string{"COMMON /B/ X", "DATA X /1.5/", "DATA X /1.5/", "END"}, "DATATWICE@3:12"},
		{"DATA repeated in the second unit of a block", []string{"COMMON /B/ X", "DATA X /1.5/", "END",
			"SUBROUTINE S", "COMMON /B/ X", "DATA X /1.5/", "DATA X /1.5/", "END"}, "DATATWICE@7:12"},
		{"DATA repeated in $LOCAL's", []string{"DATA X /1.5/", "END", "SUBROUTINE S", "DATA X /1.5/", "END"}, ""},
		{"a record in DATA", structS("RECORD /S/ R", "DATA R /1/", "END"), "BADUSE@9:12"},
		{"a field in DATA", structS("RECORD /S/ R", "DATA R.A /1/", "END"), "DATAFORM@9:14"},
		{"a record in EQUIVALENCE", structS("RECORD /S/ R", "EQUIVALENCE (R, Y)", "END"), "BADUSE@9:20"},
		{"a field in EQUIVALENCE", structS("RECORD /S/ R", "EQUIVALENCE (R.A, Y)", "END"), "EQUIVFORM@9:22"},
		{"a record in SAVE", structS("RECORD /S/ R", "SAVE R", "END"), "BADUSE@9:12"},
		{"a record in a NAMELIST group", structS("RECORD /S/ R", "NAMELIST /N/ R", "END"), "NMLITEM@9:17"},
		{"a record in EXTERNAL", structS("RECORD /S/ R", "EXTERNAL R", "END"), "BADUSE@9:16"},
		{"a record as a statement function", structS("RECORD /S/ R", "R(X) = X", "END"), "BADUSE@9:7"},
		{"a record as a DO variable", structS("RECORD /S/ R", "DO 10 R = 1, 2", "10 CONTINUE", "END"), "BADUSE@9:13"},
		{"a record in an expression", structS("RECORD /S/ R", "Y = R + 1", "END"), "AGGREGATE@9:11"},
		{"an element of an array of records in an expression", structS("RECORD /S/ RA(2)", "Y = RA(1)", "END"), "AGGREGATE@9:11"},
		{"a substructure in an expression", structS("RECORD /S/ R", "Y = R.T(1)", "END"), "AGGREGATE@9:13"},
		{"a record compared", structS("RECORD /S/ R, Q", "IF (R .EQ. Q) STOP", "END"), "AGGREGATE@9:11 AGGREGATE@9:18"},
		{"a record in parentheses as an argument", structS("RECORD /S/ R", "CALL SUB((R))", "END"), "AGGREGATE@9:17"},
		{"a record as an intrinsic's argument", structS("RECORD /S/ R", "Y = ABS(R)", "END"), "AGGREGATE@9:15"},
		{"a record as a statement function's argument", structS("RECORD /S/ R", "F(X) = X", "Y = F(R)", "END"), "AGGREGATE@10:13"},
		{"a substring of a record", structS("RECORD /S/ R", "R(1:2) = 'A'", "END"), "AGGREGATE@9:7"},
		{"a record assigned", structS("RECORD /S/ R, Q", "R = Q", "END"), ""},
		{"a record's element and a substructure assigned", structS("RECORD /S/ R, RA(2)", "RA(1) = R", "R.T(1) = RA(2).T(2)", "END"), ""},
		{"a number assigned to a record", structS("RECORD /S/ R", "R = 1", "END"), "RECORDASSIGN@9:7"},
		{"a record assigned to a number", structS("RECORD /S/ R", "Y = R", "END"), "AGGREGATE@9:11"},
		{"a record of another structure assigned", structS("STRUCTURE /Q/", "INTEGER A", "END STRUCTURE",
			"RECORD /S/ R", "RECORD /Q/ Q", "R = Q", "END"), "RECORDASSIGN@13:7"},
		{"a record of a structure declared alike assigned", []string{"STRUCTURE /P/", "INTEGER A", "END STRUCTURE",
			"STRUCTURE /Q/", "INTEGER A", "END STRUCTURE", "RECORD /P/ P", "RECORD /Q/ Q", "P = Q", "END"}, "RECORDASSIGN@9:7"},
		{"a substructure of another form assigned", structS("RECORD /S/ R, Q", "R.T(1) = Q", "END"), "RECORDASSIGN@9:7"},
		{"an array of records assigned", structS("RECORD /S/ RA(2), R", "R = RA", "END"), "NEEDSUBSCRIPT@9:11"},
		{"an array of records assigned to", structS("RECORD /S/ RA(2), R", "RA = R", "END"), ""},
		{"an array of substructures assigned", structS("RECORD /S/ R", "R.T = R.T", "END"), ""},
		{"a record as an actual argument", structS("RECORD /S/ R, RA(2)", "CALL SUB(R, RA, RA(1), R.T, R.T(1), R.B, R.C)", "END"), ""},
		{"a record by %REF and %LOC", structS("RECORD /S/ R", "CALL SUB(%REF(R))", "I = %LOC(R) + %LOC(R.T)", "END"), ""},
		{"a record by %VAL", structS("RECORD /S/ R", "CALL SUB(%VAL(R))", "END"), "BUILTINARG@9:16"},
		{"a record by %DESCR", structS("RECORD /S/ R", "CALL SUB(%DESCR(R))", "END"), "BUILTINARG@9:16"},
		{"a substructure by %DESCR", structS("RECORD /S/ R", "CALL SUB(%DESCR(R.T(1)))", "END"), "BUILTINARG@9:16"},
		{"an array field by %VAL", structS("RECORD /S/ R", "CALL SUB(%VAL(R.B))", "END"), "BUILTINARG@9:16"},
		{"an array field by %DESCR", structS("RECORD /S/ R", "CALL SUB(%DESCR(R.B))", "END"), ""},
		{"a record in an unformatted list", structS("RECORD /S/ R, RA(2)", "WRITE (1) R, RA, RA(1), R.T, R.T(1), R.B", "READ (1) R, RA, RA(1), R.T, R.T(1), R.B", "END"), ""},
		{"a record in an unformatted implied DO", structS("RECORD /S/ RA(2)", "READ (1) (RA(I), I = 1, 2)", "END"), ""},
		{"a record in a list-directed list", structS("RECORD /S/ R", "PRINT *, R", "END"), "AGGREGATEIO@9:16"},
		{"a record in a formatted list", structS("RECORD /S/ R", "WRITE (1, '(I5)') R", "END"), "AGGREGATEIO@9:25"},
		{"a substructure in a formatted input list", structS("RECORD /S/ R", "READ (1, '(I5)') R.T(1)", "END"), "AGGREGATEIO@9:26"},
		{"an array of records in a list-directed implied DO", structS("RECORD /S/ RA(2)", "READ (1, *) (RA(I), I = 1, 2)", "END"), "AGGREGATEIO@9:20"},
		{"an array of substructures in a formatted list", structS("RECORD /S/ R", "PRINT *, R.T", "END"), "AGGREGATEIO@9:18"},
		{"a record too long for a list", []string{"STRUCTURE /S/", "BYTE B(70000)", "END STRUCTURE", "RECORD /S/ R, RA(2)", "WRITE (1) R, RA", "END"},
			"RECORDIOSIZE@5:20"},
		{"a record as an internal file", structS("RECORD /S/ R", "WRITE (R, '(I5)') 1", "END"), "AGGREGATE@9:14"},
		{"a record as ENCODE's buffer", structS("RECORD /S/ R", "ENCODE (4, '(I4)', R) 1", "END"), "BADBUFFER@9:26"},
		{"a record as a format", structS("RECORD /S/ R", "WRITE (1, R) 1", "END"), "BADFORMAT@9:17"},
		{"an array of records as a format", structS("RECORD /S/ RA(2)", "WRITE (1, RA) 1", "END"), "BADFORMAT@9:17"},
		{"a record as IOSTAT", structS("RECORD /S/ R", "READ (1, IOSTAT=R) X", "END"), "AGGREGATE@9:23"},
		{"a record as a key", structS("RECORD /S/ R", "READ (1, KEY=R) X", "END"), "AGGREGATE@9:20"},
		{"an array field in a list", structS("RECORD /S/ R", "PRINT *, R.B", "READ *, R.B, R.C", "END"), ""},
		{"an array field as an internal file", []string{"STRUCTURE /S/", "CHARACTER*4 L(2)", "END STRUCTURE", "RECORD /S/ R",
			"WRITE (R.L, '(I4)') 1", "END"}, ""},
		{"SIZEOF of records", structS("RECORD /S/ R, RA(2)", "PRINT *, SIZEOF(R), SIZEOF(RA), SIZEOF(RA(1)), SIZEOF(R.T), SIZEOF(R.T(1)), SIZEOF(R.B)", "END"), ""},
		{"an adjustable array of records", []string{"SUBROUTINE X(RA, N)", "STRUCTURE /S/", "INTEGER A", "END STRUCTURE", "RECORD /S/ RA(N)",
			"RA(1).A = 1", "RA(2) = RA(1)", "PRINT *, SIZEOF(RA)", "END"}, ""},
		{"a matching record argument", recordArgs("INTEGER A", "CHARACTER*2 B", "INTEGER A", "CHARACTER*2 B", "R"), ""},
		{"a record of another form as an argument", recordArgs("INTEGER A", "CHARACTER*2 B", "REAL A", "CHARACTER*2 B", "R"), "RECORDARG@6:14"},
		{"fields in another order as an argument", recordArgs("INTEGER A", "CHARACTER*4 B", "CHARACTER*4 B", "INTEGER A", "R"), "RECORDARG@6:14"},
		{"a field's other length as an argument", recordArgs("INTEGER A", "CHARACTER*2 B", "INTEGER A", "CHARACTER*3 B", "R"), "RECORDARG@6:14"},
		{"a number to a record dummy", recordArgs("INTEGER A", "CHARACTER*2 B", "INTEGER A", "CHARACTER*2 B", "1"), "RECORDARG@6:14"},
		{"a field to a record dummy", recordArgs("INTEGER A", "CHARACTER*2 B", "INTEGER A", "CHARACTER*2 B", "R.A"), "RECORDARG@6:16"},
		{"an address by value to a record dummy", recordArgs("INTEGER A", "CHARACTER*2 B", "INTEGER A", "CHARACTER*2 B", "%VAL(%LOC(R))"), ""},
		{"a null argument to a record dummy", []string{"CALL Y(,1)", "END", "SUBROUTINE Y(Q, N)", "STRUCTURE /S/", "INTEGER A", "END STRUCTURE", "RECORD /S/ Q", "END"}, ""},
		{"a record to a number dummy", []string{"STRUCTURE /S/", "INTEGER A", "END STRUCTURE", "RECORD /S/ R", "CALL Y(R)", "END",
			"SUBROUTINE Y(I)", "END"}, "RECORDARG@5:14"},
		{"maps in another order as an argument", []string{"STRUCTURE /S/", "UNION", "MAP", "INTEGER A", "END MAP", "MAP", "REAL X", "CHARACTER*4 C", "END MAP", "END UNION", "END STRUCTURE",
			"RECORD /S/ R", "CALL Y(R)", "END",
			"SUBROUTINE Y(Q)", "STRUCTURE /P/", "UNION", "MAP", "REAL X", "CHARACTER*4 C", "END MAP", "MAP", "INTEGER A", "END MAP", "END UNION", "END STRUCTURE",
			"RECORD /P/ Q", "END"}, ""},
		{"no such field", structS("RECORD /S/ R", "R.Z = 1", "END"), "NOFIELD@9:9"},
		{"a field of a scalar field", structS("RECORD /S/ R", "R.A.B = 1", "END"), "FIELDNOTRECORD@9:11"},
		{"subscripts on a scalar field", structS("RECORD /S/ R", "R.A(1) = 1", "END"), "FIELDSUBS@9:9"},
		{"too many subscripts on a field", structS("RECORD /S/ R", "R.B(1, 2) = 1", "END"), "FIELDSUBS@9:9"},
		{"an array field without subscripts", structS("RECORD /S/ R", "DO 10 I = 1, R.B", "10 CONTINUE", "END"), "FIELDWHOLE@9:22"},
		{"an array field's value for a scalar", structS("RECORD /S/ R", "X = R.B + 1", "END"), "NOTSCALAR@9:15"},
		{"an array of records without subscripts", structS("RECORD /S/ RA(2)", "RA.A = 1", "END"), ""},
		{"two arrays in a reference", structS("RECORD /S/ RA(2)", "RA.B = 1", "END"), "MULTIRANK@9:10"},
		{"an array after a section", structS("RECORD /S/ RA(2)", "RA(1:2).B(2) = 1", "END"), ""},
		{"a section after a section", structS("RECORD /S/ RA(2)", "RA(1:2).B(2:3) = 1", "END"), "MULTIRANK@9:15"},
		{"a field's section and a scalar", structS("RECORD /S/ R", "R.B(1:2) = R.A", "R.B(2:3) = R.B(1:2) + 1", "END"), ""},
		{"a field's sections not conforming", structS("RECORD /S/ R", "R.B(1:2) = R.B", "END"), "NOTCONFORM@9:7"},
		{"a section of records' fields out of range", structS("RECORD /S/ RA(2)", "RA(1:3).A = 1", "END"), "SUBSCRIPTRANGE@9:12"},
		{"subscripts on a record", structS("RECORD /S/ R", "R(1).A = 1", "END"), "NOTARRAY@9:7"},
		{"too many subscripts on a record", structS("RECORD /S/ RA(2)", "RA(1, 1).A = 1", "END"), "SUBSCRIPTS@9:7"},
		{"a substring of a number field", structS("RECORD /S/ R", "R.A(1:2) = 1", "END"), "SUBSTR@9:9"},
		{"a field's substring out of range", structS("RECORD /S/ R", "R.C(2:5) = 'X'", "END"), "SUBRANGE@9:9"},

		// Recovery: a name whose declaration had an error gets no more
		// messages, and a unit with a declaration this phase can't read
		// gets only the messages about its structure.
		{"a bound with an error", []string{"DIMENSION A(N)", "A(1) = 2", "X = A(2) + A", "END"}, "ADJNOTDUMMY@1:19"},
		{"a CHARACTER value misused", []string{"CHARACTER*4 B", "L = B", "CALL S(B)", "END"}, "ASSIGNTYPE@2:7"},
		{"a declaration not read yet", []string{"DICTIONARY 'A'", "X = A(1)", "GO TO 99", "END"}, "NOTIMPL@1:7 UNDEFLBL@3:13"},
		{"a declaration with a syntax error", []string{"INTEGER A(", "X = A(1)", "END IF", "END"}, "SYNTAX@1:17 NOIF@3:7"},
		{"a FORMAT declares nothing", []string{"10 FORMAT (I5)", "X = 1", "Y = X(2)", "END"}, "NOTARRAY@3:11"},
		{"an incomplete unit's references", []string{"DICTIONARY 'A'", "I = F(1.0)", "END", "REAL FUNCTION F(X)", "F = X", "END"}, "NOTIMPL@1:7"},

		// What the parser parses and semantic analysis doesn't compile
		// yet (Phase 76): statements, reported where they are, and the
		// forms inside statements, reported where analysis reaches them.
		{"a REWRITE statement", []string{"REWRITE (1) X", "REWRITE (1, '(F5.1)', ERR=9, IOSTAT=I) X", "9 END"}, ""},
		{"a REWRITE of *", []string{"REWRITE (*, '(A)') X", "END"}, "RECORDUNIT@1:16"},
		{"a list-directed REWRITE", []string{"REWRITE (1, *) X", "END"}, "RECORDFORM@1:19"},
		{"an UNLOCK statement", []string{"UNLOCK (UNIT=1)", "UNLOCK 2", "END"}, ""},
		{"DELETE statements", []string{"DELETE (1, REC=5)", "DELETE (1'N, ERR=9)", "DELETE (UNIT=1, IOSTAT=I)", "9 END"}, ""},
		{"a DELETE by a CHARACTER record", []string{"CHARACTER C", "DELETE (1, REC=C)", "END"}, "BADREC@2:22"},
		{"keyed READs", []string{"CHARACTER*4 C", "READ (1, KEY=C) X", "READ (1, '(A)', KEYGE='AB', KEYID=1, ERR=9) C", "READ (1, KEYGT=5) X", "9 END"}, ""},
		{"a keyed READ by a REAL", []string{"READ (1, KEY=1.5) X", "END"}, "KEYEDVALUE@1:16"},
		{"a keyed READ with a REC=", []string{"READ (1, KEY=1, REC=2) X", "END"}, "KEYEDREC@1:7"},
		{"a keyed READ with two keys", []string{"READ (1, KEY=1, KEYGE=2) X", "END"}, "KEYTWICE@1:23"},
		{"every key specifier", []string{"READ (1, KEYEQ=1) X", "READ (1, KEYLE=1) X", "READ (1, KEYLT=1) X", "READ (1, KEYNXT=1) X", "READ (1, KEYNXTNE=1) X", "END"}, ""},
		{"a keyed READ by a BYTE array", []string{"BYTE B(4)", "READ (1, KEY=B) X", "END"}, ""},
		{"a keyed READ by an INTEGER array", []string{"INTEGER N(4)", "READ (1, KEY=N) X", "END"}, "NEEDSUBSCRIPT@2:20"},
		{"a keyed READ by a BYTE array of no known size", []string{"SUBROUTINE S(B)", "BYTE B(*)", "READ (1, KEY=B) X", "END"}, "NOSIZE@3:16"},
		{"a keyed READ by a LOGICAL", []string{"LOGICAL L", "READ (1, KEY=L) X", "END"}, "KEYEDVALUE@2:16"},
		{"KEYID= with no key", []string{"READ (1, KEYID=1) X", "END"}, "KEYIDALONE@1:16"},
		{"KEYID= twice", []string{"READ (1, KEY=1, KEYID=1, KEYID=2) X", "END"}, "DUPSPECIFIER@1:32"},
		{"KEYID= by a REAL", []string{"READ (1, KEY=1, KEYID=1.0) X", "END"}, "KEYEDVALUE@1:23"},
		{"a keyed READ with END=", []string{"READ (1, KEY=1, END=9) X", "9 END"}, "KEYEDEND@1:23"},
		{"a REWRITE with END=", []string{"REWRITE (1, END=9) X", "9 END"}, "BADSPECIFIER@1:19"},
		{"KEY= of every form", []string{"N = 3", "OPEN (1, KEY=(1:4, 5:6:INTEGER, 7:10:INTEGER:DESCENDING))", "OPEN (1, KEY=(2:N:CHARACTER:ASCENDING))", "END"}, ""},
		{"KEY= without RECL=", []string{"OPEN (1, ORGANIZATION='INDEXED', KEY=(1:4))", "END"}, "NEEDRECL@1:7"},
		{"KEY= of an old file without RECL=", []string{"OPEN (1, STATUS='OLD', ORGANIZATION='INDEXED', KEY=(1:4))", "END"}, ""},
		{"KEY= on a relative file", []string{"OPEN (1, ORGANIZATION='RELATIVE', RECL=9, KEY=(1:4))", "END"}, "OPENCONFLICT@1:7"},
		{"a key of another type", []string{"OPEN (1, KEY=(1:4:REAL))", "END"}, "KEYFIELDTYPE@1:21"},
		{"a key of another direction", []string{"OPEN (1, KEY=(1:4:INTEGER:UP))", "END"}, "KEYFIELDDIR@1:21"},
		{"a key from byte 0", []string{"OPEN (1, KEY=(0:4))", "END"}, "KEYBOUNDS@1:21"},
		{"a key ending before it starts", []string{"OPEN (1, KEY=(5:4))", "END"}, "KEYBOUNDS@1:21"},
		{"a key of 256 bytes", []string{"OPEN (1, KEY=(1:256))", "END"}, "KEYLENGTH@1:21"},
		{"a key of 255 bytes", []string{"OPEN (1, KEY=(1:255))", "END"}, ""},
		{"an INTEGER key of 3 bytes", []string{"OPEN (1, KEY=(1:3:INTEGER))", "END"}, "KEYINTEGER@1:21"},
		{"an INTEGER key of unknown bounds", []string{"N = 1", "OPEN (1, KEY=(N:3*N:INTEGER))", "END"}, ""},
		{"a key by a CHARACTER position", []string{"OPEN (1, KEY=('A':4))", "END"}, "KEYNUMBER@1:21"},
		{"a REWIND of *", []string{"REWIND *", "END"}, "BADUNIT@1:14"},
		{"a BACKSPACE of a text", []string{"BACKSPACE (UNIT='A')", "END"}, "BADUNIT@1:23"},
		{"an ENDFILE of a REAL", []string{"X = 1", "ENDFILE X", "END"}, "BADUNIT@2:15"},
		{"an INQUIRE by unit", []string{"LOGICAL L", "CHARACTER*8 C", "INTEGER*2 N", "INQUIRE (1, EXIST=L, NAME=C, NUMBER=N)", "END"}, ""},
		{"an INQUIRE by file", []string{"LOGICAL L", "INQUIRE (FILE='X', DEFAULTFILE='.Y', OPENED=L, ERR=9, IOSTAT=I)", "9 END"}, ""},
		{"an INQUIRE of a default name alone", []string{"LOGICAL L", "INQUIRE (DEFAULTFILE='X.Y', OPENED=L)", "END"}, ""},
		{"an INQUIRE of both", []string{"INQUIRE (1, FILE='X')", "END"}, "INQUIREBOTH@1:7"},
		{"an INQUIRE of neither", []string{"LOGICAL L", "INQUIRE (EXIST=L)", "END"}, "INQUIRENONE@2:7"},
		{"an INQUIRE's answer of the wrong type", []string{"INTEGER I", "INQUIRE (1, EXIST=I)", "END"}, "KEYPLACE@2:19"},
		{"an INQUIRE's answer that isn't a place", []string{"LOGICAL L", "INQUIRE (1, NAME='X', EXIST=L)", "END"}, "KEYPLACE@2:19"},
		{"an INQUIRE's number of the wrong type", []string{"REAL X", "INQUIRE (1, RECL=X)", "END"}, "KEYPLACE@2:19"},
		{"an INQUIRE asking twice", []string{"LOGICAL L", "INQUIRE (1, EXIST=L, EXIST=L)", "END"}, "DUPSPECIFIER@2:28"},
		{"PAUSE", []string{"PAUSE", "PAUSE 1", "PAUSE 'X'", "IF (.TRUE.) PAUSE", "END"}, ""},
		{"a logical IF's UNLOCK", []string{"IF (X .GT. 0) UNLOCK 1", "END"}, ""},

		// OPEN and CLOSE (sections 9.1, 9.2).
		{"OPEN and CLOSE", []string{"CHARACTER*8 F, S", "OPEN (1, FILE=F, STATUS=S, RECL=80.0, ERR=9, IOSTAT=I)", "CLOSE (1, DISP='DELETE')", "9 END"}, ""},
		{"a keyword under two names", []string{"OPEN (1, FILE='A', NAME='B')", "END"}, "KEYTWICE@1:26"},
		{"a keyword's number", []string{"OPEN (1, RECL='A')", "END"}, "KEYNUMBER@1:16"},
		{"a keyword's text", []string{"OPEN (1, STATUS=3)", "END"}, "KEYTEXT@1:16"},
		{"a value not in the list", []string{"OPEN (1, STATUS='NEWS')", "END"}, "KEYCHOICE@1:16"},
		{"a value in any case, blanks after", []string{"OPEN (1, STATUS='new  ')", "END"}, ""},
		{"CLOSE's STATUS is a disposition", []string{"CLOSE (1, STATUS='OLD')", "END"}, "KEYCHOICE@1:17"},
		{"READONLY, new", []string{"OPEN (1, READONLY, STATUS='NEW')", "END"}, "OPENCONFLICT@1:7"},
		{"SCRATCH, kept", []string{"OPEN (1, STATUS='SCRATCH', DISPOSE='KEEP')", "END"}, "OPENCONFLICT@1:7"},
		{"SEGMENTED, formatted", []string{"OPEN (1, RECORDTYPE='SEGMENTED', FORM='FORMATTED')", "END"}, "OPENCONFLICT@1:7"},
		{"APPEND, new", []string{"OPEN (1, ACCESS='APPEND', STATUS='NEW')", "END"}, "OPENCONFLICT@1:7"},
		{"direct, no RECL", []string{"OPEN (1, ACCESS='DIRECT')", "END"}, "NEEDRECL@1:7"},
		{"direct, no RECL, an existing file", []string{"OPEN (1, ACCESS='DIRECT', STATUS='OLD')", "END"}, ""},
		{"OPEN's unit", []string{"OPEN (UNIT=1.5)", "END"}, "BADUNIT@1:18"},
		{"USEROPEN", []string{"EXTERNAL U", "OPEN (1, USEROPEN=U)", "END"}, ""},
		{"USEROPEN of a dummy procedure", []string{"SUBROUTINE S(U)", "EXTERNAL U", "OPEN (1, USEROPEN=U)", "END"}, ""},
		{"USEROPEN not EXTERNAL", []string{"OPEN (1, USEROPEN=U)", "END"}, "USEROPENNAME@1:16"},
		{"USEROPEN of an intrinsic", []string{"INTRINSIC SIN", "OPEN (1, USEROPEN=SIN)", "END"}, "USEROPENNAME@2:16"},
		{"CONVERT", []string{"CHARACTER*8 C", "OPEN (1, CONVERT='NATIVE')", "OPEN (2, CONVERT='VAXG')", "OPEN (3, CONVERT=C)", "INQUIRE (1, CONVERT=C)", "END"}, ""},
		{"CONVERT unknown", []string{"OPEN (1, CONVERT='EBCDIC')", "END"}, "KEYCHOICE@1:16"},

		// Fortran 90's OPEN and INQUIRE (PHASE-109, subtask 4).
		{"Fortran 90's OPEN", []string{"CHARACTER*8 C", "OPEN (1, FILE='A', STATUS='REPLACE', ACTION='WRITE')", "OPEN (3, POSITION='APPEND', DELIM='QUOTE', PAD='NO')", "OPEN (2, ACTION=C, POSITION=C, DELIM=C, PAD=C)", "END"}, ""},
		{"ACTION= not in the list", []string{"OPEN (1, ACTION='UPDATE')", "END"}, "KEYCHOICE@1:16"},
		{"READONLY, ACTION='WRITE'", []string{"OPEN (1, READONLY, ACTION='WRITE')", "END"}, "OPENCONFLICT@1:7"},
		{"READONLY, ACTION='READ'", []string{"OPEN (1, READONLY, ACTION='READ')", "END"}, ""},
		{"ACTION='READ', new", []string{"OPEN (1, ACTION='READ', STATUS='NEW')", "END"}, "OPENCONFLICT@1:7"},
		{"ACTION='READ', deleted", []string{"OPEN (1, ACTION='READ', DISPOSE='DELETE')", "END"}, ""},
		{"ACTION='READ', appended", []string{"OPEN (1, ACTION='READ', ACCESS='APPEND')", "END"}, "OPENCONFLICT@1:7"},
		{"REPLACE, READONLY", []string{"OPEN (1, FILE='A', READONLY, STATUS='REPLACE')", "END"}, "OPENCONFLICT@1:7"},
		{"REPLACE, APPEND", []string{"OPEN (1, FILE='A', ACCESS='APPEND', STATUS='REPLACE')", "END"}, "OPENCONFLICT@1:7"},
		{"REPLACE without FILE=", []string{"OPEN (1, STATUS='REPLACE')", "END"}, "NEEDFILE@1:7"},
		{"POSITION=, direct", []string{"OPEN (1, ACCESS='DIRECT', RECL=4, POSITION='REWIND')", "END"}, "OPENCONFLICT@1:7"},
		{"POSITION='REWIND', APPEND", []string{"OPEN (1, ACCESS='APPEND', POSITION='REWIND')", "END"}, "OPENCONFLICT@1:7"},
		{"POSITION='APPEND', APPEND", []string{"OPEN (1, ACCESS='APPEND', POSITION='APPEND')", "END"}, ""},
		{"DELIM=, unformatted", []string{"OPEN (1, FORM='UNFORMATTED', DELIM='NONE')", "END"}, "OPENCONFLICT@1:7"},
		{"PAD=, direct", []string{"OPEN (1, ACCESS='DIRECT', RECL=4, PAD='YES')", "END"}, "OPENCONFLICT@1:7"},
		{"PAD=, direct and formatted", []string{"OPEN (1, ACCESS='DIRECT', FORM='FORMATTED', RECL=4, PAD='YES')", "END"}, ""},
		{"Fortran 90's INQUIRE", []string{"CHARACTER*9 A, P, R, W, RW, D, PD", "INQUIRE (1, ACTION=A, POSITION=P, READ=R, WRITE=W)", "INQUIRE (1, READWRITE=RW, DELIM=D, PAD=PD)", "END"}, ""},
		{"INQUIRE's ACTION= in a number", []string{"INQUIRE (1, ACTION=N)", "END"}, "KEYPLACE@1:19"},
		{"IOLENGTH=", []string{"REAL A(10)", "CHARACTER*8 C", "INTEGER*2 N", "INQUIRE (IOLENGTH=N) X, A, C(1:2), (A(I), I = 1, 3)", "END"}, ""},
		{"IOLENGTH= with a unit", []string{"INQUIRE (1, IOLENGTH=N) X", "END"}, "IOLENGTHFORM@1:7"},
		{"IOLENGTH= with no list", []string{"INQUIRE (IOLENGTH=N)", "END"}, "IOLENGTHFORM@1:7"},
		{"a list with no IOLENGTH=", []string{"LOGICAL L", "INQUIRE (1, EXIST=L) X", "END"}, "IOLENGTHFORM@2:7"},
		{"IOLENGTH= of a REAL", []string{"INQUIRE (IOLENGTH=X) Y", "END"}, "KEYPLACE@1:16"},
		{"ADVANCE='NO'", []string{"CHARACTER*8 S", "READ (5, '(A)', ADVANCE='NO', SIZE=N, EOR=10, IOSTAT=I) S", "10 WRITE (6, '(A)', ADVANCE='no ') S", "END"}, ""},
		{"ADVANCE= by a value", []string{"CHARACTER*3 A", "READ (5, '(I5)', ADVANCE=A, SIZE=N) I", "END"}, ""},
		{"ADVANCE= neither", []string{"READ (5, '(I5)', ADVANCE='MAYBE') I", "END"}, "KEYCHOICE@1:24"},
		{"ADVANCE= a number", []string{"READ (5, '(I5)', ADVANCE=1) I", "END"}, "KEYTEXT@1:24"},
		{"ADVANCE=, list-directed", []string{"READ (5, *, ADVANCE='NO') I", "END"}, "ADVANCEFORM@1:19"},
		{"ADVANCE=, internal file", []string{"CHARACTER*8 C", "READ (C, '(I5)', ADVANCE='NO') I", "END"}, "ADVANCEFORM@2:24"},
		{"ADVANCE=, direct", []string{"READ (5, '(I5)', REC=3, ADVANCE='NO') I", "END"}, "ADVANCEFORM@1:31"},
		{"ADVANCE=, unformatted", []string{"WRITE (5, ADVANCE='NO') I", "END"}, "ADVANCEFORM@1:17"},
		{"SIZE= alone", []string{"READ (5, '(I5)', SIZE=N) I", "END"}, "ADVANCENEEDED@1:24"},
		{"EOR= alone", []string{"READ (5, '(I5)', EOR=10) I", "10 CONTINUE", "END"}, "ADVANCENEEDED@1:24"},
		{"SIZE= of a REAL", []string{"READ (5, '(I5)', ADVANCE='NO', SIZE=X) I", "END"}, "BADSIZE@1:38"},
		{"EOR= in a WRITE", []string{"WRITE (6, '(I5)', ADVANCE='NO', EOR=10) I", "10 CONTINUE", "END"}, "BADSPECIFIER@1:39"},
		{"PRINT of an ASSIGNed format", []string{"ASSIGN 10 TO K", "PRINT K, 5", "10 FORMAT (I5)", "END"}, ""},
		{"OPTIONS /F77", []string{"OPTIONS /F77/NOF77", "PROGRAM P", "END"}, ""},
		{"EXTERNAL's * form", []string{"EXTERNAL F, *TAN", "END"}, "NOF77@1:20"},
		{"EXTERNAL's * form under /NOF77", []string{"OPTIONS /NOF77", "PROGRAM P", "EXTERNAL F, *TAN", "END"}, ""},
		{"EXTERNAL of a library function", []string{"OPTIONS /NOF77", "PROGRAM P", "EXTERNAL SIN, *COS", "CALL S(SIN, COS)", "END"}, ""},
		{"OPTIONS /EXTEND_SOURCE", []string{"OPTIONS /EXTEND_SOURCE/NOEXTEND_SOURCE", "PROGRAM P", "END"}, ""},
		{"OPTIONS's names cut short", []string{"OPTIONS /EXT/NOE/G/CH=B/NOC/NOI", "PROGRAM P", "END"}, ""},
		{"OPTIONS inside a unit", []string{"PROGRAM P", "OPTIONS /I4", "END"}, "OPTIONSFIRST@2:7"},
		{"OPTIONS's name that could be two", []string{"OPTIONS /NO", "PROGRAM P", "END"}, "NOTIMPL@1:7"},
		{"a CHARACTER declaration", []string{"CHARACTER*10 S", "S = 'ABC'", "PRINT *, S", "END"}, ""},
		{"a CHARACTER function", []string{"CHARACTER*4 FUNCTION F(X)", "F = 'X'", "END"}, ""},
		{"a REAL*16 function", []string{"REAL*16 FUNCTION D(X)", "D = X", "END"}, ""},
		{"two CHARACTER dummies", []string{"SUBROUTINE S(A, B)", "CHARACTER*4 A, B", "A = B", "B = A", "END"}, ""},
		{"a length after an untyped function", []string{"FUNCTION F*16(X)", "F = X", "END"}, ""},
		{"a length after an untyped INTEGER function", []string{"FUNCTION IF*4(X)", "IF = X", "END"}, ""},
		{"a bad length after an untyped function", []string{"FUNCTION IF*8(X)", "IF = X", "END"}, "BADLENGTH@1:18"},
		{"a function typed by a type statement", []string{"FUNCTION F(X)", "REAL*16 F", "F = X", "END"}, ""},
		{"a word function", []string{"FUNCTION F(X)", "INTEGER*2 F", "F = X", "END"}, ""},
		{"OPTIONS /I4 and /NOI4", []string{"OPTIONS /I4/NOI4", "PROGRAM P", "END"}, ""},
		{"RETURN i in a main program", []string{"RETURN 1", "END"}, "MAINRETURN@1:7"},
		{"RETURN i in a function", []string{"FUNCTION F()", "F = 1", "RETURN 1", "END"}, "FUNCRETURN@3:14"},
		{"RETURN i of a CHARACTER value", []string{"SUBROUTINE S", "CHARACTER C", "RETURN C", "END"}, "CHARNUMBER@3:14"},
		{"a * in a FUNCTION statement", []string{"FUNCTION F(A, *)", "F = 1", "END"}, "FUNCRETURN@1:21"},
		{"a * in a function's ENTRY", []string{"FUNCTION F(A)", "ENTRY G(*)", "F = 1", "END"}, "ENTRYRETURN@2:15"},
		{"an alternate return to no statement", []string{"CALL T(*10)", "END"}, "UNDEFLBL@1:15"},
		{"an alternate return to a FORMAT statement", []string{"CALL T(*10)", "10 FORMAT (I5)", "END"}, "NOTEXEC@1:15"},
		{"an alternate return into a block", []string{"CALL T(*10)", "IF (L) THEN", "10 CONTINUE", "END IF", "END"}, "INTOBLOCK@1:15"},
		{"an alternate return from a shared terminal's outer loop", []string{"DO 10 I = 1, 2", "CALL T(*10)", "DO 10 J = 1, 2", "10 CONTINUE", "END"}, "SHAREDTERM@2:15"},
		{"too few alternate returns", []string{"CALL T(*10)", "10 END", "SUBROUTINE T(*, *)", "END"}, "ARGCOUNT@1:12"},
		{"alternate returns counted among the arguments", []string{"CALL T(A, *10)", "10 END", "SUBROUTINE T(*)", "END"}, "ARGCOUNT@1:12"},
		{"an alternate return in another place", []string{"CALL T(A, *10)", "10 END", "SUBROUTINE T(*, A)", "END"}, "ALTPLACE@1:12"},
		{"an alternate return for a dummy", []string{"CALL T(*10)", "10 END", "SUBROUTINE T(A)", "END"}, "ALTPLACE@1:12"},
		{"an argument for an alternate return", []string{"CALL T(A)", "END", "SUBROUTINE T(*)", "END"}, "ALTPLACE@1:12"},
		{"an entry point's places, not its unit's", []string{"CALL T(*10, A)", "CALL E(A, *10)", "10 END", "SUBROUTINE T(*, A)", "ENTRY E(A, *)", "END"}, ""},
		{"a Hollerith constant", []string{"X = 4HHELL", "END"}, ""},
		{"an octal constant", []string{"I = '17'O", "END"}, ""},
		{"a COMPLEX constant", []string{"X = (1.0, 2.0)", "END"}, ""},
		{"a substring of a REAL", []string{"C(1:3) = 'ABC'", "END"}, "SUBSTR@1:7"},
		{"a substring of a function", []string{"IF (C(I)(1:1) .EQ. 'X') STOP", "END"}, "SUBSTR@1:11"},
		{"substrings", []string{"CHARACTER*8 S, T(3)*4", "S(2:3) = T(I)(:J)", "S(I:) = S", "L = S(I:I+1) .EQ. T(2)(4:4)", "END"}, ""},
		{"a substring out of its variable", []string{"CHARACTER*8 S", "S(0:3) = 'A'", "S(5:9) = 'A'", "S(4:3) = 'A'", "END"}, "SUBRANGE@2:7 SUBRANGE@3:7 SUBRANGE@4:7"},
		{"a substring's one bound out", []string{"CHARACTER*8 S", "S(I:9) = 'A'", "S(0:I) = 'A'", "END"}, "SUBBOUND@2:7 SUBBOUND@3:7"},
		{"a substring of a constant", []string{"CHARACTER*8 S", "PARAMETER (S = 'ABC')", "PRINT *, S(1:2)", "END"}, "BADUSE@3:16"},
		{"a section", []string{"CHARACTER*8 S(2)", "PRINT *, S(1:2)", "END"}, ""},
		{"a field of a name that isn't a record", []string{"X = R.F + 1", "END"}, "NOTRECORD@1:11"},
		{"an implied-DO list", []string{"PRINT *, (I, I = 1, 3)", "END"}, ""},
		{"WRITE with ERR=", []string{"WRITE (*, *, ERR=10) X", "10 END"}, ""},
		{"direct access", []string{"WRITE (1'10) X", "READ (1, REC=N, FMT=10, ERR=20, IOSTAT=I) X", "10 FORMAT (F5.0)", "20 END"}, ""},
		{"direct access to *", []string{"WRITE (*, REC=1) X", "END"}, "DIRECTUNIT@1:14"},
		{"direct access to an internal file", []string{"CHARACTER*8 S", "WRITE (S, '(I3)', REC=1) X", "END"}, "DIRECTUNIT@2:14"},
		{"direct access, list-directed", []string{"WRITE (1'2, *) X", "END"}, "DIRECTFORM@1:19"},
		{"direct access, namelist", []string{"NAMELIST /G/ X", "WRITE (1'2, G)", "END"}, "DIRECTFORM@2:19"},
		{"direct access with END=", []string{"READ (1'2, END=10) X", "10 END"}, "DIRECTEND@1:18"},
		{"a CHARACTER record number", []string{"CHARACTER C", "READ (1'C) X", "END"}, "BADREC@2:15"},
		{"a REAL record number", []string{"READ (1'2.0) X", "END"}, ""},
		{"FIND", []string{"FIND (1'2)", "FIND (UNIT=1, REC=N, ERR=9, IOSTAT=I)", "9 END"}, ""},
		{"FIND with no record", []string{"FIND (UNIT=1)", "END"}, "FINDREC@1:7"},
		{"DEFINE FILE", []string{"INTEGER*2 N2", "DEFINE FILE 3(100, 10, U, NR), LUN(M, 2, U, N2)", "END"}, ""},
		{"DEFINE FILE of a REAL", []string{"DEFINE FILE 3(1.5, 10, U, NR)", "END"}, "DEFINEUNIT@1:21"},
		{"DEFINE FILE's REAL variable", []string{"DEFINE FILE 3(100, 10, U, X)", "END"}, "ASSOCVAR@1:33"},
		{"DEFINE FILE's dummy", []string{"SUBROUTINE S(N)", "DEFINE FILE 3(100, 10, U, N)", "END"}, "ASSOCVAR@2:33"},
		{"ASSOCIATEVARIABLE", []string{"OPEN (1, ACCESS='DIRECT', RECL=4, ASSOCIATEVARIABLE=NR)", "END"}, ""},
		{"ASSOCIATEVARIABLE an element", []string{"DIMENSION N(2)", "OPEN (1, ACCESS='DIRECT', RECL=4, ASSOCIATEVARIABLE=N(1))", "END"}, "ASSOCVAR@2:59"},
		{"ASSOCIATEVARIABLE a byte", []string{"BYTE B", "OPEN (1, ACCESS='DIRECT', RECL=4, ASSOCIATEVARIABLE=B)", "END"}, "ASSOCVAR@2:59"},
		{"a Hollerith bound", []string{"DIMENSION A(1H1)", "END"}, "ARRAYSIZE@1:17"},
		{"an octal integer", []string{"I = \"17 + 1", "DIMENSION A(\"10)", "A(8) = I", "END"}, "LATEDECL@2:7"},
		{"an octal integer too big", []string{"I = \"777777777777", "END"}, "INTRANGE@1:11"},
		{"NOTIMPL in an incomplete unit", []string{"DICTIONARY 'A'", "DICTIONARY 'B'", "END"}, "NOTIMPL@1:7 NOTIMPL@2:7"},

		// Constants with no type of their own (sections 2.2.1.4, 2.2.1.6,
		// 2.2.1.7), and RADIX-50 constants (appendix B.3).
		{"the manual's Hollerith forms", []string{"INTEGER*2 ICOUNT", "REAL*8 DOUBLE", "RALPHA = 4HABCD", "JCOUNT = ICOUNT + 2HXY", "DOUBLE = 8HABCDEFGH", "IF (N .EQ. 1HZ) GO TO 10", "I = 1HC - 1HA", "J = .NOT. 1HB", "IF (2HAB) 10, 10, 10", "10 END"}, ""},
		{"the manual's typeless forms", []string{"INTEGER*2 ICOUNT", "REAL*8 DOUBLE", "RALPHA = '99AF2'X", "JCOUNT = ICOUNT + '777'O", "DOUBLE = 'FFF99A'X", "IF (N .EQ. '123'O) GO TO 10", "I = '7777'O - 'A39'X", "J = .NOT. '73777'O", "IF ('AF77'X) 10, 10, 10", "10 END"}, ""},
		{"a Hollerith count after a star", []string{"I = N*2HAB", "END"}, ""},
		{"a type's length isn't a count", []string{"REAL*8 H", "REAL*4 R", "CHARACTER*4 HOLD", "H = 1.0", "R = 2.0", "HOLD = 'A'", "END"}, ""},
		{"too many digits for a word", []string{"INTEGER*2 I", "I = '12345'X", "END"}, "TYPELESSCUT@2:11"},
		{"leading zeros aren't too many", []string{"INTEGER*2 I", "I = '00001234'X", "END"}, ""},
		{"a typeless constant's bad digit", []string{"I = '789'O", "END"}, "BADDIGITS@1:11"},
		{"a bad digit in DATA", []string{"DATA I /'FG'X/", "END"}, "BADDIGITS@1:15"},
		{"more than 128 bits", []string{"I = '100000000000000000000000000000000'X", "END"}, "TYPELESSLONG@1:11"},
		{"128 bits as a REAL*16", []string{"REAL*16 Q", "Q = 'FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF'X", "END"}, ""},
		{"Hollerith characters too many", []string{"INTEGER*2 I", "I = 3HABC", "END"}, "HOLLCUT@2:11"},
		{"trailing blanks aren't too many", []string{"INTEGER*2 I", "I = 4HAB  ", "END"}, ""},
		{"a character constant too long", []string{"X = 'ABCDE'", "END"}, "HOLLCUT@1:11"},
		{"too long beside a number", []string{"INTEGER*2 I", "L = I .EQ. 3HABC", "END"}, "HOLLCUT@2:18"},
		{"a default integer's length", []string{"I = 5HABCDE", "END"}, "HOLLCUT@1:11"},
		{"as a list item, a default integer", []string{"TYPE *, 5HABCDE", "END"}, "HOLLCUT@1:15"},
		{"reserved bits assigned", []string{"X = '8000'X", "END"}, ""},
		{"reserved bits in an expression", []string{"X = Y + '8000'X", "END"}, "BADTYPELESS@1:15"},
		{"reserved bits as a statement function's value", []string{"F(A) = '8000'X", "X = F(1.0)", "END"}, "BADTYPELESS@1:14"},
		{"reserved bits compared", []string{"L = Y .EQ. '8000'X", "END"}, "BADTYPELESS@1:18"},
		{"a Hollerith constant as CHARACTER", []string{"CHARACTER*4 C", "C = 4HABCD", "END"}, "NOCHARVALUE@2:11"},
		{"a typeless constant as CHARACTER", []string{"CHARACTER*4 C", "C = '41'X", "END"}, "NOCHARVALUE@2:11"},
		{"a Hollerith constant compared to CHARACTER", []string{"CHARACTER*4 C", "L = C .EQ. 4HABCD", "END"}, "NOCHARVALUE@2:18"},
		{"a Hollerith constant joined", []string{"CHARACTER*4 C", "C = C // 1HA", "END"}, "NOCHARVALUE@2:16"},
		{"a typeless constant joined", []string{"CHARACTER*4 C", "C = '41'X // C", "END"}, "NOCHARVALUE@2:11"},
		{"character constants still compare", []string{"CHARACTER*4 C", "L = C .EQ. 'AB'", "L = 'AB' .EQ. 'CD'", "END"}, ""},
		{"a CHARACTER variable is still no number", []string{"CHARACTER*4 C", "I = C", "END"}, "ASSIGNTYPE@2:7"},
		{"a typeless argument too long", []string{"CALL S('100000000'X)", "END"}, "TYPELESSCUT@1:14"},
		{"a typeless argument to CHARACTER", []string{"CALL S('41'X)", "END", "SUBROUTINE S(C)", "CHARACTER*(*) C", "END"}, "HOLLCHAR@1:14"},
		{"a typeless argument by value", []string{"CALL S(%VAL('41'X))", "END"}, ""},
		{"RADIX-50 in DATA", []string{"INTEGER*2 I", "INTEGER J, K(2)", "DATA I /3RABC/, J /6RABCDEF/, K /12RABC$.0123 XY, 1R9/", "END"}, ""},
		{"RADIX-50 repeated", []string{"INTEGER*2 I(3)", "DATA I /3*3RABC/", "END"}, ""},
		{"RADIX-50 in a type statement", []string{"INTEGER*2 I /3RABC/", "END"}, ""},
		{"RADIX-50 in a structure", []string{"STRUCTURE /S/", "INTEGER*2 I /3RABC/", "END STRUCTURE", "RECORD /S/ R", "END"}, ""},
		{"RADIX-50 in lowercase", []string{"INTEGER*2 I", "DATA I /3Rabc/", "END"}, ""},
		{"RADIX-50's colon", []string{"INTEGER J", "DATA J /4RDK0:/", "END"}, "BADRAD50@2:15"},
		{"RADIX-50's 13 characters", []string{"REAL*16 Q", "DATA Q /13RABCDEFGHIJKLM/", "END"}, "RAD50LONG@2:15"},
		{"RADIX-50 assigned", []string{"I = 3RABC", "END"}, "RAD50PLACE@1:11"},
		{"RADIX-50 in an expression", []string{"I = J + 3RABC", "END"}, "RAD50PLACE@1:15"},
		{"RADIX-50 as an argument", []string{"CALL S(3RABC)", "END"}, "RAD50PLACE@1:14"},
		{"RADIX-50 in PARAMETER", []string{"PARAMETER (I = 3RABC)", "END"}, "RAD50PLACE@1:22"},
		{"RADIX-50 cut short", []string{"DATA I /6RABC", "END"}, "RAD50END@1:15 SYNTAX@1:20"},

		// DATA and initial values.
		{"DATA, too few values", []string{"DATA X, Y /1.0/", "END"}, "DATACOUNT@1:15"},
		{"DATA, too many values", []string{"DATA X /1.0, 2.0/", "END"}, "DATACOUNT@1:20"},
		{"DATA, too many from a repeat", []string{"DATA X /2*1.0/", "END"}, "DATACOUNT@1:15"},
		{"DATA, a whole array short", []string{"DIMENSION A(3)", "DATA A /2*0.0/", "END"}, "DATACOUNT@2:12"},
		{"DATA, an unending implied DO", []string{"DIMENSION A(3)", "DATA (A(1), I=1,2000000000) /1.0/", "END"}, "DATACOUNT@2:13"},
		{"a scalar's initial values", []string{"REAL X/1.0, 2.0/", "END"}, "DATACOUNT@1:19"},
		{"an array's initial values short", []string{"REAL A(3)/1.0/", "END"}, "DATACOUNT@1:12"},
		{"an array's initial values before its dimensions", []string{"REAL A/1.0, 2.0/", "DIMENSION A(2)", "END"}, ""},
		{"a repeat of zero", []string{"DATA X /0*1.0/", "END"}, "DATAREPEAT@1:15"},
		{"a REAL repeat", []string{"DATA X /1.5*1.0/", "END"}, "DATAREPEAT@1:15"},
		{"a constant's name as a repeat", []string{"PARAMETER (N=2)", "DATA X, Y /N*1.0/", "END"}, ""},
		{"a variable's name as a value", []string{"DATA X /Y/", "END"}, "DATAVALUE@1:15"},
		{"a constant defined and used", []string{"PARAMETER (P=2.0)", "DATA X /-P/", "END"}, ""},
		{"a dummy argument", []string{"SUBROUTINE S(X)", "DATA X /1.0/", "END"}, "DATADUMMY@2:12"},
		{"a function's result", []string{"FUNCTION F(X)", "DATA F /1.0/", "F = X", "END"}, "BADUSE@2:12"},
		{"the unit's name", []string{"PROGRAM P", "DATA P /1.0/", "END"}, "BADUSE@2:12"},
		{"a constant", []string{"PARAMETER (P=1.0)", "DATA P /2.0/", "END"}, "BADUSE@2:12"},
		{"blank common", []string{"COMMON X", "DATA X /1.0/", "END"}, "DATABLANK@2:12"},
		{"blank common by EQUIVALENCE", []string{"COMMON X", "EQUIVALENCE (X, Y)", "DATA Y /1.0/", "END"}, "DATABLANK@3:12"},
		{"a named block in any unit", []string{"COMMON /B/ X", "DATA X /1.0/", "END"}, ""},
		{"an element outside", []string{"DIMENSION A(3)", "DATA A(4) /1.0/", "END"}, "DATARANGE@2:12"},
		{"an element's subscripts", []string{"DIMENSION A(3)", "DATA A(1,1) /1.0/", "END"}, "SUBSCRIPTS@2:12"},
		{"subscripts on a variable", []string{"DATA X(1) /1.0/", "END"}, "NOTARRAY@1:12"},
		{"a variable subscript", []string{"DIMENSION A(3)", "DATA A(N) /1.0/", "END"}, "DATACONST@2:14"},
		{"a REAL subscript", []string{"DIMENSION A(3)", "DATA A(1.0) /1.0/", "END"}, "DATACONST@2:14"},
		{"a constant's name as a subscript", []string{"PARAMETER (N=2)", "DIMENSION A(3)", "DATA A(N) /1.0/", "END"}, ""},
		{"an assumed-size array", []string{"SUBROUTINE S(A)", "DIMENSION A(*)", "DATA A /1.0/", "END"}, "DATADUMMY@3:12"},
		{"a substring of a number", []string{"DATA X(1:2) /'AB'/", "END"}, "DATASUBSTR@1:12"},
		{"a substring out of range", []string{"CHARACTER*2 C", "DATA C(2:3) /'AB'/", "END"}, "DATASUBRANGE@2:12"},
		{"a section, not yet", []string{"CHARACTER*2 C(2)", "DATA C(1:1) /'A'/", "END"}, "NOTIMPL@2:12"},
		{"a bare name in an implied DO", []string{"DATA (X, I=1,2) /2*1.0/", "END"}, "DATAFORM@1:13"},
		{"a REAL implied-DO variable", []string{"DIMENSION A(3)", "DATA (A(X), X=1,3) /3*1.0/", "END"}, "DATADOVAR@2:19"},
		{"an implied-DO variable reused", []string{"DIMENSION A(3,3)", "DATA ((A(I,I), I=1,3), I=1,3) /9*1.0/", "END"}, "DATADOVAR@2:22"},
		{"an implied-DO step of zero", []string{"DIMENSION A(3)", "DATA (A(I), I=1,3,0) /3*1.0/", "END"}, "DATADOSTEP@2:25"},
		{"an implied-DO that runs no times", []string{"DIMENSION A(3)", "DATA (A(I), I=3,1) /1.0/", "END"}, "DATACOUNT@2:27"},
		{"an implied-DO's limit from an outer", []string{"DIMENSION A(3,3)", "DATA ((A(I,J), I=1,J), J=1,2) /3*1.0/", "END"}, ""},
		{"the implied-DO variable isn't the unit's", []string{"REAL I", "DIMENSION A(3)", "DATA (A(I), I=1,3) /3*1.0/", "END"}, "DATADOVAR@3:19"},
		{"a character for a number is allowed", []string{"DATA I /'ABCDE'/", "END"}, ""},
		{"a number for a long CHARACTER", []string{"CHARACTER*2 C", "DATA C /7/", "END"}, "DATACHAR@2:15"},
		{"a code too large", []string{"CHARACTER C", "DATA C /256/", "END"}, "DATACHAR@2:15"},
		{"a REAL for a CHARACTER", []string{"CHARACTER C", "DATA C /1.0/", "END"}, "DATACHAR@2:15"},
		{"hexadecimal for a CHARACTER", []string{"CHARACTER C", "DATA C /'41'X/", "END"}, ""},
		{"hexadecimal too large for a CHARACTER", []string{"CHARACTER C", "DATA C /'141'X/", "END"}, "DATACHAR@2:15"},
		{"a REAL for a LOGICAL", []string{"LOGICAL L", "DATA L /1.0/", "END"}, "DATATYPE@2:15"},
		{"a value out of range", []string{"INTEGER*2 K/70000/", "END"}, "INTRANGE@1:19"},
		{"a value twice", []string{"DATA X /1.0/, X /2.0/", "END"}, "DATATWICE@1:21"},
		{"elements twice", []string{"DIMENSION A(3)", "DATA A /3*1.0/, A(2) /2.0/", "END"}, "DATATWICE@2:23"},
		{"a value twice by EQUIVALENCE", []string{"EQUIVALENCE (X, Y)", "DATA X /1.0/", "DATA Y /2.0/", "END"}, "DATATWICE@3:12"},
		{"a value twice in a block", []string{"COMMON /B/ X, Y", "DATA X /1.0/", "END", "SUBROUTINE S", "COMMON /B/ Z", "DATA Z /2.0/", "END"}, "DATATWICE@6:12"},
		{"two units, two places in a block", []string{"COMMON /B/ X, Y", "DATA X /1.0/", "END", "SUBROUTINE S", "COMMON /B/ Z, W", "DATA W /2.0/", "END"}, ""},
		{"substrings apart", []string{"CHARACTER*4 C", "DATA C(1:2) /'AB'/, C(3:4) /'CD'/", "END"}, ""},
		{"substrings overlapping", []string{"CHARACTER*4 C", "DATA C(1:2) /'AB'/, C(2:3) /'CD'/", "END"}, "DATATWICE@2:27"},
		{"an undeclared name under IMPLICIT NONE", []string{"IMPLICIT NONE", "DATA X /1.0/", "END"}, "NOTYPE@2:12"},
		{"a name in DATA isn't a function", []string{"DATA F /1.0/", "X = F(1.0)", "END"}, "NOTARRAY@2:11"},
		{"a labeled DATA can't end a loop", []string{"DO 10 I = 1, 2", "10 DATA X /1.0/", "END"}, "DOTERM@2:7"},

		// SAVE.
		{"SAVE of everything", []string{"SAVE", "END"}, ""},
		{"SAVE of a name and a block", []string{"COMMON /B/ Y", "SAVE /B/, X", "END"}, ""},
		{"SAVE before its block", []string{"SAVE /B/", "COMMON /B/ Y", "END"}, ""},
		{"SAVE of an unknown block", []string{"SAVE /B/", "END"}, "SAVEBLOCK@1:13"},
		{"SAVE of blank common", []string{"COMMON X", "SAVE //", "END"}, "SAVEBLANK@2:12"},
		{"SAVE of a name in a block", []string{"COMMON /B/ X", "SAVE X", "END"}, "SAVECOMMON@2:12"},
		{"SAVE of a dummy", []string{"SUBROUTINE S(X)", "SAVE X", "END"}, "SAVEDUMMY@2:12"},
		{"SAVE of a procedure", []string{"EXTERNAL F", "SAVE F", "END"}, "BADUSE@2:12"},
		{"SAVE of a constant", []string{"PARAMETER (P=1)", "SAVE P", "END"}, "BADUSE@2:12"},
		{"SAVE of an array declared later", []string{"SAVE A", "DIMENSION A(3)", "A(1) = 2.0", "END"}, ""},
		{"a saved name isn't a function", []string{"SAVE F", "X = F(1.0)", "END"}, "NOTARRAY@2:11"},

		// EXTERNAL and INTRINSIC.
		{"EXTERNAL, called", []string{"EXTERNAL S", "CALL S", "END"}, ""},
		{"EXTERNAL, referenced", []string{"EXTERNAL F", "X = F(1.0)", "END"}, ""},
		{"EXTERNAL of an intrinsic's name", []string{"EXTERNAL SQRT", "X = SQRT(1.0)", "END"}, ""},
		{"EXTERNAL and never used", []string{"EXTERNAL B", "END"}, ""},
		{"EXTERNAL as a variable", []string{"EXTERNAL F", "X = F", "END"}, "BADUSE@2:11"},
		{"EXTERNAL assigned", []string{"EXTERNAL F", "F = 1.0", "END"}, "BADUSE@2:7"},
		{"EXTERNAL as an argument", []string{"EXTERNAL F", "CALL S(F)", "END"}, ""},
		{"EXTERNAL of a dummy", []string{"SUBROUTINE S(F)", "EXTERNAL F", "X = F(1.0)", "END"}, ""},
		{"EXTERNAL twice", []string{"EXTERNAL F, F", "END"}, "DUPATTR@1:19"},
		{"EXTERNAL of an array", []string{"DIMENSION A(3)", "EXTERNAL A", "END"}, "BADUSE@2:16"},
		{"EXTERNAL, then an array", []string{"EXTERNAL A", "DIMENSION A(3)", "END"}, "BADUSE@2:17"},
		{"EXTERNAL, then in COMMON", []string{"EXTERNAL A", "COMMON A", "END"}, "BADUSE@2:14"},
		{"EXTERNAL of a name in COMMON", []string{"COMMON A", "EXTERNAL A", "END"}, "BADUSE@2:16"},
		{"EXTERNAL of the unit", []string{"SUBROUTINE S", "EXTERNAL S", "END"}, "BADUSE@2:16"},
		{"EXTERNAL, in EQUIVALENCE", []string{"EXTERNAL A", "EQUIVALENCE (A, B)", "END"}, "BADUSE@2:20"},
		{"EXTERNAL, a statement function", []string{"EXTERNAL F", "F(X) = X", "END"}, "BADUSE@2:7"},
		{"EXTERNAL, then a constant", []string{"EXTERNAL P", "PARAMETER (P=1)", "END"}, "BADUSE@2:18"},
		{"EXTERNAL and a unit in the file", []string{"EXTERNAL S", "END", "SUBROUTINE S", "END"}, ""},
		{"EXTERNAL and a BLOCK DATA in the file", []string{"EXTERNAL B", "END", "BLOCK DATA B", "END"}, ""},
		{"INTRINSIC, referenced", []string{"INTRINSIC SQRT", "X = SQRT(2.0)", "END"}, ""},
		{"INTRINSIC of a constant function", []string{"INTRINSIC ABS", "PARAMETER (P=ABS(-1))", "X = ABS(-1.0)", "END"}, ""},
		{"INTRINSIC of a stranger", []string{"INTRINSIC FRED", "END"}, "BADINTRINSIC@1:17"},
		{"INTRINSIC and EXTERNAL", []string{"EXTERNAL SQRT", "INTRINSIC SQRT", "END"}, "DUPATTR@2:17"},
		{"INTRINSIC as an argument", []string{"INTRINSIC SQRT", "CALL S(SQRT)", "END"}, ""},
		{"INTRINSIC SIZEOF as an argument", []string{"INTRINSIC SIZEOF", "CALL S(SIZEOF)", "END"}, "NOTPASSABLE@2:14"},
		{"EXTERNAL as an argument", []string{"EXTERNAL F", "CALL S(F)", "END"}, ""},
		{"INTRINSIC as an output item", []string{"INTRINSIC SQRT", "PRINT *, SQRT", "END"}, "BADUSE@2:16"},
		{"INTRINSIC called", []string{"INTRINSIC SQRT", "CALL SQRT", "END"}, "BADUSE@2:12"},
		{"INTRINSIC of a dummy", []string{"SUBROUTINE S(SQRT)", "INTRINSIC SQRT", "END"}, "BADUSE@2:17"},
		{"INTRINSIC, given a type", []string{"INTRINSIC SQRT", "REAL SQRT", "END"}, ""},

		// BLOCK DATA.
		{"BLOCK DATA", []string{"BLOCK DATA B", "COMMON /C/ X", "DATA X /1.0/", "END"}, ""},
		{"BLOCK DATA with no name", []string{"BLOCK DATA", "COMMON /C/ X", "END"}, ""},
		{"two without names", []string{"BLOCK DATA", "END", "BLOCK DATA", "END"}, "DUPUNIT@3:7"},
		{"two with one name", []string{"BLOCK DATA B", "END", "BLOCK DATA B", "END"}, "DUPUNIT@3:7"},
		{"a BLOCK DATA named for a routine", []string{"SUBROUTINE B", "END", "BLOCK DATA B", "END"}, "DUPUNIT@3:7"},
		{"a BLOCK DATA named for a block", []string{"BLOCK DATA B", "COMMON /B/ X", "END"}, "COMMONNAME@2:15"},
		{"a BLOCK DATA called", []string{"CALL B", "END", "BLOCK DATA B", "END"}, "BADUSE@1:12"},
		{"an executable in BLOCK DATA", []string{"BLOCK DATA B", "COMMON /C/ X", "X = 1.0", "GO TO 10", "END"}, "BLOCKSTMT@3:7 BLOCKSTMT@4:7"},
		{"EXTERNAL in BLOCK DATA", []string{"BLOCK DATA B", "EXTERNAL F", "END"}, "BLOCKSTMT@2:7"},
		{"FORMAT in BLOCK DATA", []string{"BLOCK DATA B", "10 FORMAT (I5)", "END"}, "BLOCKSTMT@2:7"},
		{"a local in BLOCK DATA", []string{"BLOCK DATA B", "DATA X /1.0/", "END"}, "DATABLOCK@2:12"},
		{"blank common in BLOCK DATA", []string{"BLOCK DATA B", "COMMON X", "DATA X /1.0/", "END"}, "DATABLANK@3:12"},
		{"a local declared in BLOCK DATA", []string{"BLOCK DATA B", "REAL X", "COMMON /C/ Y", "END"}, ""},
		{"the BLOCK DATA's name", []string{"BLOCK DATA B", "COMMON /C/ Y", "DATA B /1.0/", "END"}, "BADUSE@3:12"},

		// References between units.
		{"a function's type", []string{"I = IFUN(1.0)", "END", "REAL FUNCTION IFUN(X)", "IFUN = X", "END"}, "FUNCTYPE@1:11"},
		{"a function's type agreeing", []string{"REAL IFUN", "X = IFUN(1.0)", "END", "REAL FUNCTION IFUN(X)", "IFUN = X", "END"}, ""},
		{"a function called", []string{"CALL F(1.0)", "END", "FUNCTION F(X)", "F = X", "END"}, "BADUSE@1:12"},
		{"a subroutine referenced", []string{"X = S(1.0)", "END", "SUBROUTINE S(X)", "END"}, "BADUSE@1:11"},
		{"a unit as a variable", []string{"S = 1", "END", "SUBROUTINE S", "END"}, "BADUSE@1:7"},
		{"the main program called", []string{"PROGRAM P", "END", "SUBROUTINE S", "CALL P", "END"}, "BADUSE@4:12"},
		{"too few arguments", []string{"CALL S(1)", "END", "SUBROUTINE S(A, B)", "END"}, "ARGCOUNT@1:12"},
		{"too many arguments", []string{"X = F(1.0, 2.0)", "END", "FUNCTION F(A)", "F = A", "END"}, "ARGCOUNT@1:11"},
		{"null arguments count", []string{"CALL S(1,)", "END", "SUBROUTINE S(A, B)", "END"}, ""},
	}

	for _, c := range cases {
		lines := make([]string, len(c.lines))
		for i, l := range c.lines {
			lines[i] = l

			if !strings.HasPrefix(l, "CDEC$") {
				lines[i] = fixedLine(l)
			}
		}

		_, ms := analyzeLines(t, "T.FOR", lines...)

		var got []string
		for _, m := range ms {
			got = append(got, fmt.Sprintf("%s@%d:%d", m.Ident, m.Pos.Line, m.Pos.Column))
		}

		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: got %q, want %q", c.name, g, c.want)

			for _, m := range ms {
				t.Log(m.String())
			}
		}
	}
}

// TestFormatContinued checks that a FORMAT statement's error points into
// the continuation line the bad character is on.
func TestFormatContinued(t *testing.T) {
	_, ms := analyzeLines(t, "T.FOR",
		"   10 FORMAT (1X,",
		"     &I3,,F8)",
		"      END")

	if len(ms) != 1 || ms[0].Ident != "FMTSYNTAX" || ms[0].Pos.Line != 2 || ms[0].Pos.Column != 13 {
		t.Errorf("got %v", ms)
	}
}

// TestElementNumber checks an element's place in storage order (section
// 2.2.3.3), for the constant subscripts EQUIVALENCE and DATA use.
func TestElementNumber(t *testing.T) {
	prog, ms := analyzeLines(t, "T.FOR",
		"      SUBROUTINE S(D, E, N)",
		"      DIMENSION BOS(3,3,3), V(0:9), W(-2:2,5:6), D(2:3,0:*), E(N)",
		"      END")

	if len(ms) != 0 {
		t.Fatalf("messages: %v", ms)
	}

	u := prog.Units[0]

	cases := []struct {
		name string
		subs []int
		want int // -1 if it isn't an element
	}{
		// Figure 2-1's memory positions, each one more than the number.
		{"BOS", []int{1, 1, 1}, 0},
		{"BOS", []int{3, 1, 1}, 2},
		{"BOS", []int{1, 2, 1}, 3},
		{"BOS", []int{2, 1, 3}, 19},
		{"BOS", []int{3, 3, 3}, 26},
		{"V", []int{0}, 0},
		{"V", []int{9}, 9},
		{"W", []int{-2, 5}, 0},
		{"W", []int{2, 5}, 4},
		{"W", []int{-2, 6}, 5},
		{"W", []int{0, 6}, 7},
		{"D", []int{2, 0}, 0},
		{"D", []int{3, 1000}, 2001}, // no upper bound on the last

		{"BOS", []int{4, 1, 1}, -1},
		{"BOS", []int{1, 1}, -1},
		{"V", []int{-1}, -1},
		{"V", []int{10}, -1},
		{"W", []int{0, 4}, -1},
		{"D", []int{4, 0}, -1},
		{"D", []int{2, -1}, -1},
		{"E", []int{1}, -1},
	}

	for _, c := range cases {
		got, ok := u.Lookup(c.name).ElementNumber(c.subs)
		if !ok {
			got = -1
		}

		if got != c.want {
			t.Errorf("%s%v: got %d, want %d", c.name, c.subs, got, c.want)
		}
	}
}

// fixedLine is a test's line in fixed form: a leading label of digits
// goes in the label field, the rest in the statement field.
func fixedLine(l string) string {
	i := 0
	for i < len(l) && l[i] >= '0' && l[i] <= '9' {
		i++
	}

	if i > 0 && i < len(l) && l[i] == ' ' {
		return fmt.Sprintf("%-6s%s", l[:i], l[i+1:])
	}

	return "      " + l
}

// expressionUnit is the declarations TestExpressions's expressions are
// analyzed under.
var expressionUnit = []string{
	"      SUBROUTINE E(D, DA)",
	"      INTEGER I, J, IA(0:4), DA(*)",
	"      REAL X, Y, A(5)",
	"      LOGICAL L, M",
}

// expressionOf analyzes text as the one item of a PRINT statement in
// expressionUnit, returning the item's dump.
func expressionOf(t *testing.T, text string) (string, []diag.Message) {
	t.Helper()

	lines := append(append([]string{}, expressionUnit...), "      PRINT *, "+text, "      END")
	prog, ms := analyzeLines(t, "E.FOR", lines...)

	p, ok := prog.Units[0].Body[0].(*IO)
	if !ok || len(p.Items) != 1 || p.Items[0].Value == nil {
		t.Fatalf("%s: no item: %s", text, Dump(prog))
	}

	return DumpExpr(p.Items[0].Value), ms
}

// TestExpressions checks expressions' types, the conversions mixed
// operations get (section 2.3.1.2), and folding.
func TestExpressions(t *testing.T) {
	cases := map[string]string{
		// Leaves.
		"I":       "I",
		"X":       "X",
		"L":       "L",
		"D":       "D",
		"A":       "A[]",
		"A(I)":    "A[I]",
		"IA(J)":   "IA[J]",
		"DA(3)":   "DA[3]",
		"A(X)":    "A[(INTEGER X)]",
		"A(L)":    "A[(INTEGER L)]",
		"F(I)":    "F(I)",
		"K(X)":    "K(X)",
		"F(A)":    "F(A[])",
		"F((I))":  "F((copy I))",
		"F(I+1)":  "F((+:I I 1))",
		"F(1)":    "F(1)",
		"'IT''S'": "'IT''S'",

		// Arithmetic: the result has the higher rank's type.
		"I + J":     "(+:I I J)",
		"I + X":     "(+:R (REAL I) X)",
		"X * I":     "(*:R X (REAL I))",
		"I / J * X": "(*:R (REAL (/:I I J)) X)",
		"-I":        "(-:I I)",
		"-X":        "(-:R X)",
		"+X":        "X",
		"L + 1":     "(+:I (INTEGER L) 1)",
		"L + X":     "(+:R (REAL (INTEGER L)) X)",
		"-L":        "(-:I (INTEGER L))",
		"(I + J)*2": "(*:I (+:I I J) 2)",

		// Comparisons: LOGICAL, the operands converted to one type.
		"I .LT. J":   "(.LT.:I I J)",
		"I .GE. X":   "(.GE.:R (REAL I) X)",
		"X+1 .EQ. Y": "(.EQ.:R (+:R X 1.0) Y)",
		"L .NE. M":   "(.NE.:I (INTEGER L) (INTEGER M))",

		// Logical operators: LOGICAL on LOGICALs, bitwise INTEGER
		// otherwise.
		"L .AND. M":       "(.AND.:L L M)",
		"L .OR. I .GT. J": "(.OR.:L L (.GT.:I I J))",
		".NOT. L":         "(.NOT.:L L)",
		"I .AND. J":       "(.AND.:I I J)",
		"I .OR. L":        "(.OR.:I I (INTEGER L))",
		".NOT. I":         "(.NOT.:I I)",
		"L .AND. .NOT. M": "(.AND.:L L (.NOT.:L M))",

		// Folding.
		"2 + 3":          "5",
		"7 / 2":          "3",
		"-7 / 2":         "-3",
		"2 * 3 + 4":      "10",
		"1 + 2.5":        "3.5",
		"1 / 4 + 1 / 4":  "0",
		"1.0 / 3":        "0.33333334",
		"-2147483648":    "-2147483648",
		"- (3)":          "-3",
		"2 .GT. 1":       ".TRUE.",
		"2.5 .LE. 1":     ".FALSE.",
		".NOT. .TRUE.":   ".FALSE.",
		".TRUE. .AND. 5": "5",
		"6 .AND. 3":      "2",
		"I + (2 - 2)":    "(+:I I 0)",
		// 2**24 + 1 is halfway between two F_floating values: the VAX
		// rounds it away from zero, where IEEE arithmetic would round it
		// to even (16777216).
		"16777217 + 0.0": "1.6777218E+07",
		"1E-38 / 1E10":   "0.0",

		// Forms compiled only as constant expressions (constant.go).
		"2 ** 10":               "1024",
		"2.0 ** (-2)":           "0.25",
		"I + 2 ** 3":            "(+:I I 8)",
		"MAX(1, 4) * J":         "(*:I 4 J)",
		"ICHAR('A')":            "65",
		"NINT(2.5D0)":           "3",
		"IMAG((1.0, 2.0))":      "2.0",
		"'AB' // 'C'":           "'ABC'",
		"'A' .LT. 'B'":          ".TRUE.",
		".TRUE. .EQV. .FALSE.":  ".FALSE.",
		"LGE('B', 'A') .AND. L": "(.AND.:L .TRUE. L)",
	}

	for text, want := range cases {
		got, ms := expressionOf(t, text)

		if len(ms) != 0 {
			t.Errorf("%s: %v", text, ms)

			continue
		}

		if got != want {
			t.Errorf("%s: got %s, want %s", text, got, want)
		}
	}
}

// TestConstants checks constants' values: REAL ones rounded to
// F_floating once, as the VAX rounds, and given as the longword the
// MACRO file will hold.
func TestConstants(t *testing.T) {
	cases := map[string]uint32{
		"1.0":       0x00004080,
		"1.5":       0x000040C0,
		"-2.5":      0x0000C120,
		"0.1":       0xCCCD3ECC,
		"1E3":       0x0000457A,
		"1.":        0x00004080,
		".5":        0x00004000,
		"3 * 0.5":   0x000040C0,
		"1 / 3.0":   0xAAAB3FAA,
		"16777217.": 0x00014C80, // halfway, rounded away from zero
		"0.0":       0,
	}

	for text, want := range cases {
		lines := append(append([]string{}, expressionUnit...), "      X = "+text, "      END")
		prog, ms := analyzeLines(t, "E.FOR", lines...)

		if len(ms) != 0 {
			t.Errorf("%s: %v", text, ms)

			continue
		}

		c, ok := prog.Units[0].Body[0].(*Assign).Value.(*Const)
		if !ok {
			t.Errorf("%s: not a constant", text)

			continue
		}

		if got := c.Bits(); got != want {
			t.Errorf("%s: ^X%08X, want ^X%08X", text, got, want)
		}
	}
}

// TestParameterValues checks constant expressions in every type through
// the value a PARAMETER statement gives its constant P: each case is P's
// declaration (or none, for its implicit type, or OLD for appendix A.4's
// form, P taking its value's type), its value's text, and the value
// dumped.
func TestParameterValues(t *testing.T) {
	cases := []struct {
		decl, value, want string
	}{
		// INTEGER, and conversions to it.
		{"INTEGER P", "2 + 3 * 4", "14"},
		{"INTEGER P", "-7 / 2", "-3"},
		{"INTEGER P", "2 ** 10", "1024"},
		{"INTEGER P", "(-2) ** 3", "-8"},
		{"INTEGER P", "2 ** (-1)", "0"},
		{"INTEGER P", "(-1) ** (-3)", "-1"},
		{"INTEGER P", "7 ** 0", "1"},
		{"INTEGER P", "1.23", "1"}, // section 4.11's MU
		{"INTEGER P", "-2.9", "-2"},
		{"INTEGER P", "(3.5, 1.0)", "3"},
		{"INTEGER P", "'17'O", "15"},
		{"INTEGER P", "'FFFFFFFF'X", "-1"},
		{"INTEGER P", "'1FFFFFFFF'X", ""}, // TYPELESSCUT
		{"INTEGER*2 P", "'FFFF'X", "-1"},
		{"INTEGER P", "2HAB", "538985025"},
		{"INTEGER P", "'AB'", "538985025"},
		{"INTEGER P", "1HC - 1HA", "2"},
		{"INTEGER P", "'10'X + 1", "17"},
		{"INTEGER*2 P", "2HABC", ""}, // HOLLCUT
		{"INTEGER*2 P", "200 * 300", ""}, // INTRANGE
		{"INTEGER P", "MAX(3, 7, 5)", "7"},
		{"INTEGER P", "MIN(3, -7, 5)", "-7"},
		{"INTEGER P", "ABS(-4)", "4"},
		{"INTEGER P", "MOD(-7, 3)", "-1"},
		{"INTEGER P", "DIM(7, 3) + DIM(3, 7)", "4"},
		{"INTEGER P", "ICHAR('A')", "65"},
		{"INTEGER P", "NINT(2.5) + NINT(-2.5)", "0"},
		{"INTEGER P", "NINT(2.49)", "2"},
		{"INTEGER P", "IAND(12, 10)", "8"},
		{"INTEGER P", "IOR(12, 10)", "14"},
		{"INTEGER P", "IEOR(12, 10)", "6"},
		{"INTEGER P", "NOT(0)", "-1"},
		{"INTEGER P", "ISHFT(1, 4)", "16"},
		{"INTEGER P", "ISHFT(-1, -28)", "15"},
		{"INTEGER P", "ISHFT(1, 32)", "0"},
		{"INTEGER P", "6 .AND. 3", "2"},
		{"INTEGER P", "6 .XOR. 3", "5"},
		{"INTEGER P", "6 .EQV. 3", "-6"},

		// REAL, D_floating, H_floating.
		{"REAL P", "1.23", "1.23"},
		{"REAL P", "1 / 3.0", "0.33333334"},
		{"REAL P", "2.0 ** 3", "8.0"},
		{"REAL P", "2.0 ** (-2)", "0.25"},
		{"REAL P", "MAX(1.5, 2.5)", "2.5"},
		{"REAL P", "MOD(7.5, 2.0)", "1.5"},
		{"REAL P", "ABS((3.0, 4.0))", "5.0"},
		{"REAL P", "IMAG((3.0, 4.0))", "4.0"},
		{"REAL P", "AIMAG((3.0, 4.0))", "4.0"},
		{"REAL P", "3.14159265358979D0", "3.1415927"},
		{"REAL P", "'4080'X", "1.0"},   // F_floating's bits, read as a little-endian longword
		{"REAL*8 P", "1.23", "1.23D0"}, // section 4.11's MU, declared REAL*8
		{"REAL*8 P", "3.141592653589793238D0", "3.1415926535897932D0"},
		{"REAL*8 P", "1D0 + 0.3333333", "1.3333333D0"}, // section 2.3.1.2
		{"REAL*8 P", "1D0 / 3", "0.333333333333333336D0"},
		{"REAL*8 P", "DPROD(0.1, 10.0)", "1.0000000149011612D0"},
		{"REAL*16 P", "1Q0 / 3", "0.3333333333333333333333333333333333Q0"},
		{"REAL*16 P", "1Q4000", "1Q4000"},
		{"DOUBLE PRECISION P", "2D0 ** 100", "1.2676506002282294D30"},

		// The product of the squares' reciprocals, the order mthrtl's
		// TestOTSFromAProgram holds OTS$POWRJ and OTS$POWDJ to, whose F result
		// here is 1.0 / 243's but for its last bit: VMS 7.1's (testdata/mth77).
		{"REAL P", "3.0 ** (-5)", "0.0041152267"},
		{"DOUBLE PRECISION P", "7D0 ** (-3)", "0.0029154518950437318D0"},
		{"REAL P", "2.0 ** (-126)", "1.1754944E-38"},

		// COMPLEX.
		{"COMPLEX P", "(1.0, -2.5)", "(1.0, -2.5)"},
		{"COMPLEX P", "(1, 2) * (3, 4)", "(-5.0, 10.0)"},
		{"COMPLEX P", "(1, 2) / (3, 4)", "(0.44, 0.08)"},
		// A COMPLEX*8 product rounds each product before the sum, as its
		// in-line code does, and so does ** (OTS$POWCJ multiplies as the
		// OTS$ products do): with 1.0000001 (1+2^-23), the real part is
		// 2^-22, where rounding once would make it 2^-22+2^-45.
		{"COMPLEX P", "(1.0000001, 1.0) * (1.0000001, 1.0)", "(2.3841858E-07, 2.0000002)"},
		{"COMPLEX P", "(1.0000001, 1.0) ** 2", "(2.3841858E-07, 2.0000002)"},
		{"COMPLEX P", "(0.0, 1.0) ** 2", "(-1.0, 0.0)"},
		{"COMPLEX P", "(0.0, 1.0) ** (-1)", "(0.0, -1.0)"},
		{"COMPLEX P", "CONJG((1.0, 2.0))", "(1.0, -2.0)"},
		{"COMPLEX P", "CMPLX(1, 2)", "(1.0, 2.0)"},
		{"COMPLEX P", "CMPLX(3.5)", "(3.5, 0.0)"},
		{"COMPLEX P", "2.5", "(2.5, 0.0)"},
		{"COMPLEX*16 P", "(1D0, 0.1)", "(1.0D0, 0.1D0)"},
		{"OLD", "(1.0, 2D0)", "(1.0D0, 2.0D0)"},
		{"OLD", "(1.0, 2.0) * 1D0", "(1.0D0, 2.0D0)"},

		// LOGICAL.
		{"LOGICAL P", ".TRUE. .AND. .NOT. .FALSE.", ".TRUE."},
		{"LOGICAL P", "2 .GT. 1", ".TRUE."},
		{"LOGICAL P", "(1.0, 2.0) .NE. (1.0, 2.0)", ".FALSE."},
		{"LOGICAL P", "'ABC' .EQ. 'ABC  '", ".TRUE."},
		{"LOGICAL P", "'AB' .LT. 'B'", ".TRUE."},
		{"LOGICAL P", "LGT('B', 'AAA')", ".TRUE."},
		{"LOGICAL P", "LLE('A', 'A')", ".TRUE."},
		{"LOGICAL P", "LGE(' ', '')", ".TRUE."},
		{"LOGICAL P", ".TRUE. .EQV. .FALSE.", ".FALSE."},
		{"LOGICAL P", "-1", ".TRUE."},
		{"LOGICAL*1 P", "256", ".FALSE."},

		// CHARACTER.
		{"CHARACTER*(*) P", "'A STRING OF 25 CHARACTERS'", "'A STRING OF 25 CHARACTERS'"},
		{"CHARACTER*5 P", "'AB'", "'AB   '"},
		{"CHARACTER*2 P", "'ABCD'", "'AB'"},
		{"CHARACTER*(*) P", "'AB' // 'CD' // CHAR(69)", "'ABCDE'"},

		// Appendix A.4's form: the value's own type.
		{"OLD", "3.1415927", "3.1415927"},
		{"OLD", "3.141592653589793238D0", "3.1415926535897932D0"},
		{"OLD", ".TRUE.", ".TRUE."},
		{"OLD", "'A STRING OF 25 CHARACTERS'", "'A STRING OF 25 CHARACTERS'"},
		{"OLD", "'FF'X", "255"},
	}

	for _, c := range cases {
		lines := []string{"      PARAMETER (P = " + c.value + ")"}

		switch c.decl {
		case "OLD":
			lines = []string{"      PARAMETER P = " + c.value}
		case "":
		default:
			lines = append([]string{"      " + c.decl}, lines...)
		}

		prog, ms := analyzeLines(t, "T.FOR", append(lines, "      END")...)
		p := prog.Units[0].Lookup("P")

		got := ""
		if p.Value != nil {
			got = dumpConst(p.Value)
		}

		if c.want == "" {
			if len(ms) == 0 {
				t.Errorf("%s = %s: got %s, want an error", c.decl, c.value, got)
			}

			continue
		}

		if len(ms) != 0 {
			t.Errorf("%s = %s: %v", c.decl, c.value, ms)

			continue
		}

		if got != c.want {
			t.Errorf("%s = %s: got %s, want %s", c.decl, c.value, got, c.want)
		}
	}
}

// exprType is the type of the value assigned by the last statement before
// END in a unit of lines, under opts: the expression's own, Convert aside.
func exprType(t *testing.T, opts Options, lines ...string) string {
	t.Helper()

	var messages diag.List

	program := source.Read(source.Form{}, &source.File{Spec: "T.FOR", Lines: lines}, nil, &messages)
	file := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
	prog := Analyze(file, "T$MAIN", opts, &messages)

	if messages.Failed() {
		t.Fatalf("%v: %v", lines, messages.Messages())
	}

	body := prog.Units[0].Body
	e := body[len(body)-2].(*Assign).Value

	if c, ok := e.(*Convert); ok {
		e = c.X
	}

	return e.Type().String()
}

// TestOperationTypes checks each operation's type by section 2.3.1.2's ranks,
// 2.3.4's logical operators, and what the survey's answer 2 says of a small
// constant beside a word.
func TestOperationTypes(t *testing.T) {
	decls := []string{"      BYTE B", "      LOGICAL*2 L2", "      LOGICAL*4 L4", "      INTEGER*2 I2", "      INTEGER*4 I4", "      REAL R"}

	cases := []struct{ expr, want string }{
		{"I2 + I2", "INTEGER*2"},
		{"I2 + I4", "INTEGER"},
		{"I2 + 1", "INTEGER*2"},
		{"1 + I2", "INTEGER*2"},
		{"I2 + 32767", "INTEGER*2"},
		{"I2 + 32768", "INTEGER"},
		{"I2 + (-32768)", "INTEGER*2"},
		{"I4 + 1", "INTEGER"},
		{"I2 + R", "REAL"},
		{"B + B", "INTEGER*2"},
		{"L2 + L2", "INTEGER*2"},
		{"L4 + L4", "INTEGER"},
		{"L2 + L4", "INTEGER"},
		{"L4 + I2", "INTEGER*2"},
		{"B + 1", "INTEGER*2"},
		{"-B", "INTEGER*2"},
		{"-L4", "INTEGER"},
		{"B .AND. B", "LOGICAL*1"},
		{"B .OR. L2", "LOGICAL*2"},
		{"L2 .XOR. L4", "LOGICAL"},
		{"L4 .EQV. B", "LOGICAL"},
		{".NOT. B", "LOGICAL*1"},
		{"I2 .AND. I4", "INTEGER"},
		{"I2 .AND. 3", "INTEGER*2"},
		{"I2 .NEQV. L4", "INTEGER*2"},
		{"I4 .OR. B", "INTEGER"},
		{"I2 .EQ. I4", "LOGICAL"},
	}

	for _, c := range cases {
		lines := append(append([]string(nil), decls...), "      X = "+c.expr, "      END")
		if got := exprType(t, Options{}, lines...); got != c.want {
			t.Errorf("%s: %s, want %s", c.expr, got, c.want)
		}
	}
}

// TestPowerTypes checks the types powerTypes gives X ** Y, its base, and its
// exponent: those of the OTS$ routine computing it, by the survey's table.
func TestPowerTypes(t *testing.T) {
	decls := []string{"      INTEGER*2 I2", "      INTEGER*4 I4", "      LOGICAL*4 L4", "      REAL R", "      REAL*8 D",
		"      REAL*16 Q", "      COMPLEX C", "      COMPLEX*16 Z"}

	cases := []struct {
		expr                   string
		gfloating              bool
		result, base, exponent string
	}{
		{"I2 ** I2", false, "INTEGER*2", "INTEGER*2", "INTEGER*2"},
		{"I2 ** 2", false, "INTEGER*2", "INTEGER*2", "INTEGER*2"},
		{"I2 ** 40000", false, "INTEGER", "INTEGER", "INTEGER"},
		{"I2 ** I4", false, "INTEGER", "INTEGER", "INTEGER"},
		{"L4 ** 2", false, "INTEGER", "INTEGER", "INTEGER"},
		{"R ** I2", false, "REAL", "REAL", "INTEGER"},
		{"Q ** I4", false, "REAL*16", "REAL*16", "INTEGER"},
		{"C ** I2", false, "COMPLEX", "COMPLEX", "INTEGER"},
		{"I4 ** R", false, "REAL", "REAL", "REAL"},
		{"R ** D", false, "REAL*8", "REAL", "REAL*8"},
		{"D ** R", false, "REAL*8", "REAL*8", "REAL"},
		{"R ** D", true, "REAL*8", "REAL*8", "REAL*8"},
		{"R ** Q", false, "REAL*16", "REAL*16", "REAL*16"},
		{"C ** R", false, "COMPLEX", "COMPLEX", "COMPLEX"},
		{"C ** D", false, "COMPLEX*16", "COMPLEX*16", "COMPLEX*16"},
		{"D ** C", false, "COMPLEX*16", "COMPLEX*16", "COMPLEX*16"},
		{"Z ** C", false, "COMPLEX*16", "COMPLEX*16", "COMPLEX*16"},
	}

	for _, c := range cases {
		lines := append(append([]string(nil), decls...), "      X = "+c.expr, "      END")

		var messages diag.List

		program := source.Read(source.Form{}, &source.File{Spec: "T.FOR", Lines: lines}, nil, &messages)
		file := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
		prog := Analyze(file, "T$MAIN", Options{GFloating: c.gfloating}, &messages)

		if messages.Failed() {
			t.Fatalf("%s: %v", c.expr, messages.Messages())
		}

		body := prog.Units[0].Body
		e := body[len(body)-2].(*Assign).Value

		if v, ok := e.(*Convert); ok {
			e = v.X
		}

		b, ok := e.(*Binary)
		if !ok {
			t.Errorf("%s: a %T", c.expr, e)

			continue
		}

		if got := [3]string{b.T.String(), b.X.Type().String(), b.Y.Type().String()}; got != [3]string{c.result, c.base, c.exponent} {
			t.Errorf("%s (G %v): %v, want %v", c.expr, c.gfloating, got, [3]string{c.result, c.base, c.exponent})
		}
	}
}

// TestNoI4 checks what /NOI4 changes: the default lengths, implicit types,
// and constants that fit a word; and that OPTIONS overrides the command for
// its unit alone.
func TestNoI4(t *testing.T) {
	noi4 := Options{NoI4: true}

	if got := exprType(t, noi4, "      X = I", "      END"); got != "INTEGER*2" {
		t.Errorf("implicit integer: %s", got)
	}

	if got := exprType(t, noi4, "      INTEGER J", "      X = J", "      END"); got != "INTEGER*2" {
		t.Errorf("INTEGER: %s", got)
	}

	if got := exprType(t, noi4, "      LOGICAL L", "      M = L .AND. L", "      END"); got != "LOGICAL*2" {
		t.Errorf("LOGICAL: %s", got)
	}

	if got := exprType(t, noi4, "      PARAMETER (K = 5)", "      X = I + 40000", "      END"); got != "INTEGER" {
		t.Errorf("a constant past a word: %s", got)
	}

	if got := exprType(t, noi4, "      OPTIONS /I4", "      X = I", "      END"); got != "INTEGER" {
		t.Errorf("OPTIONS /I4 under /NOI4: %s", got)
	}

	if got := exprType(t, Options{}, "      OPTIONS /NOI4", "      X = I", "      END"); got != "INTEGER*2" {
		t.Errorf("OPTIONS /NOI4: %s", got)
	}
}

// analyzeOpts is analyzeLines with options.
func analyzeOpts(t *testing.T, opts Options, lines ...string) (*Program, []diag.Message) {
	t.Helper()

	var messages diag.List

	program := source.Read(source.Form{}, &source.File{Spec: "T.FOR", Lines: lines}, nil, &messages)
	file := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
	prog := Analyze(file, "T$MAIN", opts, &messages)

	return prog, messages.Messages()
}

// TestGFloating checks /G_FLOATING and OPTIONS's: a unit's REAL*8 is in
// G_floating, its constants rounded to G's 53 bits and checked against G's
// range, and the next unit's format is its own.
func TestGFloating(t *testing.T) {
	g := Options{GFloating: true}

	// 0.1 in D_floating and G_floating: D's 56 bits, G's 53, each rounded
	// (Table 2-1's formats).
	exact, _ := vaxfloat.Parse("0.1")
	tenthD, _ := vaxfloat.Round(vaxfloat.D, exact)
	tenthG, _ := vaxfloat.Round(vaxfloat.G, exact)

	value := func(opts Options, lines ...string) vaxfloat.Value {
		t.Helper()

		prog, messages := analyzeOpts(t, opts, lines...)
		if len(messages) > 0 {
			t.Fatalf("%v: %v", lines, messages)
		}

		u := prog.Units[0]

		return u.Body[len(u.Body)-2].(*Assign).Value.(*Const).Real
	}

	cases := []struct {
		name  string
		opts  Options
		lines []string
		want  vaxfloat.Value
	}{
		{"D_floating", Options{}, nil, tenthD},
		{"/G_FLOATING", g, nil, tenthG},
		{"OPTIONS /G_FLOATING", Options{}, []string{"      OPTIONS /G_FLOATING"}, tenthG},
		{"OPTIONS /NOG_FLOATING", g, []string{"      OPTIONS /NOG_FLOATING"}, tenthD},
	}

	for _, c := range cases {
		lines := append(c.lines, "      DOUBLE PRECISION D", "      D = 0.1D0", "      END")
		if got := value(c.opts, lines...); got.Cmp(c.want) != 0 {
			t.Errorf("%s: 0.1D0 is %s, want %s", c.name, got, c.want)
		}
	}

	// G's range is wider than D's.
	if _, messages := analyzeOpts(t, Options{}, "      DOUBLE PRECISION D", "      D = 1D300", "      END"); len(messages) != 1 || messages[0].Ident != "REALRANGE" {
		t.Errorf("1D300 in D_floating: %v", messages)
	}

	if _, messages := analyzeOpts(t, g, "      DOUBLE PRECISION D", "      D = 1D300", "      END"); len(messages) != 0 {
		t.Errorf("1D300 in G_floating: %v", messages)
	}

	// Each unit has its own format: OPTIONS lasts to its unit's end.
	prog, messages := analyzeOpts(t, Options{}, "      OPTIONS /G_FLOATING", "      SUBROUTINE A", "      END",
		"      SUBROUTINE B", "      END")
	if len(messages) > 0 || !prog.Units[0].GFloating || prog.Units[1].GFloating {
		t.Errorf("OPTIONS for one unit: %v, %t %t", messages, prog.Units[0].GFloating, prog.Units[1].GFloating)
	}
}

// analyzeAligned is analyzeLines with the /ALIGN setting given, returning a
// message's identifiers too.
func analyzeAligned(t *testing.T, al Alignment, lines ...string) (*Program, []diag.Message) {
	t.Helper()

	var messages diag.List

	program := source.Read(source.Form{}, &source.File{Spec: "T.FOR", Lines: lines}, nil, &messages)
	file := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
	prog := Analyze(file, "T$MAIN", Options{Align: al}, &messages)

	return prog, messages.Messages()
}

// TestAlignValues checks the grammar /ALIGN shares with CDEC$ OPTIONS (the HP
// manual's 14.14).
func TestAlignValues(t *testing.T) {
	both := func(r AlignRule) Alignment { return Alignment{Records: r, Commons: r, RecordsGiven: true} }

	cases := []struct {
		values []string
		want   Alignment
		bad    bool
	}{
		{values: nil, want: both(Natural)},
		{values: []string{"ALL"}, want: both(Natural)},
		{values: []string{"NONE"}, want: both(Packed)},
		{values: []string{"NATURAL"}, want: both(Natural)},
		{values: []string{"PACKED"}, want: both(Packed)},
		{values: []string{"RECORDS=NATURAL"}, want: Alignment{Records: Natural, RecordsGiven: true}},
		{values: []string{"STRUCTURES=NATURAL"}, want: Alignment{Records: Natural, RecordsGiven: true}},
		{values: []string{"RECO=NATU"}, want: Alignment{Records: Natural, RecordsGiven: true}},
		{values: []string{"COMMONS=STANDARD"}, want: Alignment{Commons: Standard}},
		{values: []string{"C=S"}, want: Alignment{Commons: Standard}},
		{values: []string{"RECORDS=NATURAL", "COMMONS=NATURAL"}, want: both(Natural)},
		{values: []string{"RECORDS=NATURAL", "RECORDS=PACKED"}, want: Alignment{RecordsGiven: true}},
		{values: []string{"STANDARD"}, bad: true},
		{values: []string{"RECORDS=STANDARD"}, bad: true},
		{values: []string{"STRUCTURES=STANDARD"}, bad: true},
		{values: []string{"N"}, bad: true}, // NATURAL or NONE
		{values: []string{"BOGUS"}, bad: true},
		{values: []string{"BOGUS=NATURAL"}, bad: true},
		{values: []string{"RECORDS=BOGUS"}, bad: true},
		{values: []string{"RECORDS="}, bad: true},
		{values: []string{"=NATURAL"}, bad: true},
	}

	for _, c := range cases {
		got, err := Alignment{}.WithAlign(c.values)

		switch {
		case c.bad && err == nil:
			t.Errorf("%q: no error", c.values)
		case !c.bad && err != nil:
			t.Errorf("%q: %v", c.values, err)
		case !c.bad && got != c.want:
			t.Errorf("%q = %+v, want %+v", c.values, got, c.want)
		}
	}
}

// TestAlignOption checks that the command's setting is where a unit starts, each
// unit alike, and that a group changes it.
func TestAlignOption(t *testing.T) {
	lines := []string{
		"      STRUCTURE /S/", "      BYTE F", "      INTEGER N", "      END STRUCTURE",
		"CDEC$ OPTIONS /NOALIGN",
		"      STRUCTURE /P/", "      BYTE F", "      INTEGER N", "      END STRUCTURE",
		"CDEC$ END OPTIONS",
		"      END",
		"      SUBROUTINE A",
		"      STRUCTURE /S/", "      BYTE F", "      INTEGER N", "      END STRUCTURE",
		"      END",
	}

	prog, ms := analyzeAligned(t, Alignment{Records: Natural}, lines...)
	if len(ms) != 0 {
		t.Fatalf("messages: %v", ms)
	}

	for _, c := range []struct {
		unit, structure, size int
	}{{0, 0, 8}, {0, 1, 5}, {1, 0, 8}} {
		if got := prog.Units[c.unit].Structures[c.structure].Size; got != c.size {
			t.Errorf("unit %d structure %d is %d bytes, want %d", c.unit, c.structure, got, c.size)
		}
	}
}

// TestAlignDepth checks the limit of 100 nested groups.
func TestAlignDepth(t *testing.T) {
	nested := func(n int) []string {
		var lines []string

		for range n {
			lines = append(lines, "CDEC$ OPTIONS /ALIGN")
		}

		for range n {
			lines = append(lines, "CDEC$ END OPTIONS")
		}

		return append(lines, "      END")
	}

	if _, ms := analyzeAligned(t, Alignment{}, nested(100)...); len(ms) != 0 {
		t.Errorf("100 levels: %v", ms)
	}

	if _, ms := analyzeAligned(t, Alignment{}, nested(101)...); len(ms) != 1 || ms[0].Ident != "OPTIONSDEPTH" {
		t.Errorf("101 levels: %v", ms)
	}
}

// TestAlignAutomatic checks that a natural record goes on its boundary in $LOCAL
// and on no more than a longword in the frame, FP's only promise.
func TestAlignAutomatic(t *testing.T) {
	prog, ms := analyzeAligned(t, Alignment{Records: Natural},
		"      STRUCTURE /S/", "      COMPLEX C", "      END STRUCTURE",
		"      RECORD /S/ S, A", "      BYTE B", "      AUTOMATIC A", "      B = 1", "      END")
	if len(ms) != 0 {
		t.Fatalf("messages: %v", ms)
	}

	u := prog.Units[0]

	if got := u.Lookup("S").Offset; got != 0 {
		t.Errorf("S at %d, want 0", got)
	}

	if u.LocalAlign != 4 {
		t.Errorf("LocalAlign = %d, want 4", u.LocalAlign)
	}

	if got := u.Lookup("A").Offset % 4; got != 0 {
		t.Errorf("A at %d, not on a longword", u.Lookup("A").Offset)
	}

	if u.FrameSize != 16 {
		t.Errorf("FrameSize = %d, want 16", u.FrameSize)
	}
}

// TestCommonAlignments checks each block's program section's alignment, the most
// any unit's layout needs, whatever the first unit's said.
func TestCommonAlignments(t *testing.T) {
	prog, ms := analyzeAligned(t, Alignment{},
		"      COMMON /A/ B, X",
		"      BYTE B",
		"      END",
		"      SUBROUTINE S",
		"CDEC$ OPTIONS /ALIGN",
		"      COMMON /A/ D, E /C/ Z",
		"      REAL*8 D, E",
		"      COMPLEX Z",
		"CDEC$ END OPTIONS",
		"      END")
	if len(ms) != 0 {
		t.Fatalf("messages: %v", ms)
	}

	for _, u := range prog.Units {
		for _, b := range u.Commons {
			want := 3
			if b.Name == "C" {
				want = 4
			}

			if b.Attrs.Align != want {
				t.Errorf("unit %s block %s: ALIGN=%d, want %d", u.Name, b, b.Attrs.Align, want)
			}
		}
	}
}
