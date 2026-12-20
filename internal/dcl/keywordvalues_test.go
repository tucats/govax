package dcl

import (
	"reflect"
	"strings"
	"testing"
)

// keywordValuesGrammar is SET FILE/ATTRIBUTES' shape (docs/planning/
// PHASE-196 - save sets from elsewhere.md, subtask 4): a list of
// keywords, some taking a string the command checks itself, some a
// keyword of another type, one a list of them.
const keywordValuesGrammar = `
grammar test

type rfm_values
    keyword fix
    keyword var
    keyword stmlf

type rat_values
    keyword blk
    keyword cr
    keyword none

type attribute_keywords
    keyword lrl/nonegatable/type=$string/required
    keyword mrs/nonegatable/type=$string/required
    keyword rfm/nonegatable/type=rfm_values/required
    keyword rat/nonegatable/type=rat_values/list/required

verb setfile
    parameter files/type=$string/list
    qualifier attributes/nonegatable/type=attribute_keywords/list

end
`

// TestKeywordValues reads keywords with values through KeywordValues:
// full names for abbreviations, a keyword value's full name, a string as
// given, and a list.
func TestKeywordValues(t *testing.T) {
	t.Parallel()

	g, err := ParseGrammar(keywordValuesGrammar)
	if err != nil {
		t.Fatalf("ParseGrammar: %v", err)
	}

	tests := []struct {
		line string
		want []KeywordValue
	}{
		{
			"SETFILE/ATTRIBUTES=(RFM:FI,LR:32256,MRS=512) A.BCK",
			[]KeywordValue{{Name: "RFM", Values: []string{"FIX"}}, {Name: "LRL", Values: []string{"32256"}}, {Name: "MRS", Values: []string{"512"}}},
		},
		{
			"SETFILE/ATTRIBUTE=RFM:STMLF A.BCK",
			[]KeywordValue{{Name: "RFM", Values: []string{"STMLF"}}},
		},
		{
			"SETFILE/ATTRIBUTES=(RAT:(CR,BLK)) A.BCK",
			[]KeywordValue{{Name: "RAT", Values: []string{"CR", "BLK"}}},
		},
		{
			"SETFILE A.BCK",
			nil,
		},
	}

	for _, tt := range tests {
		r, err := g.Parse(tt.line)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.line, err)

			continue
		}

		if got := r.KeywordValues("ATTRIBUTES"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: KeywordValues = %+v, want %+v", tt.line, got, tt.want)
		}
	}

	// A keyword value that isn't one of its type's is DCL's IVKEYW, as
	// VMS 7.1 said for RFM:XYZ (testdata/bck196's A02).
	if _, err := g.Parse("SETFILE/ATTRIBUTES=(RFM:XYZ) A.BCK"); err == nil || !strings.Contains(CommandError(err).Error(), "IVKEYW") {
		t.Errorf("RFM:XYZ: %v, want IVKEYW", err)
	}
}
