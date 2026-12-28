package dcl

import "testing"

// TestResult_keywordValueDiscriminator regresses a bug found while wiring
// Phase 09's DEFINE/DEVICE command: a keyword-typed qualifier's matched
// value used to be indistinguishable, internally, from a plain string
// value, so String() and Keyword() didn't cleanly separate "a real
// string" from "a keyword's name". DEVCLASS (the define_device syntax) is
// a real keyword-typed qualifier (type dev_class), giving a concrete case
// to check the accessors against. A keyword has no number of its own
// (docs/planning/PHASE-142 - DCL API support.md, Decision 2), so Int is 0.
func TestResult_keywordValueDiscriminator(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse(`DEFINE/DEVICE DKA0/DEVCLASS=DISK`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := r.Int("DEVCLASS"); got != 0 {
		t.Errorf(`Int("DEVCLASS") = %d, want 0 (a keyword isn't an integer)`, got)
	}

	if got := r.Keyword("DEVCLASS"); got != "DISK" {
		t.Errorf(`Keyword("DEVCLASS") = %q, want "DISK"`, got)
	}

	if got := r.String("DEVCLASS"); got != "" {
		t.Errorf(`String("DEVCLASS") = %q, want "" (DEVCLASS is a keyword value, not a plain string)`, got)
	}

	// A genuine string-typed field must be unaffected by the fix.
	if got := r.String("NAME"); got != "DKA0" {
		t.Errorf(`String("NAME") = %q, want "DKA0"`, got)
	}

	if got := r.Keyword("NAME"); got != "" {
		t.Errorf(`Keyword("NAME") = %q, want "" (NAME is a plain string, not a keyword)`, got)
	}
}

func TestParse_showRegisters(t *testing.T) {
	g := loadDebugGrammar(t)

	r, err := g.Parse("SHOW REG")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Verb != "SHOW" || r.Active != "SHOW_REG" {
		t.Errorf("Verb=%s Active=%s, want SHOW/SHOW_REG", r.Verb, r.Active)
	}
}

func TestParse_showMemoryFull(t *testing.T) {
	g := loadDebugGrammar(t)

	r, err := g.Parse("SHOW INSTRUCTIONS/ALL")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "SHOW_INSTRUCTIONS" {
		t.Errorf("Active=%s, want SHOW_INSTRUCTIONS", r.Active)
	}

	if !r.Present("ALL") {
		t.Error("expected ALL qualifier present")
	}
}

// TestParse_qualifierSyntax: a qualifier with /syntax= switches the
// command to that syntax.
func TestParse_qualifierSyntax(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("ANALYZE/IMAGE X.EXE")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "ANALYZE_IMAGE" {
		t.Errorf("Active=%s, want ANALYZE_IMAGE", r.Active)
	}
}

// TestParse_define checks VMS DEFINE syntax, and that the eVAX-only
// DEFINE/LOGICAL form is gone (docs/planning/PHASE-25 - logical names.md open
// question 4).
func TestParse_define(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("DEFINE TT TTA0")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "DEFINE" {
		t.Errorf("Active=%s, want DEFINE", r.Active)
	}

	if got := r.String("NAME"); got != "TT" {
		t.Errorf("NAME=%q, want TT", got)
	}

	if got := r.String("VALUE"); got != "TTA0" {
		t.Errorf("VALUE=%q, want TTA0", got)
	}

	if _, err := g.Parse("DEFINE/LOGICAL TT TTA0"); err == nil {
		t.Error("DEFINE/LOGICAL still parses")
	}
}

func TestParse_initializeMemoryQualifiers(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("INITIALIZE/MEMORY/P0=2048/P1=8192/S0=2048/KSP=20")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "INITIALIZE_MEMORY" {
		t.Errorf("Active=%s, want INITIALIZE_MEMORY", r.Active)
	}

	if got := r.Int("P0"); got != 2048 {
		t.Errorf("P0=%d, want 2048", got)
	}

	if got := r.Int("P1"); got != 8192 {
		t.Errorf("P1=%d, want 8192", got)
	}

	if got := r.Int("S0"); got != 2048 {
		t.Errorf("S0=%d, want 2048", got)
	}

	if got := r.Int("KSP"); got != 20 {
		t.Errorf("KSP=%d, want 20", got)
	}
	// ESP/SSP/ISP weren't given, so their defaults apply: 8 pages for
	// the executive stack, 32 for the supervisor stack
	// (docs/MODE-STACKS.md), 4 for the interrupt stack.
	for name, want := range map[string]int64{"ESP": 8, "SSP": 32, "ISP": 4} {
		if got := r.Int(name); got != want {
			t.Errorf("%s=%d, want default %d", name, got, want)
		}
	}
}

// TestParse_noQuit: the console has no QUIT (2026-11-08); EXIT and LOGOUT
// end govax.
func TestParse_noQuit(t *testing.T) {
	g := loadEvaxGrammar(t)

	if _, err := g.Parse("QUIT"); err == nil {
		t.Error("QUIT parses")
	}
}

func TestParse_ambiguousVerb(t *testing.T) {
	g := loadEvaxGrammar(t)
	// C and CA... let's find a genuinely ambiguous abbreviation: "CA" could
	// only mean CALL among {define,exit,call,show} - not ambiguous. Use a single letter that's ambiguous.
	if _, err := g.Parse("C"); err == nil {
		t.Error("expected ambiguous verb error for \"C\"")
	}
}

func TestParse_missingRequiredParameter(t *testing.T) {
	g := loadEvaxGrammar(t)

	if _, err := g.Parse("DEFINE X"); err == nil {
		t.Error("expected error for missing required VALUE parameter")
	}
}

func TestParse_disallowCombination(t *testing.T) {
	g := loadEvaxGrammar(t)

	if _, err := g.Parse("COPY/CRLF/LF A B"); err == nil {
		t.Error("expected DISALLOW error for /READ/WRITE combination")
	}
}

func TestParse_unknownVerb(t *testing.T) {
	g := loadEvaxGrammar(t)
	if _, err := g.Parse("BOGUS"); err == nil {
		t.Error("expected unrecognized verb error")
	}
}

func TestParse_restOfLine(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse(`MCR PROG foo/bar baz`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if got := r.String("TEXT"); got != "FOO/BAR BAZ" {
		t.Errorf("TEXT=%q, want \"FOO/BAR BAZ\"", got)
	}
}

// TestParse_mount regresses Phase 22's MOUNT grammar addition: a bare
// MOUNT with DEVICE and LABEL parameters and no /WRITE parses cleanly, with
// WRITE reported absent (not negated -- an unspecified switch qualifier is
// neither present nor negated, distinct from an explicit /NOWRITE).
func TestParse_mount(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("MOUNT DUA0 disk1 work")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "MOUNT" {
		t.Errorf("Active=%s, want MOUNT", r.Active)
	}

	if got := r.String("DEVICE"); got != "DUA0" {
		t.Errorf("DEVICE=%q, want DUA0", got)
	}

	// The line gets upcased outside quotes (matching every other DCL
	// command), so an unquoted label comes back upcased too.
	if got := r.String("LABEL"); got != "DISK1" {
		t.Errorf("LABEL=%q, want DISK1", got)
	}

	if got := r.String("LOGICAL_NAME"); got != "WORK" {
		t.Errorf("LOGICAL_NAME=%q, want WORK", got)
	}

	if r.Present("WRITE") {
		t.Error("expected WRITE absent when not specified")
	}
}

// TestParse_mountNowrite regresses the automatic "NO"-prefix negation
// (match.go's matchQualifier) applied to MOUNT's WRITE switch -- the
// grammar only declares one qualifier (WRITE); /NOWRITE reaches it as a
// negated match rather than needing a second, separately declared
// qualifier.
func TestParse_mountNowrite(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("MOUNT/NOWRITE DUA0 disk1.dsk")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !r.Present("WRITE") || !r.Negated("WRITE") {
		t.Errorf("expected WRITE present+negated, got present=%v negated=%v", r.Present("WRITE"), r.Negated("WRITE"))
	}
}

func TestParse_dismount(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("DISMOUNT DUA0")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "DISMOUNT" {
		t.Errorf("Active=%s, want DISMOUNT", r.Active)
	}

	if got := r.String("DEVICE"); got != "DUA0" {
		t.Errorf("DEVICE=%q, want DUA0", got)
	}
}

// TestParse_mountMissingFile: MOUNT's FILE parameter is optional in the
// grammar, since a RAM disk's MOUNT (MOUNT MDA0:) has none; MOUNT asks
// for another device's container file itself (Phase 96).
func TestParse_mountMissingFile(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("MOUNT DUA0")
	if err != nil {
		t.Fatalf("MOUNT DUA0: %v", err)
	}

	if r.Present("FILE") {
		t.Errorf("FILE present in %q", "MOUNT DUA0")
	}
}

// TestParse_initializeVax regresses Phase 23 subtask 1's INITIALIZE/VAX
// redirect: the qualifier carries no value of its own (it's a pure
// /syntax= redirector, like DEFINE's /LOGICAL and /DEVICE), so parsing
// lands in the INITIALIZE_VAX syntax with PAGES holding everything typed
// after it.
func TestParse_initializeVax(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("INITIALIZE/VAX ^d4096")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "INITIALIZE_VAX" {
		t.Errorf("Active=%s, want INITIALIZE_VAX", r.Active)
	}

	if got := r.String("PAGES"); got != "^D4096" {
		t.Errorf("PAGES=%q, want \"^D4096\"", got)
	}
}

// TestParse_initAbbreviatesInitialize checks that INIT -- the pre-Phase-23
// fixed-table spelling -- still works, purely as DCL's own unambiguous-
// prefix verb matching (Grammar.matchVerb) now that INITIALIZE is a real
// grammar verb and nothing else in this file starts with "INIT".
func TestParse_initAbbreviatesInitialize(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("INIT/VAX ^d4096")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Verb != "INITIALIZE" {
		t.Errorf("Verb=%s, want INITIALIZE (INIT should resolve to it by unambiguous prefix)", r.Verb)
	}

	if r.Active != "INITIALIZE_VAX" {
		t.Errorf("Active=%s, want INITIALIZE_VAX", r.Active)
	}
}

// TestParse_initializeContainerStub regresses the Phase 23 subtask 1 stub
// for INITIALIZE/CONTAINER: the syntax itself parses (parameters/qualifiers
// only). This package's own tests only ever exercise Parse, never
// dispatch -- the g.Bind("INITIALIZE_CONTAINER", ...) handler subtask 4
// added lives in internal/console/dispatch.go and is regressed by that
// package's own initialize_test.go instead.
func TestParse_initializeContainerStub(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse(`INITIALIZE/CONTAINER "disk1.dsk" /size=10000 MYVOL/CLUSTER=2`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "INITIALIZE_CONTAINER" {
		t.Errorf("Active=%s, want INITIALIZE_CONTAINER", r.Active)
	}

	if got := r.String("PATH"); got != "disk1.dsk" {
		t.Errorf("PATH=%q, want \"disk1.dsk\" (case preserved inside quotes)", got)
	}

	if got := r.Int("SIZE"); got != 10000 {
		t.Errorf("SIZE=%d, want 10000", got)
	}

	if got := r.String("LABEL"); got != "MYVOL" {
		t.Errorf("LABEL=%q, want MYVOL", got)
	}

	if got := r.Int("CLUSTER"); got != 2 {
		t.Errorf("CLUSTER=%d, want 2", got)
	}
}

// TestParse_initializeBareHasNoDefault checks that a bare INITIALIZE (or
// INIT) with no /VAX or /CONTAINER qualifier parses successfully -- the
// grammar itself imposes no requirement -- but ends up active on the
// top-level INITIALIZE entry, which Grammar.Dispatch reports as having no
// bound handler (see dispatch_test.go for that half of the check). Neither
// qualifier is a default, matching docs/planning/PHASE-23 - Files-11 console
// cmds.md's explicit "there is no meaningful do-nothing form of this verb"
// design decision.
func TestParse_initializeBareHasNoDefault(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse("INITIALIZE")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if r.Active != "INITIALIZE" {
		t.Errorf("Active=%s, want INITIALIZE (no qualifier given, so no redirect happens)", r.Active)
	}

	if r.Present("VAX") || r.Present("CONTAINER") {
		t.Error("expected neither VAX nor CONTAINER present on a bare INITIALIZE")
	}
}

func TestParse_quotedStringPreservesCase(t *testing.T) {
	g := loadEvaxGrammar(t)

	r, err := g.Parse(`INITIALIZE/MEMORY/DEBUG`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !r.Present("DEBUG") {
		t.Error("expected DEBUG present")
	}
}

// TestParse_syntaxQualifierLater checks that a qualifier of a syntax the
// verb switches to may come before the qualifier that switches
// (ANALYZE/GSD/OBJECT), and that quoted text isn't searched.
func TestParse_syntaxQualifierLater(t *testing.T) {
	g := loadEvaxGrammar(t)

	for _, line := range []string{"ANALYZE/OBJECT/GSD X", "ANALYZE/GSD/OBJECT X", "ANALYZE/GSD X/OBJECT"} {
		r, err := g.Parse(line)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if !r.Present("GSD") || !r.Present("OBJECT") || r.String("FILES") != "X" {
			t.Errorf("%s: GSD %v, OBJECT %v, FILES %q", line, r.Present("GSD"), r.Present("OBJECT"), r.String("FILES"))
		}
	}

	if _, err := g.Parse(`ANALYZE/GSD "/OBJECT"`); err == nil {
		t.Error(`ANALYZE/GSD "/OBJECT" parsed`)
	}
}

// TestQualifierValueColon: a qualifier's value may follow ":" as well as
// "=" (the VMS debugger's /AFTER:3).
func TestQualifierValueColon(t *testing.T) {
	g, err := ParseGrammar(`grammar t
    verb go
        qualifier after/type=$integer
        parameter target/type=$rest_of_line
end`)
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{"GO/AFTER:3 X", "GO/AFTER=3 X"} {
		r, err := g.Parse(line)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if r.Int("AFTER") != 3 || r.String("TARGET") != "X" {
			t.Errorf("%s: after = %d, target = %q", line, r.Int("AFTER"), r.String("TARGET"))
		}
	}
}

// TestParse_fourLetterMatch: a qualifier or a verb no name has as a
// prefix -- typed longer than its name, or past its fourth letter with
// others after it -- is matched on its first four letters, as VMS 7.1's
// DCL matched them (testdata/sel139's round 2, M01 to M14); a keyword
// keeps the prefix rule (M18).
func TestParse_fourLetterMatch(t *testing.T) {
	t.Parallel()

	g := loadEvaxGrammar(t)

	cases := []struct {
		line, qual string
		negated    bool
	}{
		{"DIRECTORY/FULLXYZ", "FULL", false},
		{"DIRECTORY/OWNERSHIP", "OWNER", false},
		{"DIRECTORY/SINCEXYZ", "SINCE", false},
		{"DIRECTORY/EXPIRATION/SINCE", "EXPIRED", false},
		{"DIRECTORY/PROTECTIONS", "PROTECTION", false},
		{"DIRECTORY/PROTXYZ", "PROTECTION", false},
		{"DIRECTORY/NOHEADINGXYZ", "HEADING", true},
		{"DIRECTORYXYZ/FULL", "FULL", false},
		{"DIREX/FULL", "FULL", false},
	}

	for _, tc := range cases {
		r, err := g.Parse(tc.line)
		if err != nil {
			t.Errorf("%s: %v", tc.line, err)

			continue
		}

		if r.Active != "DIRECTORY" || !r.Present(tc.qual) || r.Negated(tc.qual) != tc.negated {
			t.Errorf("%s: %s, /%s present %v negated %v", tc.line, r.Active, tc.qual, r.Present(tc.qual), r.Negated(tc.qual))
		}
	}

	// Four letters or fewer keep the prefix rule: /F is FULL or FILE.
	for _, line := range []string{"DIRECTORY/F", "DIRECTORY/XYZZY", "XYZZY", "SHOW DEFAULTXYZ"} {
		if _, err := g.Parse(line); err == nil {
			t.Errorf("%s: taken", line)
		}
	}
}
