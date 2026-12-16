package multitest_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// scriptCorpus is the corpus of scripts as tests
// (docs/planning/PHASE-176 - script language.md, Decision 14): each
// NAME.script with its expected capture, NAME.capture, and its README
// saying how each capture was checked.
var scriptCorpus = filepath.Join("..", "..", "testdata", "scripts")

// scriptShardSize is how many scripts a shard runs, each at a govax of
// its own.
const scriptShardSize = 8

// TestScriptCorpus runs each script of testdata/scripts at the console of
// a fresh govax and holds its capture to NAME.capture. Adding a test is
// adding the two files. The scripts run in shards, each a subtest in a
// process of its own (internal/testproc), and each script in a directory
// of its own, since a file CREATE makes at the console is a host file in
// the directory govax runs in. A script's failures aren't the test's: a
// script may fail on purpose, and its capture records the failure.
func TestScriptCorpus(t *testing.T) {
	testproc.Parallel(t)

	scripts, err := filepath.Glob(filepath.Join(scriptCorpus, "*.script"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts in %s (%v)", scriptCorpus, err)
	}

	slices.Sort(scripts)

	for shard := range slices.Chunk(scripts, scriptShardSize) {
		t.Run(scriptName(shard[0])+"-"+scriptName(shard[len(shard)-1]), func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			for _, script := range shard {
				t.Run(scriptName(script), func(t *testing.T) {
					path, err := filepath.Abs(script)
					if err != nil {
						t.Fatal(err)
					}

					t.Chdir(t.TempDir())

					s := multitest.New(t, multitest.Options{DrivenConsole: true})
					r := s.RunScriptFile(path, termscript.Selection{})

					multitest.CompareCapture(t, r.Capture, strings.TrimSuffix(path, ".script")+".capture")
				})
			}
		})
	}
}

// scriptName is a script's file name without its directory or type.
func scriptName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".script")
}

// TestBrowserScriptCorpus runs each script of testdata/scripts through a
// browser at a fresh govax's web terminal (Phase 184), SYSTEM logged in
// first in a session of its own, and holds its capture to NAME.capture
// with the console's first output (the boot's message and prompt, which
// the login took) left out of it. Skipped without a browser.
func TestBrowserScriptCorpus(t *testing.T) {
	testproc.Parallel(t)

	scripts, err := filepath.Glob(filepath.Join(scriptCorpus, "*.script"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts in %s (%v)", scriptCorpus, err)
	}

	slices.Sort(scripts)

	for _, script := range scripts {
		t.Run(scriptName(script), func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			path, err := filepath.Abs(script)
			if err != nil {
				t.Fatal(err)
			}

			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			want, err := os.ReadFile(strings.TrimSuffix(path, ".script") + ".capture")
			if err != nil {
				t.Fatal(err)
			}

			t.Chdir(t.TempDir())

			// The scripts work in the host directory above, as the
			// console's run of them does; a browser's session is a
			// remote one, so the host is opened to it
			// (docs/planning/PHASE-186 - host lockdown.md).
			bs := newBrowserSession(t, multitest.Options{
				Settings: map[string]string{corevms.MultiuserHostSetting: "true"}}, 80, 24)
			bs.login(t, "SYSTEM")

			r := bs.run(t, path, string(src))

			if err := termscript.CompareCapture(r.Capture, withoutFirstOutput(string(want))); err != nil {
				t.Errorf("%s: %v", filepath.Base(path), err)
			}
		})
	}
}

// withoutFirstOutput is a corpus capture without the console's output
// before the script's first statement: the lines between its first line,
// "# script NAME started", and its first note.
func withoutFirstOutput(capture string) string {
	lines := strings.Split(strings.ReplaceAll(capture, "\r\n", "\n"), "\n")

	for i := 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "# ") {
			return strings.Join(append(lines[:1:1], lines[i:]...), "\n")
		}
	}

	return capture
}
