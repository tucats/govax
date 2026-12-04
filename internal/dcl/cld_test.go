package dcl

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The CLD reader (cld.go), held to the CDU manual's examples, the Utility
// Routines manual's Example 4-1, and what VMS 7.1's SET COMMAND said of
// the phase's probe files (testdata/cli142, its vax/cli142.log's E and C
// cases; docs/planning/PHASE-142 - DCL API support.md, B.7).

// probeCLD reads one of the probe's CLD files.
func probeCLD(t *testing.T, name string) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cli142", name))
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// mustCLD reads text, failing the test on CDU's refusal.
func mustCLD(t *testing.T, text string, opts CLDOptions) *CLDTable {
	t.Helper()

	table, err := ParseCLD(text, opts)
	if err != nil {
		t.Fatalf("ParseCLD: %v", err)
	}

	return table
}

// cduLines is CDU's refusal as SET COMMAND writes it, and its status.
func cduLines(t *testing.T, text string, opts CLDOptions) ([]string, uint32) {
	t.Helper()

	_, err := ParseCLD(text, opts)

	var ce *CLDError
	if !errors.As(err, &ce) {
		t.Fatalf("ParseCLD: %v, want a CLDError", err)
	}

	return strings.Split(ce.Error(), "\n"), ce.Status()
}

// TestCLDProbeMessages holds the reader to each refusal VMS 7.1's SET
// COMMAND gave the probe's fault files: the lines it wrote and $STATUS
// (less STS$M_INHIB_MSG).
func TestCLDProbeMessages(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file   string
		object bool
		lines  []string
		status uint32
	}{
		{"cli142e01.cld", false, []string{
			"       3      FROBNICATE",
			`%CDU-E-INVITEM, Invalid item "FROBNICATE" encountered.  Some text will be skipped`,
		}, 0x0011804A},
		{"cli142e02.cld", false, []string{
			"       1  DEF VERB XE02",
			`%CDU-E-INVITEM, Invalid item "DEF" encountered.  Some text will be skipped`,
		}, 0x0011804A},
		{"cli142e03.cld", false, []string{
			"       3      PARAMETER P9",
			"%CDU-E-INVPARM, Parameter identifiers must be in the form Pn",
		}, 0x001180AA},
		{"cli142e06.cld", false, []string{
			"%CDU-E-UNDEFTYPE, Line 3: Type NOSUCHTYPE is not defined",
		}, 0x0011816A},
		{"cli142e07.cld", false, []string{
			`       3      QUALIFIER V, VALUE(REQUIRED, DEFAULT="X")`,
			"%CDU-E-CONFDEFREQ, Only one DEFAULT or REQUIRED clause is allowed",
		}, 0x00118132},
		{"cli142e08.cld", false, []string{
			"%CDU-E-UNDEFSYNTAX, Line 3: Syntax NOSUCHSYNTAX is not defined",
		}, 0x00118162},
		{"cli142e09.cld", false, []string{
			`       2      IMAGE "CLI142$DIR:CLIQ`,
			"%CDU-E-MISSQUOTE, Quoted string not terminated before end-of-line",
		}, 0x0011803A},
		{"cli142e10.cld", false, []string{
			"       4  ",
			"%CDU-E-DUPDEF, Duplicate definition of XE10 encountered",
		}, 0x0011806A},
		{"cli142e11.cld", false, []string{
			"%CDU-E-INVROUT, Line 1: A ROUTINE clause is valid only when generating an object file",
		}, 0x00118192},
		{"cli142e17.cld", false, []string{
			"%CDU-E-INVREQPARM, Line 4: All required parameters must precede optional ones",
		}, 0x00118182},
		{"cli142e24.cld", false, []string{
			"       3      QUALIFIER V, VALUE(TYPE=$LOGICAL)",
			"%CDU-E-INVTYPE, Built-in type $LOGICAL is not defined",
		}, 0x00118152},
		{"cli142e25.cld", false, []string{
			"       3      QUALIFIER V, VALUE(TYPE=$SYMBOL)",
			"%CDU-E-INVTYPE, Built-in type $SYMBOL is not defined",
		}, 0x00118152},
		// C08: /OBJECT of a file whose verbs have IMAGE and no ROUTINE,
		// one message each, in the file's order.
		{"cli142a.cld", true, []string{
			"%CDU-E-ROUTREQ, Line 2: A ROUTINE clause is required when generating an object file",
			"%CDU-E-ROUTREQ, Line 32: A ROUTINE clause is required when generating an object file",
		}, 0x0011818A},
	}

	for _, c := range cases {
		lines, status := cduLines(t, probeCLD(t, c.file), CLDOptions{Object: c.object})
		if strings.Join(lines, "\n") != strings.Join(c.lines, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", c.file, lines, c.lines)
		}

		if status != c.status {
			t.Errorf("%s: status %08X, want %08X", c.file, status, c.status)
		}
	}
}

