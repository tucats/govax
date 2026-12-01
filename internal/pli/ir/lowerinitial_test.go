package ir

import (
	"math/big"
	"os"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// TestComputedFactors lowers INITIAL lists whose iteration factors the
// program computes. No program reaches them yet (a factor may use only a
// variable of another block, and outer blocks' variables are later
// subtasks'), so the test analyzes constant factors and makes them
// computed: the second item's factor in each list a constant the code
// computes, which turns the element number into a slot from there on. The
// dump is held to testdata/computed.ir (-update rewrites it).
func TestComputedFactors(t *testing.T) {
	t.Parallel()

	block := analyzedBlock(t, "COMPUTED: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE A(6) FIXED BIN(15) INITIAL(1, (2) 5, *, (2) 8),",
		"            S FIXED INITIAL((1) 4);",
		"    DECLARE 1 REC(2), 2 C(3) CHAR(1) INITIAL('A', (2) ('B'), 'C');",
		"END COMPUTED;")

	computed := 0

	walkSymbols(block, func(sym *sema.Symbol) {
		if len(sym.Initial) == 0 {
			return
		}

		item := sym.Initial[len(sym.Initial)/2]
		item.Factors = []sema.Expr{&sema.Const{T: sema.Binary(31), Value: big.NewInt(item.Count)}}
		item.Count = 1
		computed++
	})

	if computed != 3 {
		t.Fatalf("%d lists made computed, want 3", computed)
	}

	prog := &Program{}
	ctx := &lowering{prog: prog, statics: newStatics(&sema.Program{}, prog), vars: map[*sema.Symbol]*Slot{}, routines: map[*sema.Block]*Routine{}, lowerers: map[*sema.Block]*lowerer{}}
	r := lowerBlock(ctx, block, nil, block.Name)
	if err := Check(r); err != nil {
		t.Fatalf("Check: %v", err)
	}

	got := Dump(&Program{Routines: []*Routine{r}})

	if *update {
		if err := os.WriteFile("testdata/computed.ir", []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}

		return
	}

	want, err := os.ReadFile("testdata/computed.ir")
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}

	if got != string(want) {
		t.Errorf("the computed factors' code differs from testdata/computed.ir:\n%s", got)
	}
}

// analyzedBlock analyzes a file of the lines given and returns its first
// external procedure's block, failing the test on any error.
func analyzedBlock(t *testing.T, lines ...string) *sema.Block {
	t.Helper()

	var messages diag.List

	pre := prep.Process([]*source.File{{Spec: "T.PLI", Lines: lines}}, prep.Options{}, &messages)
	prog := sema.Analyze(parse.Parse(pre.Tokens, &messages), &messages)

	if messages.Failed() {
		t.Fatalf("messages: %v", messages.Messages())
	}

	return prog.Procedures[0]
}

// walkSymbols calls visit with each variable of a block, a structure's
// members after it.
func walkSymbols(b *sema.Block, visit func(*sema.Symbol)) {
	var walk func(*sema.Symbol)

	walk = func(sym *sema.Symbol) {
		visit(sym)

		if sym.Member != nil {
			for _, m := range sym.Member.Members {
				walk(m)
			}
		}
	}

	for _, sym := range b.Symbols {
		walk(sym)
	}
}
