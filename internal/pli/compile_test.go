package pli

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// fixed is the compilation time the tests use, so the header is the same
// every run.
var fixed = time.Date(2026, 11, 29, 14, 5, 11, 200_000_000, time.UTC)

// assemble assembles a MACRO file the compiler wrote, with govax's own
// MACRO, and fails the test if MACRO says anything at all: every .MAR file
// the compiler writes must assemble without a message (Decision 3).
func assemble(t *testing.T, lines []string) {
	t.Helper()

	lib, err := asm.SystemMacros()
	if err != nil {
		t.Fatal(err)
	}

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(lib)

	if _, err := a.Assemble(strings.Join(lines, "\n") + "\n"); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		t.Fatalf("the MACRO file doesn't assemble: %v", err)
	}

	if w := a.Warnings(); len(w) > 0 {
		t.Errorf("MACRO warns: %v", errors.Join(w...))
	}

	if m := a.Messages(); len(m) > 0 {
		t.Errorf("MACRO says: %s", strings.Join(m, "\n"))
	}

	if _, err := a.Object(asm.ObjectOptions{}); err != nil {
		t.Errorf("no object module: %v", err)
	}
}

// TestCompileMetric checks the whole output for a small program: the
// header, $DSCDEF, the storage map, the constant data, the code with each
// line as a comment before it, and .END naming the main procedure.
func TestCompileMetric(t *testing.T) {
	t.Parallel()

	result := Compile(Options{
		Version:     "1.0-1",
		Compiled:    fixed,
		CommandLine: "PLI METRIC",
	}, []File{{
		Spec: "DUA1:[WORK]METRIC.PLI;1",
		Name: "METRIC",
		Lines: []string{
			"METRIC: PROCEDURE OPTIONS(MAIN);",
			"\tPUT SKIP LIST('Hello');",
			"END METRIC;",
		},
	}})

	want := []string{
		"\t.TITLE\tMETRIC",
		"\t.IDENT\t/01/",
		"; TBT$ PLI: a traceback's lines and routines are the PL/I program's below",
		";",
		"; Compiled by govax PL/I V1.0-1 on 29-NOV-2026 14:05:11.20",
		"; from DUA1:[WORK]METRIC.PLI;1",
		"; by the command PLI METRIC",
		";",
		"; Each line of the PL/I source appears once, as a comment, before the code of the",
		"; first statement on it, in the routine that code is in. Lines are numbered as the",
		"; listing numbers them, every line read counted; a line of a %INCLUDE file has the",
		"; depth it is included at before its number. A number and = mark more code of a",
		"; line shown before.",
		";",
		"\t$DSCDEF\t\t\t\t; descriptor codes, DSC$K_",
		"",
		"; Storage map for the variables declared outside every procedure",
		";   SYSPRINT  the file SYSPRINT's block: its control block's address, then its description  EXTERNAL, section SYSPRINT",
		"; SYSPRINT.$BASE",
		"",
		"\t.PSECT\tSYSPRINT,PIC,OVR,REL,GBL,NOSHR,NOEXE,RD,WRT,LONG",
		"; SYSPRINT, the file SYSPRINT's block: its control block's address, then its description, EXTERNAL, section SYSPRINT",
		"SYSPRINT.$BASE:",
		"\t.BLKB\t4",
		"\t.LONG\t0[2]",
		"\t.BYTE\t8",
		"\t.ASCII\t/SYSPRINT/",
		"\t.BLKB\t23",
		"",
		"; Storage map for METRIC, the main procedure: a frame of 100 bytes below FP",
		";   $ONTABLE  the ON-unit table: its cells, then their count  -4(FP)    METRIC.$ONTABLE",
		";   $T1       a GET or PUT statement's state                  -100(FP)  METRIC.$T1",
		";",
		"METRIC.$ONTABLE = -4\t\t\t; $ONTABLE, the ON-unit table: its cells, then their count",
		"METRIC.$T1 = -100\t\t\t; $T1, a GET or PUT statement's state",
		"",
		"\t.PSECT\t$PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG",
		"METRIC.$K2:\t\t\t\t; a descriptor",
		"\t.WORD\t5\t\t\t; length",
		"\t.BYTE\tDSC$K_DTYPE_T,DSC$K_CLASS_S",
		"\t.ADDRESS METRIC.$K1",
		"METRIC.$K1:\t\t\t\t; 'Hello'",
		"\t.ASCII\t/Hello/",
		"",
		"\t.PSECT\t$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG",
		";    1  METRIC: PROCEDURE OPTIONS(MAIN);",
		"\t.ENTRY\tMETRIC,^M<IV,DV>",
		"\tSUBL2\t#100,SP\t\t\t; the frame",
		"\tMOVAB\tG^PLIG$MAIN_HANDLER,(FP) ; the frame's condition handler",
		"\tCLRL\tMETRIC.$ONTABLE(FP)",
		";    2  \tPUT SKIP LIST('Hello');",
		"\tPUSHL\t#0",
		"\tPUSHL\t#0",
		"\tPUSHL\t#0",
		"\tPUSHL\t#0",
		"\tPUSHL\t#1",
		"\tPUSHAB\tSYSPRINT.$BASE",
		"\tPUSHL\t#19",
		"\tPUSHAB\tMETRIC.$T1(FP)",
		"\tCALLS\t#8,G^PLIG$IO_BEGIN",
		"\tPUSHAB\tMETRIC.$K2",
		"\tPUSHAB\tMETRIC.$T1(FP)",
		"\tCALLS\t#2,G^PLIG$IO_PUT",
		"\tPUSHAB\tMETRIC.$T1(FP)",
		"\tCALLS\t#1,G^PLIG$IO_END",
		";    3  END METRIC;",
		"\tCALLS\t#0,G^PLIG$FINISH\t; FINISH, at the main procedure's end",
		"\tMOVL\t#1,R0",
		"\tRET",
		"",
		"\t.END\tMETRIC",
	}

	if got := strings.Join(result.MACRO, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("MACRO file:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}

	if result.Module != "METRIC" || result.Errors != 0 || result.Warnings != 0 || len(result.Messages) != 0 {
		t.Errorf("result: module %s, %d errors, %d warnings, %d messages", result.Module, result.Errors, result.Warnings, len(result.Messages))
	}

	assemble(t, result.MACRO)
}

// TestCompileJoined checks a compilation of several files joined by +:
// one MACRO file, named for the first, each file's lines under a comment
// naming it, numbered on from the file before as the listing numbers them,
// and the libraries named in the header.
func TestCompileJoined(t *testing.T) {
	t.Parallel()

	result := Compile(Options{Version: "1.0-1", Compiled: fixed, Libraries: []string{"DUA1:[WORK]DEFS.TLB;1"}}, []File{
		{Spec: "a.pli", Name: "a", Lines: []string{"A: PROC OPTIONS(MAIN);"}},
		{Spec: "b.pli", Name: "b", Lines: []string{"END A;"}},
	})

	text := strings.Join(result.MACRO, "\n")

	for _, want := range []string{
		"\t.TITLE\tA\n",
		"; from a.pli\n; and b.pli\n; with the text library DUA1:[WORK]DEFS.TLB;1\n",
		"; File 1: a.pli\n;    1  A: PROC OPTIONS(MAIN);\n\t.ENTRY\tA,^M<IV,DV>\n",
		"\tMOVAB\tG^PLIG$MAIN_HANDLER,(FP) ; the frame's condition handler\n",
		"; File 2: b.pli\n;    2  END A;\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("MACRO file lacks %q:\n%s", want, text)
		}
	}

	assemble(t, result.MACRO)
}

// TestCompileAwkwardLines checks that lines MACRO couldn't read as they
// stand are laid out so it can: a line past 132 characters is continued,
// and control characters (a form feed, say, which PL/I sources use between
// pages) are shown as "?". The program is correct PL/I: the odd characters
// are in comments, where the lexer never sees them.
func TestCompileAwkwardLines(t *testing.T) {
	t.Parallel()

	long := "A: PROC OPTIONS(MAIN); /* " + strings.Repeat("X", 200) + " */"
	result := Compile(Options{Compiled: fixed}, []File{{
		Spec:  "awkward.pli",
		Name:  "awkward",
		Lines: []string{long, "/*\f*/", "DECLARE X FIXED; /*\x1b*/", "/*" + strings.Repeat("Y", 300) + "*/", "END A;"},
	}})

	if len(result.Messages) > 0 {
		t.Fatalf("messages: %v", result.Messages)
	}

	for _, line := range result.MACRO {
		if len(line) > macgen.MaxLine {
			t.Errorf("a line of %d characters: %q", len(line), line)
		}

		for _, c := range []byte(line) {
			if (c < ' ' && c != '\t') || c == 0x7F {
				t.Errorf("a control character in %q", line)
			}
		}
	}

	text := strings.Join(result.MACRO, "\n")
	if !strings.Contains(text, ";    2  /*?*/") || !strings.Contains(text, ";    3  DECLARE X FIXED; /*?*/") || !strings.Contains(text, ";    -  ") {
		t.Errorf("unexpected layout:\n%s", text)
	}

	// Every character of the long line is still there, across its pieces.
	var joined strings.Builder

	for _, line := range result.MACRO {
		if strings.HasPrefix(line, ";    1  ") || strings.HasPrefix(line, ";    -  ") && joined.Len() < len(long) {
			joined.WriteString(line[8:])
		}
	}

	if joined.String() != long {
		t.Errorf("the long line isn't all there:\n%q", joined.String())
	}

	assemble(t, result.MACRO)
}

// TestCompileModuleName checks the module name made from a file name.
func TestCompileModuleName(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"metric":                              "METRIC",
		"my-prog":                             "MY_PROG",
		"9lives":                              "P_9LIVES",
		"":                                    "PLI",
		"A$B_C":                               "A$B_C",
		strings.Repeat("ABCDEFGHIJ", 4) + "Z": "ABCDEFGHIJABCDEFGHIJABCDEFGHIJA",
	}

	for name, want := range cases {
		if got := ModuleName(name); got != want {
			t.Errorf("ModuleName(%q) = %q, want %q", name, got, want)
		}
	}
}