// TestCLDProbeFilesAccepted reads every probe file VMS 7.1's SET COMMAND
// took, for the process's table, and CLIP's table for an object.
func TestCLDProbeFilesAccepted(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"cli142a.cld", "cli142c.cld", "cli142k.cld", "cli142n.cld", "cli142r.cld",
		"cli142s.cld", "cli142u.cld", "cli142v.cld", "cli142w1.cld", "cli142w2.cld",
		"cli142x.cld", "cli142y.cld", "cli142z.cld",
		"cli142e04.cld", "cli142e05.cld", "cli142e12.cld", "cli142e13.cld", "cli142e14.cld",
		"cli142e15.cld", "cli142e16.cld", "cli142e18.cld", "cli142e19.cld", "cli142e20.cld",
		"cli142e21.cld", "cli142e22.cld", "cli142e23.cld", "cli142e26.cld", "cli142e27.cld",
		"cli142e28.cld", "cli142e29.cld",
	} {
		if _, err := ParseCLD(probeCLD(t, name), CLDOptions{}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	table := mustCLD(t, probeCLD(t, "cliptab.cld"), CLDOptions{Object: true})
	if table.Module != "CLIP_TABLE" || table.Ident != "CLI142-1" {
		t.Errorf("cliptab.cld: MODULE %q, IDENT %q", table.Module, table.Ident)
	}

	// CLIPTAB's ROUTINE clauses are refused for the process's table.
	if _, err := ParseCLD(probeCLD(t, "cliptab.cld"), CLDOptions{}); err == nil {
		t.Error("cliptab.cld for the process's table: accepted")
	}
}

// TestCLDModel checks what the reader makes of a definition's clauses.
func TestCLDModel(t *testing.T) {
	t.Parallel()

	g := mustCLD(t, probeCLD(t, "cli142a.cld"), CLDOptions{}).Grammar

	qa := g.entries["QA"]
	if qa == nil || !qa.IsVerb || qa.Image != "CLI142$DIR:CLIQ" {
		t.Fatalf("QA: %+v", qa)
	}

	p1 := qa.Parameters[0]
	if p1.Name != "P1" || p1.Label != "FIRST" || p1.Prompt != "First" || !p1.List || !p1.Joinable ||
		p1.Required || !p1.Optional || p1.Type != TypeAny {
		t.Errorf("QA's P1: %+v", p1)
	}

	quals := map[string]*Qualifier{}
	for _, q := range qa.Qualifiers {
		quals[q.Name] = q
	}

	checks := []struct {
		name string
		ok   bool
	}{
		{"GQ", quals["GQ"].Type == TypeSwitch && !quals["GQ"].NoNegate && quals["GQ"].Placement == PlaceGlobal},
		{"LQ", quals["LQ"].Placement == PlaceLocal},
		{"PQ", quals["PQ"].Placement == PlacePositional},
		{"DQ", quals["DQ"].PresentDefault},
		{"BQ", quals["BQ"].Batch && !quals["BQ"].PresentDefault},
		{"NN", quals["NN"].NoNegate},
		{"VQ", quals["VQ"].Type == TypeAny && quals["VQ"].ValueOptional},
		{"RQ", quals["RQ"].Type == TypeAny && !quals["RQ"].ValueOptional},
		{"DV", quals["DV"].Default != nil && quals["DV"].Default.Str == "DEFVAL" && !quals["DV"].PresentDefault},
		{"DDV", quals["DDV"].PresentDefault && quals["DDV"].Default.Str == "DEFVAL2"},
		{"LV", quals["LV"].List},
		{"KQ", quals["KQ"].Type == TypeKeyword && quals["KQ"].TypeName == "KTYPE" && quals["KQ"].List},
		{"LB", quals["LB"].Label == "LBLQ"},
		{"LP", quals["LP"].Placement == PlaceLocal && quals["LP"].Type == TypeAny},
	}

	for _, c := range checks {
		if !c.ok {
			t.Errorf("QA's /%s: %+v", c.name, quals[c.name])
		}
	}

	kt := g.types["KTYPE"]
	kws := map[string]*Keyword{}

	for _, k := range kt.Keywords {
		kws[k.Name] = k
	}

	if !kws["K1"].PresentDefault || !kws["K1"].NoNegate || kws["K2"].NoNegate ||
		kws["K3"].ValueType != TypeNumber || kws["K4"].ValueTypeName != "SUBK" || !kws["K4"].ValueList ||
		kws["K5"].Label != "K5LBL" || kws["K5"].ValueType != TypeAny {
		t.Errorf("KTYPE's keywords: %+v %+v %+v %+v %+v", kws["K1"], kws["K2"], kws["K3"], kws["K4"], kws["K5"])
	}

	// QB's synonym is a verb of its own name standing for QB; QB's P1 a
	// keyword parameter present by default. QN has no IMAGE: its image is
	// its name (SYS$SYSTEM:QN.EXE).
	if syn := g.entries["QBSYN"]; syn == nil || syn.aliasRef != g.entries["QB"] {
		t.Errorf("QBSYN: %+v", syn)
	}

	if p := g.entries["QB"].Parameters[0]; !p.PresentDefault || p.TypeName != "QBTYPE" || p.Label != "KW" {
		t.Errorf("QB's P1: %+v", p)
	}

	if img := g.entries["QN"].Image; img != "QN" {
		t.Errorf("QN's image %q, want QN", img)
	}

	// A syntax inherits (CLD's rules); its NO clauses are kept.
	s := mustCLD(t, probeCLD(t, "cli142s.cld"), CLDOptions{}).Grammar

	for name, want := range map[string]func(e *Entry) bool{
		"QS_IMAGE":    func(e *Entry) bool { return e.Inherit && !e.IsVerb && e.Image != "" },
		"QS_NOQUALS":  func(e *Entry) bool { return e.NoQualifiers },
		"QS_NOPARAMS": func(e *Entry) bool { return e.NoParameters },
		"QS_NODIS":    func(e *Entry) bool { return e.NoDisallows },
		"QS_QUALS":    func(e *Entry) bool { return e.Image == "" && len(e.Qualifiers) == 1 },
	} {
		if e := s.entries[name]; e == nil || !want(e) {
			t.Errorf("%s: %+v", name, e)
		}
	}

	if d := s.entries["QS"].Disallows; len(d) != 1 || !d[0].Conflict || d[0].Expr.Op != DisAnd {
		t.Errorf("QS's DISALLOW: %+v", d)
	}
}

// TestCLDLayout checks the free layout: clauses over several lines with no
// continuation, commas or blanks between them, blanks around "=", a
// VALUE's clauses over two lines, comments, quoted strings with "", and
// unquoted ones uppercased (the CDU manual, 1.4; Example 4-1's REPORT).
func TestCLDLayout(t *testing.T) {
	t.Parallel()

	text := `MODULE INCOME_SUBCOMMANDS   ! the Utility Routines manual's Example 4-1
DEFINE VERB ENTER
ROUTINE ENTER
DEFINE VERB FIX
ROUTINE FIX
QUALIFIER HOUSE_NUMBERS, VALUE (LIST)
DEFINE VERB REPORT
ROUTINE REPORT
QUALIFIER OUTPUT, VALUE (TYPE = $FILE,
                         DEFAULT = "INCOME.RPT")
                         DEFAULT
DEFINE VERB PORT  ROUTINE PORT_RTN,  PARAMETER P1 LABEL=PORT PROMPT="Enter ""one"" value",
    VALUE(REQUIRED)
`

	table := mustCLD(t, text, CLDOptions{Object: true})
	g := table.Grammar

	if table.Module != "INCOME_SUBCOMMANDS" || g.Name != "INCOME_SUBCOMMANDS" {
		t.Errorf("module %q, grammar %q", table.Module, g.Name)
	}

	if e := g.entries["ENTER"]; e == nil || e.Routine != "ENTER" || e.Image != "" {
		t.Errorf("ENTER: %+v", e)
	}

	if q := g.entries["FIX"].Qualifiers[0]; q.Name != "HOUSE_NUMBERS" || !q.List || !q.ValueOptional {
		t.Errorf("FIX's qualifier: %+v", q)
	}

	if q := g.entries["REPORT"].Qualifiers[0]; q.Type != TypeFile || q.Default.Str != "INCOME.RPT" || !q.PresentDefault {
		t.Errorf("REPORT's /OUTPUT: %+v", q)
	}

	port := g.entries["PORT"]
	if port == nil || port.Routine != "PORT_RTN" {
		t.Fatalf("PORT: %+v", port)
	}

	if p := port.Parameters[0]; p.Label != "PORT" || p.Prompt != `Enter "one" value` || !p.Required {
		t.Errorf("PORT's P1: %+v", p)
	}

	// An unquoted IMAGE is uppercased.
	if e := mustCLD(t, "DEFINE VERB PORT  IMAGE work:[x]port\n", CLDOptions{}).Grammar.entries["PORT"]; e.Image != "WORK:[X]PORT" {
		t.Errorf("PORT's image: %q", e.Image)
	}
}

// TestCLDManualExamples reads the CDU manual's examples, each a complete
// file, and parses a command or two by each.
func TestCLDManualExamples(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		// DEFINE SYNTAX, example 1 (CDU-27).
		"WRITER": `DEFINE VERB WRITER
        IMAGE "WORK:[JONES]WRITER"
        QUALIFIER LINE, SYNTAX=LINE
        QUALIFIER SCREEN, SYNTAX=SCREEN
DEFINE SYNTAX LINE
        IMAGE "WORK:[JONES]LINE"
        QUALIFIER NUM
DEFINE SYNTAX SCREEN
        IMAGE "WORK:[JONES]SCREEN"
        QUALIFIER AUDIT
`,
		// DEFINE SYNTAX, example 2 (CDU-28).
		"DISPLAY": `DEFINE VERB DISPLAY
        PARAMETER P1, LABEL=ITEM, VALUE(REQUIRED, TYPE=$FILE)
        QUALIFIER SAVE, SYNTAX=SAVE
DEFINE SYNTAX SAVE
        IMAGE "WORK:[NEWMAN]SAVE_DISPLAY"
        PARAMETER P1, LABEL=ITEM, VALUE(REQUIRED, TYPE=$FILE)
        PARAMETER P2, LABEL=NAME
`,
		// DEFINE TYPE, examples 1 and 3 (CDU-30, CDU-31).
		"ANIMALS": `DEFINE VERB DISPLAY
        PARAMETER P1, LABEL=OPTION, PROMPT="What"
                      VALUE(REQUIRED, TYPE=DISPLAY_OPTIONS)
DEFINE TYPE DISPLAY_OPTIONS
        KEYWORD ANIMALS, SYNTAX=DISPLAY_ANIMALS
        KEYWORD FLOWERS, SYNTAX=DISPLAY_FLOWERS
DEFINE SYNTAX DISPLAY_ANIMALS
        IMAGE "USER:[JOHNSON]ANIMALS"
        PARAMETER P1, LABEL=OPTION, VALUE(REQUIRED)
        QUALIFIER SMALL
        QUALIFIER LARGE
        QUALIFIER ALL, DEFAULT
DEFINE SYNTAX DISPLAY_FLOWERS
        IMAGE "USER:[JOHNSON]FLOWERS"
        PARAMETER P1, LABEL=OPTION, VALUE(REQUIRED)
        NOQUALIFIERS
DEFINE VERB RANDOM
        PARAMETER P1, VALUE(TYPE=THINGS), DEFAULT
DEFINE TYPE THINGS
        KEYWORD NUMBER, DEFAULT
        KEYWORD LETTER
`,
		// DEFINE VERB, examples 1 and 2 (CDU-36), and the first CDU
		// example's SAMPLE (CDU-47).
		"VERBS": `DEFINE VERB ERASE
        PARAMETER P1, VALUE(DEFAULT=DISK3:[JONES]STATS.DAT)
DEFINE VERB SCATTER
        IMAGE "WRKD$:[MORRISON]SCATTER"
        PARAMETER P1, LABEL=INFILE, PROMPT="Input file?", VALUE(REQUIRED)
        PARAMETER P2, LABEL=OUTFILE, PROMPT="Output file?", VALUE(REQUIRED)
        QUALIFIER SLOW, DEFAULT
        QUALIFIER FAST
        DISALLOW SLOW AND FAST
DEFINE VERB SAMPLE
        IMAGE "USERDISK:[MYDIR]SAMPLE"
        PARAMETER P1, LABEL=FILESPEC, VALUE(REQUIRED)
        QUALIFIER EDIT
`,
	}

	cases := []struct {
		file, line, active, image string
		err                       uint32
	}{
		{"WRITER", "WRITER/LINE/NUM", "LINE", "WORK:[JONES]LINE", 0},
		{"WRITER", "WRITER/SCREEN/AUDIT", "SCREEN", "WORK:[JONES]SCREEN", 0},
		{"WRITER", "WRITER", "WRITER", "WORK:[JONES]WRITER", 0},
		{"DISPLAY", "DISPLAY A.B/SAVE C", "SAVE", "WORK:[NEWMAN]SAVE_DISPLAY", 0},
		{"ANIMALS", "DISPLAY ANIMALS/SMALL", "DISPLAY_ANIMALS", "USER:[JOHNSON]ANIMALS", 0},
		{"ANIMALS", "DISPLAY FLOWERS", "DISPLAY_FLOWERS", "USER:[JOHNSON]FLOWERS", 0},
		{"ANIMALS", "DISPLAY FLOWERS/SMALL", "", "", vmserrors.CLI_NOQUAL},
		{"ANIMALS", "RANDOM", "RANDOM", "RANDOM", 0},
		{"VERBS", "ERASE", "ERASE", "ERASE", 0},
		{"VERBS", "SCATTER A B/FAST", "SCATTER", "WRKD$:[MORRISON]SCATTER", 0},
		{"VERBS", "SCATTER A B/SLOW/FAST", "", "", vmserrors.CLI_CONFLICT},
		{"VERBS", "SAMPLE MYFILE/EDIT", "SAMPLE", "USERDISK:[MYDIR]SAMPLE", 0},
		{"VERBS", "SAMPLE MYFILE INFILE", "", "", vmserrors.CLI_EXTRAPARAMETER},
		{"VERBS", "SAMPLE MYFILE/UPDATE", "", "", vmserrors.CLI_UNRECOGNIZED},
	}

	grammars := map[string]*Grammar{}
	for name, text := range files {
		grammars[name] = mustCLD(t, text, CLDOptions{}).Grammar
	}

	for _, c := range cases {
		r, err := grammars[c.file].Parse(c.line)

		if c.err != 0 {
			if !errors.Is(err, vmserrors.New(c.err)) {
				t.Errorf("%s: error %v, want %s", c.line, err, vmserrors.MessageNames[c.err])
			}

			continue
		}

		if err != nil {
			t.Errorf("%s: %v", c.line, err)

			continue
		}

		if r.Active != c.active || r.Image != c.image {
			t.Errorf("%s: active %s, image %s; want %s, %s", c.line, r.Active, r.Image, c.active, c.image)
		}
	}
}

