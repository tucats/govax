package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSecurity1StringPool: in a multiuser system the console's string
// pool is closed, its pages kernel-only, so that a user's program can
// neither read what another left there nor write it; and XFC$VMR and
// XFC$VMW, which would tell where system space lies in memory, are
// refused outside kernel mode (docs/SECURITY.md, finding S1-12).
func TestSecurity1StringPool(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	pool, ok := s.C.Symbols.Get("CONSOLE$STRINGPOOL_BASE")
	if !ok {
		t.Fatal("no string pool")
	}

	security1Program(s, "POOLR", nil, fmt.Sprintf("\tMOVL\t@#^X%08X,R2", pool))
	security1Program(s, "POOLW", nil, fmt.Sprintf("\tMOVL\t#^X41414141,@#^X%08X", pool))
	security1Program(s, "VMR", nil, "\tMOVL\t#^X80000000,R0", "\t.BYTE\t^XFC,^X7F")
	security1Program(s, "VMW", nil, "\tMOVL\t#^X80000000,R0", "\t.BYTE\t^XFC,^X7E")

	programs := []string{"POOLR", "POOLW", "VMR", "VMW"}
	got, _ := security1Run(t, s, programs)

	want := map[string]string{"POOLR": "ACCVIO", "POOLW": "ACCVIO", "VMR": "OPCDEC", "VMW": "OPCDEC"}

	for _, p := range programs {
		_, after, _ := strings.Cut(got, "$ RUN "+p+"\n")

		if run, _, _ := strings.Cut(after, "\n$ SHOW SYMBOL"); !strings.Contains(run, want[p]) {
			t.Errorf("RUN %s: not %s:\n%s", p, want[p], run)
		}
	}

	if !s.C.StringPoolClosed() {
		t.Error("the machine's string pool isn't closed")
	}

	if _, _, err := s.C.Evaluator().Eval(`"ABC"`); err == nil || !strings.Contains(err.Error(), "POOLCLOSED") {
		t.Errorf("a quoted string in an expression gave %v, want POOLCLOSED", err)
	}
}
