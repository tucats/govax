package sysdef

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/pli"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vmsdef"
)

// moduleOpener gives a compilation this package's modules, as the PLI
// command does when no library has them.
type moduleOpener struct{}

func (moduleOpener) OpenInclude(name string, _ *source.File) (*source.File, error) {
	return nil, errors.New("no file " + name)
}

func (moduleOpener) OpenModule(module string, _ *source.File) (*source.File, error) {
	lines, ok := Module(module)
	if !ok {
		return nil, fmt.Errorf("%w: %s", source.ErrNoModule, module)
	}

	return &source.File{Spec: module, Lines: lines}, nil
}

// compileWith compiles a program's lines with the modules at hand.
func compileWith(lines ...string) pli.Result {
	return pli.Compile(pli.Options{Opener: moduleOpener{}, Compiled: time.Unix(0, 0).UTC()},
		[]pli.File{{Spec: "T.PLI", Name: "T", Lines: lines}})
}

// messages is a result's first few messages, for a failure's report.
func messages(r pli.Result) string {
	var text []string
	for _, m := range r.Messages[:min(4, len(r.Messages))] {
		text = append(text, fmt.Sprint(m))
	}

	return strings.Join(text, "\n")
}

// TestEveryModuleCompiles compiles a program that includes each module:
// every line is PL/I the compiler takes without a message.
func TestEveryModuleCompiles(t *testing.T) {
	t.Parallel()

	for _, name := range Names() {
		r := compileWith("T: PROCEDURE OPTIONS(MAIN);", "%INCLUDE "+name+";", "END T;")
		if r.Errors != 0 || r.Warnings != 0 {
			t.Errorf("%s:\n%s", name, messages(r))
		}
	}
}

// TestAllModulesTogether compiles one procedure including them all, so no
// name is in two of them.
func TestAllModulesTogether(t *testing.T) {
	t.Parallel()

	lines := []string{"T: PROCEDURE OPTIONS(MAIN);"}
	for _, name := range Names() {
		lines = append(lines, "%INCLUDE "+name+";")
	}

	r := compileWith(append(lines, "END T;")...)
	if r.Errors != 0 || r.Warnings != 0 {
		t.Errorf("%s", messages(r))
	}
}

// TestPlannedModules checks the modules the phase's plan names, with the
// number of %REPLACEs each has, which are FORTRAN's PARAMETERs for the
// same module (less $CHFDEF's member names), and $PLIDEF's.
func TestPlannedModules(t *testing.T) {
	t.Parallel()

	counts := map[string]int{
		"$SSDEF": 731, "$IODEF": 547, "$JPIDEF": 222, "$SYIDEF": 447, "$DVIDEF": 187, "$RMSDEF": 268,
		"$LIBDEF": 117, "$DSCDEF": 138, "$STSDEF": 32, "$LNMDEF": 40, "$PSLDEF": 39, "$PRVDEF": 43,
		"$PQLDEF": 16, "$SECDEF": 67, "$CHFDEF": 11, "$PLIDEF": 129,
	}

	for name, want := range counts {
		lines, ok := Module(name)
		if !ok {
			t.Errorf("no module %s", name)

			continue
		}

		got := 0

		for _, line := range lines {
			if strings.HasPrefix(line, "%REPLACE ") {
				got++
			}
		}

		if got != want {
			t.Errorf("%s has %d names, want %d", name, got, want)
		}
	}

	if _, ok := Module("PLI_FILE_DISPLAY"); !ok {
		t.Error("no PLI_FILE_DISPLAY")
	}

	// The CLI$ routines' declarations, written from the Utility Routines
	// manual.
	for _, name := range []string{"CLI$PRESENT", "CLI$GET_VALUE", "CLI$DCL_PARSE", "CLI$DISPATCH"} {
		if lines, ok := Module(name); !ok || !strings.Contains(strings.Join(lines, "\n"), "declare "+strings.ToLower(name)+" external entry") {
			t.Errorf("%s: %v", name, lines)
		}
	}
}

// TestValues checks a few names' statements: a value is vmsdef's, signed
// when bit 31 is set.
func TestValues(t *testing.T) {
	t.Parallel()

	for module, want := range map[string]string{
		"$SSDEF":  "%REPLACE SS$_NORMAL BY 1;",
		"$STSDEF": "%REPLACE STS$M_CONTROL BY -268435456;",
		"$JPIDEF": fmt.Sprintf("%%REPLACE JPI$_BUFIO BY %d;", vmsdef.Symbols["JPI$_BUFIO"]),
		"$PLIDEF": fmt.Sprintf("%%REPLACE PLI$_ENDFILE BY %d;", vmsdef.LibrarySymbols["PLI$_ENDFILE"]),
		// The CLI$ routines' statuses (docs/planning/PHASE-142 - DCL API
		// support.md, Decision 13).
		"$CLIMSGDEF": "%REPLACE CLI$_ABSENT BY 229872;",
	} {
		lines, _ := Module(module)
		if !slices.Contains(lines, want) {
			t.Errorf("%s has no %q", module, want)
		}
	}
}