// TestCLDFaults reads files with faults the probe didn't try, and checks
// each is refused with the message the reader gives it.
func TestCLDFaults(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, text string
		ident      string
	}{
		{"SYNONYM in a syntax", "DEFINE VERB A\nDEFINE SYNTAX S\n  SYNONYM X\n", "INVITEM"},
		{"a bad placement", "DEFINE VERB A\n  QUALIFIER Q, PLACEMENT=SIDEWAYS\n", "INVITEM"},
		{"CONCATENATE on a qualifier", "DEFINE VERB A\n  QUALIFIER Q, VALUE(CONCATENATE)\n", "INVITEM"},
		{"a long name", "DEFINE VERB A\n  QUALIFIER " + strings.Repeat("Q", 32) + "\n", "SYMTOOLONG"},
		{"P0", "DEFINE VERB A\n  PARAMETER P0\n", "INVPARM"},
		{"DEFAULT twice", "DEFINE VERB A\n  PARAMETER P1, VALUE(DEFAULT=X, DEFAULT=Y)\n", "CONFDEFREQ"},
		{"a keyword's undefined type", "DEFINE VERB A\n  QUALIFIER Q, VALUE(TYPE=T)\nDEFINE TYPE T\n  KEYWORD K, VALUE(TYPE=NOPE)\n", "UNDEFTYPE"},
		{"a keyword's undefined syntax", "DEFINE VERB A\n  QUALIFIER Q, VALUE(TYPE=T)\nDEFINE TYPE T\n  KEYWORD K, SYNTAX=NOPE\n", "UNDEFSYNTAX"},
		{"a SYNTAX= naming a verb", "DEFINE VERB A\n  QUALIFIER Q, SYNTAX=B\nDEFINE VERB B\n", "UNDEFSYNTAX"},
		{"a DISALLOW of nothing", "DEFINE VERB A\n  QUALIFIER Q\n  DISALLOW Q AND NOPE\n", "PATHUNRES"},
		{"IMAGE and ROUTINE", "DEFINE VERB A\n  IMAGE X\n  ROUTINE R\n", "CONFROUTIMG"},
		{"a bad DISALLOW", "DEFINE VERB A\n  QUALIFIER Q\n  DISALLOW ANY2(Q\n", "INVITEM"},
		{"a synonym twice", "DEFINE VERB A\n  SYNONYM B\nDEFINE VERB B\n", "DUPDEF"},
		{"a type twice", "DEFINE TYPE T\n  KEYWORD K\nDEFINE TYPE T\n  KEYWORD L\n", "DUPDEF"},
		{"a stray word", "MODULE M\nFROB\n", "INVITEM"},
	}

	for _, c := range cases {
		_, err := ParseCLD(c.text, CLDOptions{})

		var ce *CLDError
		if !errors.As(err, &ce) {
			t.Errorf("%s: %v, want CDU's %s", c.name, err, c.ident)

			continue
		}

		if ce.Messages[0].Ident != c.ident {
			t.Errorf("%s: %v, want %s", c.name, ce, c.ident)
		}
	}

	// Two faults in one file: both are reported, the reading going on
	// after the first.
	lines, _ := cduLines(t, "DEFINE VERB A\n  FROB\nDEFINE VERB B\n  PARAMETER P9\n", CLDOptions{})
	if len(lines) != 4 || !strings.Contains(lines[1], "INVITEM") || !strings.Contains(lines[3], "INVPARM") {
		t.Errorf("two faults: %q", lines)
	}

	// CDU's statuses are in vmsdef, its texts too, but F$MESSAGE knows
	// them not, as VMS's didn't.
	if _, ok := vmsdef.LookupMessage(vmsdef.CDUInvItem); ok {
		t.Error("F$MESSAGE knows CDU's INVITEM")
	}

	if name, ok := vmsdef.FacilityName(vmsdef.CDUFacility); !ok || name != "CDU" {
		t.Errorf("facility 17: %q", name)
	}
}

