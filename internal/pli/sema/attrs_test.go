package sema

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/prep"
)

// TestAttributeSets merges declarations' words into sets and compares
// each name's set as written (Symbol.Declared), as Attributes.String
// writes it, and the messages reported (NOTIMPL, which only says the subset
// lacks a word, and DEFAULTED, completion's, are left out). The sets are what was written, in one order
// and spelling, with no default applied (PHASE-121's A.5); completion and
// its conflicts are testdata/complete.pli's.
func TestAttributeSets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		decl     string
		sets     []string // "NAME: set"
		messages []string // "IDENT text"
	}{
		// Arithmetic words in any order, abbreviated, precision on any.
		{"A BIN FIXED(15), B DEC(7,2) FIXED, C FLOAT, D BINARY(31)",
			[]string{"A: FIXED BINARY(15)", "B: FIXED DECIMAL(7,2)", "C: FLOAT", "D: BINARY(31)"}, nil},
		// Strings, locators, and the rest of the data types.
		{"S CHAR(10) VAR, T CHARACTER, U BIT(3) ALIGNED, V PIC '99V9', P PTR, O OFFSET(AR), AR AREA(1000), L LABEL, F FILE",
			[]string{"S: CHARACTER(10) VARYING", "T: CHARACTER", "U: BIT(3) ALIGNED", "V: PICTURE '99V9'",
				"P: POINTER", "O: OFFSET(AR)", "AR: AREA(1000)", "L: LABEL", "F: FILE"}, nil},
		// Storage classes and scopes, by every spelling.
		{"A AUTO, B STATIC EXT, C BASED(P), D CTL, E DEF(C) POS(3), F INT, G GLOBALDEF(MYDATA), H GLOBALREF VALUE READONLY, P PTR",
			[]string{"A: AUTOMATIC", "B: STATIC EXTERNAL", "C: BASED(P)", "D: CONTROLLED",
				"E: DEFINED(C) POSITION(3)", "F: INTERNAL", "G: GLOBALDEF(MYDATA)", "H: GLOBALREF READONLY VALUE", "P: POINTER"}, nil},
		{"A BASED, B DEFINED C, C FIXED",
			[]string{"A: BASED", "B: DEFINED(C)", "C: FIXED"}, nil},
		// A file's description, in any order.
		{"F FILE RECORD KEYED UPDATE SEQ ENV(INDEXED), G PRINT STREAM OUTPUT FILE, H DIRECT RECORD FILE",
			[]string{"F: FILE UPDATE RECORD SEQUENTIAL KEYED ENVIRONMENT(INDEXED)",
				"G: FILE OUTPUT STREAM PRINT", "H: FILE RECORD DIRECT"}, nil},
		// Entries: descriptors are sets of their own.
		{"E ENTRY(FIXED BIN(15), (*) CHAR(*), 1, 2 FLOAT) RETURNS(CHAR(10) VAR) OPTIONS(VARIABLE), N ENTRY, M ENTRY() EXT VARIABLE",
			[]string{"E: ENTRY(FIXED BINARY(15), (*) CHARACTER(*), 1, 2 FLOAT) RETURNS(CHARACTER(10) VARYING) OPTIONS(VARIABLE)",
				"N: ENTRY", "M: ENTRY() EXTERNAL VARIABLE"}, nil},
		// Arrays, INITIAL, LIKE, BUILTIN, UNION, ANY.
		{"A(10) FIXED INIT((10) 0), B(0:3, 5) CHAR(2) INITIAL('A', *), C LIKE S, DATE BUILTIN, E UNION",
			[]string{"A: (10) FIXED INITIAL((10) 0)", "B: (0:3, 5) CHARACTER(2) INITIAL('A', *)",
				"C: LIKE S", "DATE: BUILTIN", "E: UNION"},
			[]string{"LIKELEVEL C is given LIKE, which needs a level number before the name (10.2.2.1)",
				"UNIONSCALAR E is given UNION, but only a structure with members can be a union (10.2.2.3)"}},
		// Factored lists: the inner words first, then the outer (11.1.3),
		// and the bounds after a list given to each name in it.
		{"(A FIXED, B) BINARY, (C, (D, E) STATIC) CHAR(5), (F, G)(4) FIXED",
			[]string{"A: FIXED BINARY", "B: BINARY", "C: CHARACTER(5)", "D: CHARACTER(5) STATIC",
				"E: CHARACTER(5) STATIC", "F: (4) FIXED", "G: (4) FIXED"}, nil},
		// Repetitions and conflicts, reported at the second word.
		{"A FIXED FIXED, B FIXED FLOAT, C CHAR BIN, D BIT CHAR, E STATIC AUTO, F INT EXTERNAL, G CHAR CHARACTER",
			[]string{"A: FIXED (broken)", "B: FIXED (broken)", "C: CHARACTER (broken)", "D: BIT (broken)",
				"E: STATIC (broken)", "F: INTERNAL (broken)", "G: CHARACTER (broken)"},
			[]string{"ATTRTWICE A is given FIXED twice", "ATTRCONFLICT B can't be both FIXED and FLOAT",
				"ATTRCONFLICT C can't be both CHARACTER and BINARY", "ATTRCONFLICT D can't be both BIT and CHARACTER",
				"ATTRCONFLICT E can't be both STATIC and AUTOMATIC", "ATTRCONFLICT F can't be both INTERNAL and EXTERNAL",
				"ATTRTWICE G is given CHARACTER twice"}},
		{"A FIXED(15) BIN(31), (C(2), D)(5) FIXED, E FILE INPUT OUTPUT, F GLOBALDEF GLOBALREF",
			[]string{"A: FIXED BINARY(15) (broken)", "C: (2) FIXED (broken)",
				"D: (5) FIXED", "E: FILE INPUT (broken)", "F: GLOBALDEF (broken)"},
			[]string{"ATTRTWICE A is given a precision twice", "ATTRTWICE C is given a dimension twice",
				"ATTRCONFLICT E can't be both INPUT and OUTPUT", "ATTRCONFLICT F can't be both GLOBALDEF and GLOBALREF"}},
		{"E ENTRY(FIXED FIXED) RETURNS(CHAR BIT)",
			[]string{"E: ENTRY(FIXED (broken)) RETURNS(CHARACTER (broken))"},
			[]string{"ATTRTWICE a parameter descriptor is given FIXED twice",
				"ATTRCONFLICT the returns descriptor can't be both CHARACTER and BIT"}},
		// Words that aren't attributes, or are followed by what they
		// don't take.
		{"A FIXD, B POINTER(3), C RETURNS, D POSITION, E CHAR(1,2), F FIXED(1,2,3), G GLOBALDEF(1), H LIKE(S), I PICTURE",
			[]string{"A: (broken)", "B: (broken)", "C: (broken)", "D: (broken)", "E: (broken)", "F: (broken)",
				"G: (broken)", "H: (broken)", "I: (broken)"},
			[]string{"NOTATTR FIXD is no attribute of VAX-11 PL/I",
				"ATTRFORM the POINTER attribute takes nothing after it",
				"ATTRFORM the RETURNS attribute must be followed by one descriptor in parentheses",
				"ATTRFORM the POSITION attribute must be followed by one value in parentheses",
				"ATTRFORM the CHARACTER attribute takes at most one value, in parentheses",
				"ATTRFORM the FIXED attribute takes a precision, and perhaps a scale factor, in parentheses",
				"ATTRFORM the GLOBALDEF attribute takes at most the name of a program section, in parentheses",
				"ATTRFORM the LIKE attribute must be followed by the name of a structure",
				"ATTRFORM the PICTURE attribute must be followed by its picture, a string constant"}},
	}

	for _, tc := range tests {
		prog, messages := analyzeLines("T: PROC;", "DECLARE "+tc.decl+";", "END T;")

		var sets []string

		for _, sym := range prog.Procedures[0].Symbols {
			if sym.Declared != nil {
				sets = append(sets, sym.Name+": "+sym.Declared.String())
			}
		}

		if got, want := strings.Join(sets, "\n"), strings.Join(tc.sets, "\n"); got != want {
			t.Errorf("DECLARE %s:\nsets\n%s\nwant\n%s", tc.decl, got, want)
		}

		var reported []string

		for _, m := range messages {
			if m.Ident != "NOTIMPL" && m.Ident != "DEFAULTED" {
				reported = append(reported, m.Ident+" "+m.Text)
			}
		}

		if got, want := strings.Join(reported, "\n"), strings.Join(tc.messages, "\n"); got != want {
			t.Errorf("DECLARE %s:\nmessages\n%s\nwant\n%s", tc.decl, got, want)
		}
	}
}