// includes is a source.Opener over files in memory, by the name a
// %INCLUDE gives, in capitals.
type includes map[string][]string

func (fs includes) OpenInclude(name string, _ *source.File) (*source.File, error) {
	lines, ok := fs[strings.ToUpper(name)]
	if !ok {
		return nil, errors.New("no such file")
	}

	return &source.File{Spec: strings.ToUpper(name) + ".PLI", Lines: lines}, nil
}

// OpenModule finds a module among the same names, as if they were a text
// library's too.
func (fs includes) OpenModule(module string, from *source.File) (*source.File, error) {
	if _, ok := fs[module]; !ok {
		return nil, source.ErrNoModule
	}

	return fs.OpenInclude(module, from)
}

// TestCompileInclude checks that a %INCLUDE file's lines are in the MACRO
// file after the line that includes them, marked with their depth and
// numbered as the listing numbers them, every line read counted, and that
// a file that can't be read stops the compilation with no MACRO file.
func TestCompileInclude(t *testing.T) {
	t.Parallel()

	opener := includes{
		"DEFS": {"DECLARE LIMIT FIXED;", "%INCLUDE 'MORE';"},
		"MORE": {"DECLARE MORE FIXED;"},
	}

	result := Compile(Options{Compiled: fixed, Opener: opener}, []File{{
		Spec:  "main.pli",
		Name:  "main",
		Lines: []string{"MAIN: PROC OPTIONS(MAIN);", "%INCLUDE 'DEFS';", "END MAIN;"},
	}})

	text := strings.Join(result.MACRO, "\n")
	want := ";    1  MAIN: PROC OPTIONS(MAIN);\n\t.ENTRY\tMAIN,^M<IV,DV>\n\tSUBL2\t#12,SP\t\t\t; the frame\n" +
		"\tMOVAB\tG^PLIG$MAIN_HANDLER,(FP) ; the frame's condition handler\n\tCLRL\tMAIN.$ONTABLE(FP)\n" +
		";    2  %INCLUDE 'DEFS';\n" +
		"; %INCLUDE file 1 deep: DEFS.PLI\n;1   3  DECLARE LIMIT FIXED;\n;1   4  %INCLUDE 'MORE';\n" +
		"; %INCLUDE file 2 deep: MORE.PLI\n;2   5  DECLARE MORE FIXED;\n" +
		"; Continuing main.pli\n;    6  END MAIN;\n\tCALLS\t#0,G^PLIG$FINISH\t; FINISH, at the main procedure's end\n\tMOVL\t#1,R0\n"

	if !strings.Contains(text, want) {
		t.Errorf("MACRO file lacks\n%s\nin\n%s", want, text)
	}

	assemble(t, result.MACRO)

	// An %INCLUDE in the middle of a statement: the statement still ends
	// at its own semicolon, so all its lines, the included file's among
	// them, come before its code, and then a mark that the code is the
	// line the statement starts on.
	opener["PLUS"] = []string{"+ 1"}
	result = Compile(Options{Compiled: fixed, Opener: opener}, []File{{
		Spec:  "main.pli",
		Name:  "main",
		Lines: []string{"MAIN: PROC OPTIONS(MAIN);", "DECLARE A FIXED;", "A = 1 %INCLUDE 'PLUS';", "  + 2;", "END MAIN;"},
	}})

	text = strings.Join(result.MACRO, "\n")
	want = ";    3  A = 1 %INCLUDE 'PLUS';\n; %INCLUDE file 1 deep: PLUS.PLI\n;1   4  + 1\n" +
		"; Continuing main.pli\n;    5    + 2;\n;    3=\n\tMOVL\t"

	if !strings.Contains(text, want) {
		t.Errorf("MACRO file lacks\n%s\nin\n%s", want, text)
	}

	result = Compile(Options{Compiled: fixed, Opener: opener}, []File{{
		Spec:  "main.pli",
		Name:  "main",
		Lines: []string{"%INCLUDE 'GONE';"},
	}})

	if result.MACRO != nil || result.Errors != 1 || len(result.Messages) != 2 || result.Messages[0].Ident != "INCLOPEN" {
		t.Errorf("a missing file: %d errors, messages %v", result.Errors, result.Messages)
	}
}