// probeGrammar is a probe file's grammar, for the process's table.
func probeGrammar(t *testing.T, name string) *Grammar {
	t.Helper()

	return mustCLD(t, probeCLD(t, name), CLDOptions{}).Grammar
}

// TestCLDProbeRefusals holds commands parsed by the probe's own tables to
// the refusals VMS 7.1's DCL gave them, status and segment (its log's
// cases, named in each).
func TestCLDProbeRefusals(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file, line string
		status     uint32
		segment    string
	}{
		{"cli142a.cld", "QA/LQ X", vmserrors.CLI_IVQLOC, "LQ"},      // A08
		{"cli142a.cld", "QA/NONN", vmserrors.CLI_NOTNEG, "NONN"},    // A13
		{"cli142a.cld", "QA/RQ", vmserrors.CLI_VALREQ, "RQ"},        // A18
		{"cli142a.cld", "QA/KQ=NOK1", vmserrors.CLI_NOTNEG, "NOK1"}, // A28
		{"cli142v.cld", "QT/NUM=ABC", vmserrors.CLI_NUMBER, "ABC"},  // T05
		{"cli142v.cld", "QT/NUM=1+2", vmserrors.CLI_PARMDEL, "+2"},  // T06
		{"cli142v.cld", "QT DUA0:[X.TXT", vmserrors.CLI_DIRECT, "DUA0:[X.TXT"},
		{"cli142s.cld", "QS/XN/A", vmserrors.CLI_NOQUAL, "A"},          // S05
		{"cli142s.cld", "QS/XI/A/B", vmserrors.CLI_CONFLICT, "A"},      // S12
		{"cli142s.cld", "QS/A/B", vmserrors.CLI_CONFLICT, "A"},         // S14
		{"cli142x.cld", "QDA/A/B", vmserrors.CLI_CONFLICT, "A"},        // D01
		{"cli142x.cld", "QDO/C/B", vmserrors.CLI_CONFLICT, "C"},        // D03
		{"cli142x.cld", "QDN/A", vmserrors.CLI_CONFLICT, "A"},          // D05
		{"cli142x.cld", "QDG/NOA", vmserrors.CLI_CONFLICT, "NOA"},      // D07
		{"cli142x.cld", "QDY/A/C", vmserrors.CLI_CONFLICT, "A"},        // D09
		{"cli142y.cld", "QDK/E=X/G", vmserrors.CLI_CONFLICT, "X"},      // D11
		{"cli142x.cld", "QDD/D/A", vmserrors.CLI_CONFLICT, "D"},        // D14
		{"cli142z.cld", "QDP/S/A", vmserrors.CLI_CONFLICT, "A"},        // D15
		{"cli142x.cld", "QDL X/LQ Y/GQ", vmserrors.CLI_CONFLICT, "LQ"}, // D16
	}

	grammars := map[string]*Grammar{}

	for _, c := range cases {
		g := grammars[c.file]
		if g == nil {
			g = probeGrammar(t, c.file)
			grammars[c.file] = g
		}

		_, err := g.Parse(c.line)
		wantStatus(t, err, c.status, c.line)

		var e vmserrors.VMSError
		if errors.As(err, &e) && e.Status == c.status && e.Segment != c.segment {
			t.Errorf("%s: segment %q, want %q", c.line, e.Segment, c.segment)
		}
	}

	// The DISALLOWs that are false (D02, D04, D06, D08, D10, D12, D13).
	for file, lines := range map[string][]string{
		"cli142x.cld": {"QDA/A", "QDO/C", "QDN/A/B", "QDG/A", "QDY/A", "QDD/A"},
		"cli142y.cld": {"QDK/E=Y/G", "QDK/F=X/G"},
	} {
		g := probeGrammar(t, file)

		for _, line := range lines {
			if _, err := g.Parse(line); err != nil {
				t.Errorf("%s: %v", line, err)
			}
		}
	}
}

