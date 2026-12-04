package dcl

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// The model's CLD features (docs/planning/PHASE-142 - DCL API support.md,
// subtask 3), each through the grammar's own switches for it (Decision
// 3's table): labels, a required parameter apart from its prompt, a
// qualifier's optional value, presence by default (and in a batch job),
// placement, an image, and a syntax that inherits.

const cldModelGrammar = `grammar t

type speed
    keyword fast/present
    keyword slow
    keyword frozen/label=icy

type things
    keyword number/present
    keyword letter

verb qa/image="DUA0:[X]QA"
    parameter first/label=lbl1/list/prompt="First"
    parameter second/required
    qualifier gq/label=globalq
    qualifier lq/placement=local
    qualifier pq/placement=positional
    qualifier dq/present
    qualifier bq/batch
    qualifier vq/type=$any/optional_value
    qualifier vd/type=$any/value_default="DEFVAL"
    qualifier sp/type=speed/optional_value
    qualifier sd/type=speed/present
    qualifier lp/type=$any/placement=local/optional_value

verb qn
    parameter only
    qualifier lq/placement=local

verb qb
    parameter what/type=things/present

verb qk/image=QK
    parameter what/type=qktype/prompt="What"
    qualifier all

type qktype
    keyword alpha/syntax=qk_alpha
    keyword beta

syntax qk_alpha/inherit
    parameter what/required
    parameter target
    qualifier small

verb qs/image=QS
    parameter first
    qualifier a
    qualifier b
    qualifier xi/syntax=qs_image
    qualifier xq/syntax=qs_quals
    qualifier xn/syntax=qs_noquals
    qualifier xp/syntax=qs_params
    qualifier xz/syntax=qs_noparams
    qualifier xd/syntax=qs_nodis
    qualifier xg/syntax=qs_govax
    disallow a and b

syntax qs_image/inherit/image=QSI
syntax qs_quals/inherit
    qualifier c
syntax qs_noquals/inherit
    noqualifiers
syntax qs_params/inherit
    parameter first
    parameter second
syntax qs_noparams/inherit
    noparameters
syntax qs_nodis/inherit
    nodisallows
syntax qs_govax
    parameter other
    qualifier c
`

func cldModel(t *testing.T) *Grammar {
	t.Helper()

	g, err := ParseGrammar(cldModelGrammar)
	if err != nil {
		t.Fatalf("ParseGrammar: %v", err)
	}

	return g
}

func mustParse(t *testing.T, g *Grammar, line string) *Result {
	t.Helper()

	r, err := g.Parse(line)
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}

	return r
}

func wantStatus(t *testing.T, err error, status uint32, what string) {
	t.Helper()

	if !errors.Is(err, vmserrors.New(status)) {
		t.Errorf("%s: err = %v, want %v", what, err, vmserrors.New(status))
	}
}

// wantSegment checks the segment of err, a DCL message, the part of the
// command it is about.
func wantSegment(t *testing.T, err error, segment string) {
	t.Helper()

	var e vmserrors.VMSError
	if !errors.As(err, &e) || e.Segment != segment {
		t.Errorf("%v: segment %q, want %q", err, e.Segment, segment)
	}
}

func TestCLDModelLabels(t *testing.T) {
	t.Parallel()

	g := cldModel(t)
	qa := g.entries["QA"]

	if qa.Parameters[0].Label != "LBL1" || qa.Parameters[1].Label != "" {
		t.Errorf("parameter labels %q %q", qa.Parameters[0].Label, qa.Parameters[1].Label)
	}

	if q, _, _ := qa.qualifier("GQ"); q.Label != "GLOBALQ" {
		t.Errorf("qualifier label %q", q.Label)
	}

	if k := g.types["SPEED"].Keywords[2]; k.Label != "ICY" {
		t.Errorf("keyword label %q", k.Label)
	}
}

