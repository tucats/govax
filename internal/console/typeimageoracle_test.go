package console_test

import (
	"os"
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/testproc"
)

// TestTypeImageOracles runs the oracles whose probes TYPE volume files
// again with TYPE as TYPE.EXE (docs/planning/PHASE-154 - native TYPE.md,
// subtask 8): each in a child process of its own with GOVAX_TYPE_IMAGE
// set, so that the console it makes has a SYS$SYSTEM holding TYPE.EXE
// (InstallTypeImage). Run without it, the same oracles hold the Go
// handler to VMS. "GOVAX_TYPE_IMAGE=1 go test ./internal/console" runs
// every console test so.
func TestTypeImageOracles(t *testing.T) {
	testproc.Parallel(t)

	for name, oracle := range map[string]func(*testing.T){
		"sel139":  TestSel139Probe,
		"bat98":   TestBat98Probe,
		"idx88c":  TestIdx88CConvertOracle,
		"idx88d":  TestIdx88DOracle,
		"probe50": console.TestProbe50FOracle,
		// The default directory on the host: TYPE of a host file not
		// there, of SYS$INPUT, and of a logical name DCL's OPEN defined
		// (docs/planning/PHASE-156 - host file system library.md,
		// subtask 6).
		"probe50i": console.TestProbe50IOracle,
		"probe50v": console.TestProbe50VOracle,
		"prot93":  console.TestProt93UtilitiesOracle,
	} {
		t.Run(name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			// The child is this subtest's alone, so its environment is too.
			if err := os.Setenv(console.TypeImageEnv, "1"); err != nil {
				t.Fatal(err)
			}

			oracle(t)
		})
	}
}