// TestCLDProbeIgnoredQualifiers holds the syntax changes that drop the
// qualifiers before them to VMS 7.1's %DCL-I-IGNQUAL, the command going on
// (K04, S04, S06).
func TestCLDProbeIgnoredQualifiers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		file, line, segment, gone string
	}{
		{"cli142k.cld", "QK/ALL ALPHA", "ALPHA", "ALL"},
		{"cli142s.cld", "QS/A/XQ/C", "XQ", "A"},
		{"cli142s.cld", "QS/A/XN", "XN", "A"},
	}

	for _, c := range cases {
		r, err := probeGrammar(t, c.file).Parse(c.line)
		if err != nil {
			t.Errorf("%s: %v", c.line, err)

			continue
		}

		if r.Present(c.gone) || len(r.Info) != 1 {
			t.Errorf("%s: %s present %v, info %v", c.line, c.gone, r.Present(c.gone), r.Info)

			continue
		}

		wantStatus(t, r.Info[0], vmserrors.CLI_IGNQUAL, c.line)
		wantSegment(t, r.Info[0], c.segment)
	}

	// A syntax that keeps the verb's qualifiers drops none (S01).
	if r, err := probeGrammar(t, "cli142s.cld").Parse("QS/A/XI"); err != nil || !r.Present("A") || len(r.Info) != 0 {
		t.Errorf("QS/A/XI: %v", err)
	}
}

