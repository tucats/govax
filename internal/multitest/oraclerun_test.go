package multitest_test

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// oracleRun runs an oracle's script, its probe's scripts typed as one, at
// a fresh system booted with opts, and gives back its Result: at a
// driven console (consoleOracleRun), or through a browser at the web
// terminal (browserOracleRun, Phase 184's subtask 6).
type oracleRun func(t *testing.T, opts multitest.Options, script string) *termscript.Result

// consoleOracleRun runs the script at the system's driven console, where
// SYSTEM is logged in as the boot leaves it.
func consoleOracleRun(t *testing.T, opts multitest.Options, script string) *termscript.Result {
	t.Helper()

	opts.DrivenConsole = true

	return multitest.New(t, opts).RunScript(script)
}

// browserOracleRun runs the script through a browser at the system's web
// terminal, at 80 by 24: SYSTEM logged in first, in a session of its own,
// so the script and its capture are the console's. The test skips
// without a browser.
func browserOracleRun(t *testing.T, opts multitest.Options, script string) *termscript.Result {
	t.Helper()

	bs := newBrowserSession(t, opts, 80, 24)
	bs.login(t, "SYSTEM")

	return bs.run(t, t.Name()+".script", script)
}

// The EDT probes through the browser: each oracle's scripts typed at the
// page as key events, held to VMS's captures as at the console, with the
// same differences.

func TestBrowserEDT166Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runEDTOracle(t, edtOracle{
		dir:     filepath.Join("..", "..", "testdata", "edt166"),
		scripts: edt166Scripts,
		theirs:  edt166Theirs,
		recover: edt166Recover,
		run:     browserOracleRun,
	})
}

func TestBrowserEDT167Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runEDTOracle(t, edtOracle{
		dir:     filepath.Join("..", "..", "testdata", "edt167"),
		scripts: edt167Scripts,
		theirs:  edt167Theirs,
		skip:    edt167Skip,
		run:     browserOracleRun,
	})
}

func TestBrowserEDT168Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runEDTOracle(t, edtOracle{
		dir:     filepath.Join("..", "..", "testdata", "edt168"),
		scripts: edt168Scripts,
		theirs:  edt168Theirs,
		skip:    edt168Skip,
		unset:   edt168Unset,
		run:     browserOracleRun,
	})
}

func TestBrowserEDT169Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	edt169Oracle(t, browserOracleRun)
}

func TestBrowserEDT170Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	edt170Oracle(t, browserOracleRun)
}

func TestBrowserEDT171Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	edt171Oracle(t, browserOracleRun)
}