func TestCLDModelRequired(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	// SECOND is required with no prompt; FIRST has a prompt and is
	// required, as a prompted parameter always was here.
	if _, err := g.Parse("QA X"); err == nil {
		t.Error("QA X: no error for the missing SECOND")
	}

	asked := ""

	r, err := g.ParsePrompting("QA X", func(prompt string) (string, bool) {
		asked = prompt

		return "Y", true
	})
	if err != nil || asked != "_SECOND: " || r.String("SECOND") != "Y" {
		t.Errorf("asked %q, SECOND %q, err %v", asked, r.String("SECOND"), err)
	}
}

func TestCLDModelOptionalValue(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	r := mustParse(t, g, "QA X Y/VQ")
	if !r.Present("VQ") || r.String("VQ") != "" {
		t.Errorf("/VQ bare: present %v, %q", r.Present("VQ"), r.String("VQ"))
	}

	if r := mustParse(t, g, "QA X Y/VQ=abc"); r.String("VQ") != "ABC" {
		t.Errorf("/VQ=abc: %q", r.String("VQ"))
	}

	// A value default: used bare, and not present when left out.
	if r := mustParse(t, g, "QA X Y/VD"); r.String("VD") != "DEFVAL" {
		t.Errorf("/VD bare: %q", r.String("VD"))
	}

	if r := mustParse(t, g, "QA X Y"); r.Present("VD") {
		t.Error("VD present when left out")
	}

	// A keyword qualifier given bare: its type's default keyword.
	if r := mustParse(t, g, "QA X Y/SP"); r.Keyword("SP") != "FAST" {
		t.Errorf("/SP bare: %q", r.Keyword("SP"))
	}

	// One whose value isn't optional still needs it.
	g2, err := ParseGrammar("grammar t\nverb v\n    qualifier rq/type=$any\n")
	if err != nil {
		t.Fatal(err)
	}

	_, err = g2.Parse("V/RQ")
	wantStatus(t, err, vmserrors.CLI_VALREQ, "/RQ bare")
}

func TestCLDModelPresentByDefault(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	r := mustParse(t, g, "QA X Y")
	if !r.Present("DQ") || !r.Defaulted("DQ") {
		t.Errorf("DQ: present %v defaulted %v", r.Present("DQ"), r.Defaulted("DQ"))
	}

	if !r.Present("SD") || !r.Defaulted("SD") || r.Keyword("SD") != "FAST" {
		t.Errorf("SD: present %v defaulted %v keyword %q", r.Present("SD"), r.Defaulted("SD"), r.Keyword("SD"))
	}

	if r := mustParse(t, g, "QA X Y/NODQ"); !r.Present("DQ") || !r.Negated("DQ") || r.Defaulted("DQ") {
		t.Error("/NODQ: not present and negated")
	}

	// A keyword parameter present by default: its default keyword.
	r = mustParse(t, g, "QB")
	if !r.Defaulted("WHAT") || r.Keyword("WHAT") != "NUMBER" {
		t.Errorf("QB: defaulted %v %q", r.Defaulted("WHAT"), r.Keyword("WHAT"))
	}

	if r := mustParse(t, g, "QB LETTER"); r.Defaulted("WHAT") || r.Keyword("WHAT") != "LETTER" {
		t.Errorf("QB LETTER: %q", r.Keyword("WHAT"))
	}
}

func TestCLDModelBatch(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	r := mustParse(t, g, "QA X Y")
	if r.Present("BQ") {
		t.Error("BQ present outside a batch job")
	}

	r.ApplyBatchDefaults()

	if !r.Present("BQ") || !r.Defaulted("BQ") {
		t.Error("BQ not present, defaulted, in a batch job")
	}

	r = mustParse(t, g, "QA X Y/NOBQ")
	r.ApplyBatchDefaults()

	if !r.Negated("BQ") || r.Defaulted("BQ") {
		t.Error("/NOBQ in a batch job: not negated as given")
	}
}