// TestCompileUserDiagnostics checks the user's own messages and /VARIANT
// through the whole compiler (PLI-MANUAL.md's chapter 4 example): an %ERROR writes
// no MACRO file, a %WARN still writes one, and the preprocessor's record of
// the source comes back with the result.
func TestCompileUserDiagnostics(t *testing.T) {
	t.Parallel()

	program := []string{
		"%IF VARIANT() = ''",
		"%THEN %ERROR 'compile with /VARIANT=TEST or /VARIANT=FIELD';",
		"%IF VARIANT() = 'FIELD' %THEN %WARN 'a field build';",
		"%TITLE 'Probe';",
		"PROBE: PROC OPTIONS(MAIN);",
		"END PROBE;",
	}

	compile := func(variant string) Result {
		return Compile(Options{Compiled: fixed, Variant: variant}, []File{{
			Spec: "DUA1:[WORK]PROBE.PLI;1", Name: "PROBE", Lines: program,
		}})
	}

	result := compile("")
	want := "%PLIG-E-USERDIAG, compile with /VARIANT=TEST or /VARIANT=FIELD\n" +
		"  at line 2 of DUA1:[WORK]PROBE.PLI;1\n" +
		"  %THEN %ERROR 'compile with /VARIANT=TEST or /VARIANT=FIELD';\n" +
		"        ^"

	if result.MACRO != nil || result.Errors != 1 || len(result.Messages) != 2 || result.Messages[0].String() != want {
		t.Errorf("no variant: %d errors, messages %v", result.Errors, result.Messages)
	}

	if result = compile("TEST"); result.MACRO == nil || len(result.Messages) != 0 {
		t.Errorf("/VARIANT=TEST: messages %v", result.Messages)
	}

	if controls := result.Preprocessed.Controls; len(controls) != 1 || controls[0].Text != "Probe" {
		t.Errorf("/VARIANT=TEST: controls %v", controls)
	}

	if marks := result.Preprocessed.Marks; len(marks) != len(program) {
		t.Errorf("/VARIANT=TEST: marks %v", marks)
	}

	result = compile("FIELD")
	if result.MACRO == nil || result.Warnings != 1 || result.Messages[0].String() !=
		"%PLIG-W-USERDIAG, a field build\n  at line 3 of DUA1:[WORK]PROBE.PLI;1\n"+
			"  %IF VARIANT() = 'FIELD' %THEN %WARN 'a field build';\n"+
			"                                ^" {
		t.Errorf("/VARIANT=FIELD: messages %v", result.Messages)
	}

	assemble(t, result.MACRO)
}

