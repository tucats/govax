package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestSymbolNullKept holds DCL to keeping a null that a symbol brings
// into a command line. DCL marks where a continued command's records
// were joined with a null of its own, and once took a symbol's null for
// that mark and made it a blank. A command with one record has no such
// marks, and a continued one keeps its own.
func TestSymbolNullKept(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.WriteText("[000000]NUL.COM", `$ C = ""
$ C[0,8] = 0
$ X = "a''C'b"
$ WRITE SYS$OUTPUT F$LENGTH(X), " ", F$CVUI(8,8,X)
$ X = "a" + -
      "b"
$ WRITE SYS$OUTPUT F$LENGTH(X), " ", X
$ EXIT
`)

	if got := s.Run("@DUA0:[000000]NUL"); strings.TrimSpace(got) != "3 0\n2 ab" {
		t.Errorf("the procedure wrote %q, want 3 0 and then 2 ab", got)
	}
}