// TestEveryAttributeWord holds the table to Table 7-3: every attribute the
// table names, by every spelling, is a word, and no other is.
func TestEveryAttributeWord(t *testing.T) {
	t.Parallel()

	table := []string{
		"ALIGNED", "ANY", "AREA", "AUTOMATIC", "AUTO", "BASED", "BINARY", "BIN", "BIT", "BUILTIN",
		"CHARACTER", "CHAR", "CONTROLLED", "CTL", "DECIMAL", "DEC", "DEFINED", "DEF", "DIRECT",
		"ENTRY", "ENVIRONMENT", "ENV", "EXTERNAL", "EXT", "FILE", "FIXED", "FLOAT", "GLOBALDEF",
		"GLOBALREF", "INITIAL", "INIT", "INPUT", "INTERNAL", "INT", "KEYED", "LABEL", "LIKE",
		"OFFSET", "OPTIONS", "OUTPUT", "PICTURE", "PIC", "POINTER", "PTR", "POSITION", "POS",
		"PRINT", "READONLY", "RECORD", "RETURNS", "SEQUENTIAL", "SEQ", "STATIC", "STREAM",
		"UNION", "UPDATE", "VALUE", "VARIABLE", "VARYING", "VAR",
	}

	for _, name := range table {
		if attributeWords[name] == nil {
			t.Errorf("%s is in Table 7-3 but not in attributeWords", name)
		}
	}

	// IBM's spellings of VAX-11 PL/I's defaults, a govax extension.
	ibm := []string{"UNALIGNED", "UNAL", "NONVARYING", "NONVAR", "CONDITION", "COND", "COMPLEX", "CPLX", "REAL"}

	for _, name := range ibm {
		if attributeWords[name] == nil {
			t.Errorf("%s, IBM's, is not in attributeWords", name)
		}
	}

	if len(attributeWords) != len(table)+len(ibm) {
		t.Errorf("attributeWords has %d spellings, Table 7-3 %d and IBM's %d", len(attributeWords), len(table), len(ibm))
	}
}

// TestReplaceKeywords holds %REPLACE's keywords (internal/pli/prep) to the
// attribute table: no attribute word, in any spelling, may be replaced.
func TestReplaceKeywords(t *testing.T) {
	t.Parallel()

	for name := range attributeWords {
		if !prep.Keyword(name) {
			t.Errorf("%%REPLACE would replace the attribute word %s", name)
		}
	}
}