// TestCLDProbeValues checks the values VMS 7.1 gave of the probe's value
// types that the parse itself makes (T13, T23, T25, E29).
func TestCLDProbeValues(t *testing.T) {
	t.Parallel()

	g := probeGrammar(t, "cli142v.cld")

	for line, want := range map[string][2]string{
		"QT/DELTA=0:10": {"DELTA", "0 0:10:00.00"},
		"QT/QS=bare":    {"QS", "BARE"},
		`QT/QS="Hello"`: {"QS", `"Hello"`},
		"QT/PV=X":       {"PV", "X"},
		"QT/PV=(A,b)":   {"PV", "(A,B)"},
		"QT/NUM=%X1F":   {"NUM", "31"},
		"QT/NUM=-5":     {"NUM", "-5"},
	} {
		r, err := g.Parse(line)
		if err != nil {
			t.Errorf("%s: %v", line, err)

			continue
		}

		if got := r.String(want[0]); got != want[1] {
			t.Errorf("%s: %s = %q, want %q", line, want[0], got, want[1])
		}
	}

	r, err := probeGrammar(t, "cli142e29.cld").Parse("XE29 1,%X10,%O10")
	if err != nil || strings.Join(r.List("P1"), ",") != "1,16,8" {
		t.Errorf("XE29 1,%%X10,%%O10: %v %v", r, err)
	}

	// E04: a P2 alone is the command's one parameter.
	_, err = probeGrammar(t, "cli142e04.cld").Parse("XE04 A B")
	wantStatus(t, err, vmserrors.CLI_EXTRAPARAMETER, "XE04 A B")
}

