package dcl

import "testing"

const (
	testShowQuantumCommand = "SHOW QUANTUM"
	testShowQuantumBinding = "SHOW_QUANTUM"
)

func TestDispatch(t *testing.T) {
	var gotWhat string

	g := loadDebugGrammar(t)

	g.Bind(testShowQuantumBinding, func(r *Result) error {
		gotWhat = r.Active

		return nil
	})

	r, err := g.Parse(testShowQuantumCommand)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if err := g.Dispatch(r); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if gotWhat != testShowQuantumBinding {
		t.Errorf("handler got active=%s, want %s", gotWhat, testShowQuantumBinding)
	}
}

func TestDispatch_noHandlerBound(t *testing.T) {
	g := loadDebugGrammar(t)

	r, err := g.Parse(testShowQuantumCommand)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if err := g.Dispatch(r); err == nil {
		t.Error("expected error for unbound entry")
	}
}
