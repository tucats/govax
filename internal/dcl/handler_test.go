package dcl

import (
	"testing"
)

// TestNeedsHandler: a command runs its Go handler, not its image, when a
// /handler qualifier is given, not negated; where a $file parameter's
// value is (a host path) doesn't matter.
func TestNeedsHandler(t *testing.T) {
	t.Parallel()

	g, err := ParseGrammar(`grammar t
    verb show/image=SHOWIT
        parameter files/type=$file/list
        parameter note/type=$string/optional
        qualifier host/handler
        qualifier page
end`)
	if err != nil {
		t.Fatal(err)
	}

	for line, want := range map[string]bool{
		"SHOW A.TXT":              false,
		"SHOW A.TXT/PAGE":         false,
		"SHOW/HOST A.TXT":         true,
		"SHOW A.TXT/HOST":         true,
		"SHOW/NOHOST A.TXT":       false,
		`SHOW "/tmp/a.txt"`:       false,
		`SHOW A.TXT,"/tmp/a.txt"`: false,
		`SHOW A.TXT "/tmp/a.txt"`: false,
	} {
		r, err := g.Parse(line)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if got := r.NeedsHandler(); got != want {
			t.Errorf("%s: NeedsHandler %v, want %v", line, got, want)
		}
	}
}
