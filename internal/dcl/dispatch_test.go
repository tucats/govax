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

// A copy's bindings are its own: binding a name in the copy doesn't change
// the original's, and the copy starts with the original's.
func TestWithOwnHandlers(t *testing.T) {
	g := loadDebugGrammar(t)

	var got string

	g.Bind(testShowQuantumBinding, func(r *Result) error { got = "original"; return nil })

	c := g.WithOwnHandlers()

	r, err := c.Parse(testShowQuantumCommand)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if err := c.Dispatch(r); err != nil || got != "original" {
		t.Fatalf("the copy's first dispatch: got %q, %v; want the original's binding", got, err)
	}

	c.Bind(testShowQuantumBinding, func(r *Result) error { got = "copy"; return nil })

	if err := g.Dispatch(r); err != nil || got != "original" {
		t.Errorf("the original after the copy's Bind: got %q, %v; want its own binding", got, err)
	}

	if err := c.Dispatch(r); err != nil || got != "copy" {
		t.Errorf("the copy after its Bind: got %q, %v; want its own binding", got, err)
	}

	if b := c.Bound(); len(b) != 1 || b[0] != testShowQuantumBinding {
		t.Errorf("Bound() = %v, want [%s]", b, testShowQuantumBinding)
	}
}
