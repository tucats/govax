package opt

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// sharedValues are the value nodes of routine r that are in more than one
// place: each as the two statements (or terminators) that hold it.
func sharedValues(r *ir.Routine) []string {
	var (
		shared []string
		seen   = map[ir.Value]string{}
		where  string
	)

	scan := &copier{value: func(v ir.Value) ir.Value {
		if first, ok := seen[v]; ok {
			shared = append(shared, fmt.Sprintf("%q and %q", first, where))
		}

		seen[v] = where

		return nil
	}}

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			where = b.Name + ": " + ir.Statement(st)
			scan.stmt(st)
		}

		where = b.Name + "'s end"
		scan.term(b.End)
	}

	return shared
}

// TestUnshare: lowering uses one value node in several statements (ABS's
// operand, here), and unshare gives each statement its own, changing
// nothing a dump shows; and the passes keep them apart, the register
// allocator's cells among them, which is what goes wrong if they don't
// (unshare.go).
func TestUnshare(t *testing.T) {
	t.Parallel()

	settle, err := os.ReadFile("testdata/settle.pli")
	if err != nil {
		t.Fatal(err)
	}

	programs := map[string][]string{
		"built-ins": {
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (L, K, S) FIXED BINARY(31), A(8) FIXED BINARY(31), X FLOAT BINARY(53);",
			"    S = 0; X = 0;",
			"    DO L = -5 TO 5;",
			"        IF L < 0 THEN K = ABS(L) * 2; ELSE K = MAX(L, 2) + MIN(L, S);",
			"        A(MOD(ABS(L), 8) + 1) = K;",
			"        X = X + ABS(X - L) + SQRT(ABS(X));",
			"        S = S + K + L + SQ(L);",
			"    END;",
			"    PUT SKIP LIST(S, A(1), X);",
			"SQ: PROCEDURE(N) RETURNS(FIXED BINARY(31));",
			"    DECLARE N FIXED BINARY(31);",
			"    RETURN(ABS(N) * N);",
			"END SQ;",
			"END T;",
		},
		"a random program": strings.Split(strings.TrimRight(string(settle), "\n"), "\n"),
	}

	for name, lines := range programs {
		prog := lowerWith(t, true, lines...)

		// What lowering shares, so that the test is known to see it.
		lowered := 0
		for _, r := range prog.Routines {
			lowered += len(sharedValues(r))
		}

		if lowered == 0 {
			t.Errorf("%s: lowering shares no value: the test has nothing to show", name)
		}

		before := ir.Dump(prog.Program)

		for _, r := range prog.Routines {
			unshare(r)

			if shared := sharedValues(r); len(shared) > 0 {
				t.Errorf("%s: %s: after unshare, %d values are shared: %s", name, r.Name, len(shared), shared[0])
			}

			check(r, "unsharing")
		}

		if after := ir.Dump(prog.Program); after != before {
			t.Errorf("%s: unshare changed the program", name)
		}

		Optimize(prog.Program)

		for _, r := range prog.Routines {
			if shared := sharedValues(r); len(shared) > 0 {
				t.Errorf("%s: %s: after the passes, %d values are shared: %s", name, r.Name, len(shared), shared[0])
			}
		}
	}
}