// TestHandlerLayouts holds $CHFDEF's structures to vmsdef's offsets and
// sizes: each member a longword, in order, at its name's offset.
func TestHandlerLayouts(t *testing.T) {
	t.Parallel()

	lines, _ := Module("$CHFDEF")
	values := vmsdef.DefinitionValues()
	members := map[string][]string{}
	structure := ""

	for _, line := range lines {
		fields := strings.Fields(strings.TrimSuffix(strings.Split(line, "/*")[0], ","))

		switch {
		case len(fields) >= 3 && fields[0] == "DECLARE" && fields[1] == "1":
			structure = strings.TrimSuffix(fields[2], ",")
		case len(fields) >= 2 && fields[0] == "2" && structure != "":
			members[structure] = append(members[structure], fields[1])
		}
	}

	for structure, size := range map[string]string{"CHFDEF": "CHF$S_CHFDEF", "CHFDEF1": "CHF$S_CHFDEF1", "CHFDEF2": "CHF$S_CHFDEF2"} {
		list := members[structure]
		if int(values[size]) != 4*len(list) {
			t.Errorf("%s: %s is %d, with %d longwords", structure, size, values[size], len(list))
		}

		for i, member := range list {
			if offset, ok := values[member]; ok && int(offset) != 4*i {
				t.Errorf("%s: %s is at %d, the structure has it at %d", structure, member, offset, 4*i)
			}
		}
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "%REPLACE CHF$L_") {
			t.Errorf("a member's name is replaced: %s", line)
		}
	}
}

// TestLibrary reads the library Library makes: every module, with its text.
func TestLibrary(t *testing.T) {
	t.Parallel()

	data, err := Library(time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC), "1.3-1781")
	if err != nil {
		t.Fatal(err)
	}

	lib, err := lbr.Open(data)
	if err != nil {
		t.Fatal(err)
	}

	if lib.Type != lbr.TypeText {
		t.Fatalf("a %s library", lib.Type)
	}

	if want := "GOVAX Librarian V1.3-1781"; lib.Librarian != want {
		t.Errorf("librarian %q, want %q", lib.Librarian, want)
	}

	for _, name := range Names() {
		rfa, ok := lib.Lookup(name)
		if !ok {
			t.Errorf("no %s", name)

			continue
		}

		m, err := lib.Module(rfa)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		lines, _ := Module(name)
		if len(m.Records) != len(lines) {
			t.Errorf("%s: %d records, want %d", name, len(m.Records), len(lines))

			continue
		}

		for i, record := range m.Records {
			if string(record) != lines[i] {
				t.Errorf("%s, line %d: %q, want %q", name, i+1, record, lines[i])

				break
			}
		}
	}
}

// TestNamesInUse compiles a program using the modules as the manuals'
// examples do: a STATIC INITIAL from $JPIDEF (the User's Guide's 19-9),
// STS$SUCCESS tested after a status is assigned (16.2), a %REPLACEd status
// compared, and a handler reading the mechanism array through $CHFDEF.
func TestNamesInUse(t *testing.T) {
	t.Parallel()

	r := compileWith(
		"T: PROCEDURE OPTIONS(MAIN) RETURNS(FIXED BINARY(31));",
		"%INCLUDE $STSDEF;",
		"%INCLUDE $SSDEF;",
		"%INCLUDE $JPIDEF;",
		"%INCLUDE $CHFDEF;",
		"%INCLUDE $PLIDEF;",
		"DECLARE CODES(2) FIXED BINARY(15) STATIC INITIAL(JPI$_BUFIO, JPI$_CPUTIM);",
		"DECLARE NORMAL FIXED BINARY(31) STATIC INITIAL(SS$_NORMAL);",
		"STS$VALUE = NORMAL + CODES(1);",
		"IF ^STS$SUCCESS THEN RETURN(STS$VALUE);",
		"IF STS$VALUE = SS$_WASSET | STS$VALUE = PLI$_ENDFILE THEN RETURN(SS$_ABORT);",
		"RETURN(SS$_NORMAL);",
		"H: PROCEDURE(SIGNAL, MECHANISM) RETURNS(FIXED BINARY(31));",
		"DECLARE (SIGNAL, MECHANISM) FIXED BINARY(31);",
		"IF ADDR(SIGNAL)->CHFDEF1.CHF$L_SIG_NAME = SS$_INTDIV",
		"    THEN RETURN(ADDR(MECHANISM)->CHFDEF2.CHF$L_MCH_DEPTH);",
		"RETURN(SS$_RESIGNAL);",
		"END H;",
		"END T;")
	if r.Errors != 0 || r.Warnings != 0 || r.MACRO == nil {
		t.Fatalf("%s", messages(r))
	}

	bufio := fmt.Sprintf("\t.WORD\t%d", vmsdef.Symbols["JPI$_BUFIO"])
	if !slices.Contains(r.MACRO, bufio) {
		t.Errorf("no %q: CODES isn't initialized from $JPIDEF", bufio)
	}
}
