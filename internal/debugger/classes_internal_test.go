package debugger

import (
	"io/fs"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/dcl"
)

// TestCommandsClassed: every command bound to a handler is the program's
// or the machine's, and none is both whole (Phase 149's "The commands,
// classed"); every class names a command the grammar has.
func TestCommandsClassed(t *testing.T) {
	t.Parallel()

	g := debugGrammarForTest(t)
	d := &Debugger{target: MachineTarget(nil)}
	disp := newDispatcher(d, g.WithOwnHandlers())

	bound := map[string]bool{}

	for _, name := range disp.Grammar.Bound() {
		bound[name] = true

		quals, machine := machineCommands[name]
		program := programCommands[name]

		switch {
		case !machine && !program:
			t.Errorf("%s is in neither class", name)
		case machine && quals == nil && program:
			t.Errorf("%s is in both classes", name)
		case machine && quals != nil && !program:
			t.Errorf("%s has machine qualifiers but isn't the program's", name)
		}
	}

	for name := range machineCommands {
		if !bound[name] {
			t.Errorf("machine command %s has no handler", name)
		}
	}

	for name := range programCommands {
		if !bound[name] {
			t.Errorf("program command %s has no handler", name)
		}
	}
}

// debugGrammarForTest parses govax's own debug.dcl.
func debugGrammarForTest(t *testing.T) *dcl.Grammar {
	t.Helper()

	text, err := fs.ReadFile(bootdata.FS, "debug.dcl")
	if err != nil {
		t.Fatal(err)
	}

	g, err := dcl.ParseGrammar(string(text))
	if err != nil {
		t.Fatal(err)
	}

	return g
}