// TestCLDPrompts checks DCL's prompting by a CLD's table (Part B's B.9):
// only a REQUIRED parameter is asked for, by its prompt; once one was, the
// optional ones after it in the syntax it led to are asked for by their
// prompt, or label, an empty reply leaving it out; a PROMPT without
// REQUIRED is never asked for.
func TestCLDPrompts(t *testing.T) {
	t.Parallel()

	ask := func(replies ...string) (func(string) (string, bool), *[]string) {
		var asked []string

		return func(prompt string) (string, bool) {
			asked = append(asked, prompt)
			if len(replies) == 0 {
				return "", false
			}

			reply := replies[0]
			replies = replies[1:]

			return reply, true
		}, &asked
	}

	f, asked := ask("ALPHA", "X")

	r, err := probeGrammar(t, "cli142k.cld").ParsePrompting("QK", f)
	if err != nil || r.String("P2") != "X" || strings.Join(*asked, "|") != "_What: |_TARGET: " {
		t.Errorf("QK: %v, asked %q", err, *asked)
	}

	f, asked = ask()
	if _, err := probeGrammar(t, "cli142a.cld").ParsePrompting("QA", f); err != nil || len(*asked) != 0 {
		t.Errorf("QA: %v, asked %q", err, *asked)
	}
}

