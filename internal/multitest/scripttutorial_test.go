package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// scriptTutorial holds the scripts of USERS-GUIDE.md's chapter 14,
// "Terminal scripts", whose tutorial quotes their runs.
var scriptTutorial = filepath.Join("..", "..", "testdata", "script176")

// tutorialRuns says what the chapter says each tutorial script does at
// govax's console: how many failures it ends with, how its cases end
// (termscript.CaseCounts's words, "" for a script without cases), and
// lines of its capture that the chapter quotes, which must be in the
// capture as they are written here, one after another.
var tutorialRuns = []struct {
	script   string
	failures int
	cases    string
	excerpt  string
}{
	{
		script: "first.script",
		excerpt: `# 3 SYNC "<NUL>$ " TIMEOUT 60
# 4 TYPE "WRITE SYS$OUTPUT ""HELLO FROM A SCRIPT"""
| WRITE SYS$OUTPUT "HELLO FROM A SCRIPT"
| <CR>HELLO FROM A SCRIPT
: <CR><NUL>$<SP>
# 5 SYNC "<NUL>$ "
# 6 EXPECT "HELLO FROM A SCRIPT"
# script first.script ended, 0 failures
`,
	},
	{
		script:   "cases.script",
		failures: 1,
		cases:    "2 cases: 1 passed, 1 failed",
		excerpt: `# 12 CASE A02 "a symbol that was never set"
# 13 TYPE "SHOW SYMBOL NOSUCH"
| SHOW SYMBOL NOSUCH
| <CR>%DCL-W-UNDSYM, undefined symbol - check validity and spelling
: <CR><NUL>$<SP>
# 14 SYNC "<NUL>$ "
# 15 EXPECT "NOSUCH = "
# FAILED at line 15: "NOSUCH = " not in the output
# 16 END CASE A02 failed
# case A02 failed with no operator at a keyboard to put things right, so the script stops
# script cases.script ended, 1 failure
# 2 cases: 1 passed, 1 failed
`,
	},
	{
		script: "procedures.script",
		cases:  "2 cases: 2 passed",
		excerpt: `# 15 SHOW_SYMBOL "COUNT" "3"
# 15.1 DCL "SHOW SYMBOL COUNT"
# 15.1.1 TYPE "SHOW SYMBOL COUNT"
| SHOW SYMBOL COUNT
| <CR>  COUNT = 3   Hex = 00000003  Octal = 00000000003
: <CR><NUL>$<SP>
# 15.1.2 SYNC "<NUL>$ " TIMEOUT 60
# 15.2 EXPECT "COUNT = 3"
`,
	},
	{
		script:   "probe.script",
		failures: 1,
		cases:    "4 cases: 3 passed, 1 recovered",
		excerpt: `# 41 CASE P03 "a wait that fails, and the recovery"
# 42 TYPE "WAIT 00:01:00"
| WAIT 00:01:00
# 43 SYNC "<NUL>$ " TIMEOUT 2
# FAILED at line 43: the session was not waiting for input within 2 seconds
# 25 RECOVER
# 26 DCL_INTERRUPT
# 26.1 KEY CTRL/Y
: <CR>
: <ESC>7<ESC>[7m Interrupt <ESC>[m
| <ESC>8
|
: <NUL>$<SP>
# 26.2 SYNC "<NUL>$ " TIMEOUT 60
# 27 END RECOVER
# 44 END CASE P03 recovered
# 46 CASE P04 "the case after a recovery runs"
`,
	},
}

// TestScriptTutorial runs the tutorial's scripts at a fresh govax each and
// checks what the chapter says of them, so a change to govax or to the
// scripts that makes the chapter wrong fails here. Each runs in a
// process of its own (a CREATE at the console makes a host file in the
// directory govax runs in) and a directory of its own.
func TestScriptTutorial(t *testing.T) {
	testproc.Parallel(t)

	for _, run := range tutorialRuns {
		t.Run(strings.TrimSuffix(run.script, ".script"), func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			path, err := filepath.Abs(filepath.Join(scriptTutorial, run.script))
			if err != nil {
				t.Fatal(err)
			}

			t.Chdir(t.TempDir())

			s := multitest.New(t, multitest.Options{DrivenConsole: true})
			r := s.RunScriptFile(path, termscript.Selection{})

			if len(r.Failures) != run.failures {
				t.Errorf("%d failures, want %d: %v", len(r.Failures), run.failures, r.Failures)
			}

			if got := termscript.CaseCounts(r.Cases); got != run.cases {
				t.Errorf("cases %q, want %q", got, run.cases)
			}

			if !strings.Contains(r.Capture, run.excerpt) {
				t.Errorf("the capture doesn't hold the chapter's excerpt:\n%s\ncapture:\n%s", run.excerpt, r.Capture)
			}
		})
	}
}

// TestScriptTutorialCheck holds the chapter's --check examples: the
// procedures script expands to 29 statements without a warning, and
// warn.script's third line is warned of.
func TestScriptTutorialCheck(t *testing.T) {
	t.Parallel()

	load := func(name string) *termscript.Script {
		t.Helper()

		path := filepath.Join(scriptTutorial, name)

		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		sc, err := termscript.ParseWith(path, string(src), termscript.LoadOptions{Target: termscript.TargetVMS})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		return sc
	}

	if sc := load("procedures.script"); len(sc.Statements) != 29 || len(sc.Warnings()) != 0 {
		t.Errorf("procedures.script: %d statements and %d warnings, want 29 and 0", len(sc.Statements), len(sc.Warnings()))
	}

	w := load("warn.script").Warnings()
	if len(w) != 1 || w[0].Label != "3" || !strings.Contains(w[0].Reason, "SYNC waits for \"$ \", which is in the keys typed before it") {
		t.Errorf("warn.script's warnings are %v, want the one on line 3", w)
	}
}