func TestCLDModelPlacement(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	// Local qualifiers after list elements, and after a single value.
	r := mustParse(t, g, "QA X/LQ,Y/NOLQ Z/LQ")

	items := r.Items("FIRST")
	if len(items) != 2 || !items[0].Present("LQ") || !items[1].Negated("LQ") {
		t.Fatalf("FIRST's items: %+v", items)
	}

	if r.Present("LQ") {
		t.Error("a local qualifier is the whole command's")
	}

	if second := r.Items("SECOND"); len(second) != 1 || !second[0].Present("LQ") || r.String("SECOND") != "Z" {
		t.Errorf("SECOND: %q, items %+v", r.String("SECOND"), second)
	}

	// After the verb a local qualifier is out of place.
	_, err := g.Parse("QA/LQ X Y")
	wantStatus(t, err, vmserrors.CLI_IVQLOC, "QA/LQ")

	// A positional one: the command's after the verb, an element's
	// after it.
	r = mustParse(t, g, "QA/PQ X/NOPQ,W Y")
	if !r.Present("PQ") || r.Negated("PQ") {
		t.Error("/PQ after the verb isn't the command's")
	}

	if items := r.Items("FIRST"); !items[0].Negated("PQ") || items[1].Present("PQ") {
		t.Errorf("FIRST's items: %+v", items)
	}

	// A local qualifier's value.
	r = mustParse(t, g, "QA X/LP=V1,W/LP Y")
	if items := r.Items("FIRST"); items[0].String("LP") != "V1" || !items[1].Present("LP") {
		t.Errorf("/LP: %+v", items)
	}

	// A parameter that isn't a list, with a local qualifier.
	r = mustParse(t, g, "QN A.B/LQ")
	if r.String("ONLY") != "A.B" || !r.Items("ONLY")[0].Present("LQ") {
		t.Errorf("QN: %q %+v", r.String("ONLY"), r.Items("ONLY"))
	}

	// Its value, as any parameter's that isn't a list here, may hold a
	// comma (the CLD reader makes such a parameter /single).
	if r := mustParse(t, g, "QN A,B/LQ"); r.String("ONLY") != "A,B" || !r.Items("ONLY")[0].Present("LQ") {
		t.Errorf("QN A,B/LQ: %q", r.String("ONLY"))
	}
}

func TestCLDModelImage(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	if r := mustParse(t, g, "QA X Y"); r.Image != "DUA0:[X]QA" {
		t.Errorf("QA's image %q", r.Image)
	}

	// A syntax that inherits and has no image keeps its verb's; one with
	// its own has that.
	if r := mustParse(t, g, "QS/XQ/C"); r.Image != "QS" || r.Active != "QS_QUALS" {
		t.Errorf("QS/XQ: image %q active %q", r.Image, r.Active)
	}

	if r := mustParse(t, g, "QS/XI"); r.Image != "QSI" {
		t.Errorf("QS/XI: image %q", r.Image)
	}
}