// TestCLDRoutinesAndNormalized: a table's routines are the ROUTINE
// clauses', each once, in the order the definitions first give them (an
// object table's vector, SET COMMAND/OBJECT); the normalized text an
// object keeps reads as the file does.
func TestCLDRoutinesAndNormalized(t *testing.T) {
	t.Parallel()

	text := probeCLD(t, "cliptab.cld")
	table := mustCLD(t, text, CLDOptions{Object: true})

	if got := strings.Join(table.Routines, ","); got != "SEND_RTN,SEARCH_RTN,LISTP_RTN,EXIT_RTN" {
		t.Errorf("Routines: %s", got)
	}

	normal := NormalizeCLD(text)
	if strings.Contains(normal, "!") || strings.Contains(normal, "  ") || strings.Contains(normal, "\n\n") {
		t.Errorf("NormalizeCLD:\n%s", normal)
	}

	again := mustCLD(t, normal, CLDOptions{Object: true})
	if strings.Join(again.Routines, ",") != strings.Join(table.Routines, ",") || again.Module != "CLIP_TABLE" || again.Ident != "CLI142-1" {
		t.Errorf("normalized: %+v", again)
	}

	names, _ := again.Grammar.Verbs()
	if strings.Join(names, ",") != "SEND,SEARCH,LISTP,NOROUT,SWITCH,EXIT" {
		t.Errorf("normalized verbs: %v", names)
	}

	// A quoted "!" or run of blanks is kept.
	if got := NormalizeCLD("  PROMPT=\"a  !b\"   ! c\n\n"); got != `PROMPT="a  !b"` {
		t.Errorf("quoted: %q", got)
	}
}