// TestCompileSyntaxError checks that the lexer and parser run: a statement
// that doesn't parse is reported, with the summary, and no MACRO file is
// written.
func TestCompileSyntaxError(t *testing.T) {
	t.Parallel()

	result := Compile(Options{Compiled: fixed}, []File{{
		Spec:  "bad.pli",
		Name:  "bad",
		Lines: []string{"BAD: PROC OPTIONS(MAIN);", "  X = ;", "END BAD;"},
	}})

	if result.MACRO != nil || result.Errors != 1 || len(result.Messages) != 2 ||
		result.Messages[0].Ident != "EXPECTED" || result.Messages[1].Ident != "SUMMARY" {
		t.Errorf("a syntax error: %d errors, messages %v", result.Errors, result.Messages)
	}
}

// TestCompilerBug gives lowering a program sema could never have made, ^
// of a FIXED BINARY value as a PUT LIST item, and expects COMPILERBUG, a
// fatal message, rather than a panic out of the compiler or a routine with
// wrong code.
func TestCompilerBug(t *testing.T) {
	t.Parallel()

	one := &sema.Const{T: sema.Binary(31), Value: big.NewInt(1)}
	prog := &sema.Program{Procedures: []*sema.Block{{
		Name: "BAD",
		Main: true,
		Body: []sema.Stmt{&sema.Stream{Mode: sema.ListMode, Items: []sema.Expr{&sema.Unary{Op: sema.Not, Operand: one, T: sema.Binary(31)}}}},
	}}}

	var messages diag.List

	if lowered := lowerProgram(prog, Options{}, &messages, nil); lowered != nil {
		t.Errorf("lowerProgram returned a program: %v", lowered)
	}

	got := messages.Messages()
	if len(got) != 1 || got[0].Ident != "COMPILERBUG" || got[0].Severity != diag.Fatal {
		t.Errorf("messages = %v, want one fatal COMPILERBUG", got)
	}
}

// TestCompileOptimize: /OPTIMIZE names its passes in the header, and the
// file it writes assembles; without it, the header says nothing of them.
func TestCompileOptimize(t *testing.T) {
	t.Parallel()

	lines := []string{
		"SUMS: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, S) FIXED BINARY(31);",
		"    S = 0;",
		"    DO I = 1 TO 10; S = S + I; END;",
		"    PUT SKIP LIST(S);",
		"END SUMS;",
	}

	for _, optimize := range []bool{false, true} {
		result := Compile(Options{Version: "1.0-1", Compiled: fixed, Optimize: optimize}, []File{{Spec: "sums.pli", Name: "sums", Lines: lines}})
		if result.Errors > 0 {
			t.Fatalf("Optimize %v: %v", optimize, result.Messages)
		}

		text := strings.Join(result.MACRO, "\n")
		if got := strings.Contains(text, "; Optimized by /OPTIMIZE's passes:"); got != optimize {
			t.Errorf("Optimize %v: the header names the passes: %v", optimize, got)
		}

		assemble(t, result.MACRO)
	}
}