func TestCLDModelInherit(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	// IMAGE alone: the verb's parameters, qualifiers, and disallows.
	r := mustParse(t, g, "QS/XI X/A")
	if r.String("FIRST") != "X" || !r.Present("A") {
		t.Errorf("QS/XI X/A: FIRST %q, A %v", r.String("FIRST"), r.Present("A"))
	}

	_, err := g.Parse("QS/XI/A/B")
	wantStatus(t, err, vmserrors.CLI_BADQUALIFIERCOMBO, "QS/XI/A/B, the verb's DISALLOW")

	// Its own qualifiers replace the verb's, after the change; one given
	// before it is dropped, the parse going on with CLI$_IGNQUAL, its
	// segment the qualifier that changed the syntax (VMS 7.1, the probe's
	// S04; Part B's B.4).
	_, err = g.Parse("QS/XQ/A")
	wantStatus(t, err, vmserrors.CLI_UNRECOGNIZED, "QS/XQ/A")

	r = mustParse(t, g, "QS/A/XQ/C")
	if r.Present("A") || !r.Present("C") || len(r.Info) != 1 {
		t.Errorf("QS/A/XQ/C: A %v, C %v, info %v", r.Present("A"), r.Present("C"), r.Info)
	} else {
		wantStatus(t, r.Info[0], vmserrors.CLI_IGNQUAL, "QS/A/XQ/C")
		wantSegment(t, r.Info[0], "XQ")
	}

	// The qualifier that made the change alone: nothing is dropped (S02).
	if r := mustParse(t, g, "QS/XQ/C"); len(r.Info) != 0 {
		t.Errorf("QS/XQ/C: %v", r.Info)
	}

	// NOQUALIFIERS: one after is CLI$_NOQUAL (S05); one before is dropped
	// (S06).
	_, err = g.Parse("QS/XN/A")
	wantStatus(t, err, vmserrors.CLI_NOQUAL, "QS/XN/A")
	wantSegment(t, err, "A")

	if r := mustParse(t, g, "QS/A/XN"); r.Present("A") || len(r.Info) != 1 {
		t.Errorf("QS/A/XN: A %v, info %v", r.Present("A"), r.Info)
	}

	// Its own parameters, the command's P1 counted: X is FIRST, Y SECOND.
	if r := mustParse(t, g, "QS X/XP Y"); r.String("FIRST") != "X" || r.String("SECOND") != "Y" {
		t.Errorf("QS X/XP Y: %q %q", r.String("FIRST"), r.String("SECOND"))
	}

	if r := mustParse(t, g, "QS/XP X Y"); r.String("FIRST") != "X" || r.String("SECOND") != "Y" {
		t.Errorf("QS/XP X Y: %q %q", r.String("FIRST"), r.String("SECOND"))
	}

	// NOPARAMETERS.
	_, err = g.Parse("QS/XZ X")
	wantStatus(t, err, vmserrors.CLI_EXTRAPARAMETER, "QS/XZ X")

	// One given before the change is CLI$_MAXPARM, with no segment (VMS
	// 7.1, the probe's S10).
	_, err = g.Parse("QS X/XZ")
	wantStatus(t, err, vmserrors.CLI_MAXPARM, "QS X/XZ")
	wantSegment(t, err, "")

	// NODISALLOWS.
	mustParse(t, g, "QS/XD/A/B")

	// A keyword parameter's syntax: the keyword is its P1, the next
	// value its P2.
	r = mustParse(t, g, "QK ALPHA X/SMALL")
	if r.Keyword("WHAT") != "ALPHA" || r.String("TARGET") != "X" || !r.Present("SMALL") || r.Image != "QK" {
		t.Errorf("QK ALPHA X/SMALL: %q %q %v %q", r.Keyword("WHAT"), r.String("TARGET"), r.Present("SMALL"), r.Image)
	}

	// A govax syntax starts afresh: its own first parameter.
	if r := mustParse(t, g, "QS/XG Z"); r.String("OTHER") != "Z" {
		t.Errorf("QS/XG Z: OTHER %q", r.String("OTHER"))
	}
}

// TestCLDModelLeftToRight: the parser looks ahead on the line for a
// qualifier that changes to a govax syntax, but changes to one that
// inherits only where the line names it.
func TestCLDModelLeftToRight(t *testing.T) {
	t.Parallel()

	g := cldModel(t)

	if r := mustParse(t, g, "QS/C/XG"); !r.Present("C") || r.Active != "QS_GOVAX" {
		t.Errorf("QS/C/XG: C %v active %q", r.Present("C"), r.Active)
	}

	_, err := g.Parse("QS/C/XQ")
	wantStatus(t, err, vmserrors.CLI_UNRECOGNIZED, "QS/C/XQ")
}

func TestCLDModelGrammarErrors(t *testing.T) {
	t.Parallel()

	for what, text := range map[string]string{
		"/inherit on a verb":        "grammar t\nverb v/inherit\n",
		"noparameters outside":      "grammar t\nnoparameters\n",
		"an unknown placement":      "grammar t\nverb v\n    qualifier q/placement=somewhere\n",
		"a GLOBAL parameter's":      "grammar t\nverb v\n    parameter p/list\n    qualifier q/parameter=p/placement=global\n",
		"/default= and /value_def": "grammar t\nverb v\n    qualifier q/type=$any/default=a/value_default=b\n",
	} {
		if _, err := ParseGrammar(text); err == nil {
			t.Errorf("%s: no error", what)
		}
	}
}
