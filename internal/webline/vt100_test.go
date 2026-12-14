package webline

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The web terminal's VT100 emulator is JavaScript (static/vt100/,
// docs/planning/PHASE-181 - web emulator core.md). Its tests are
// JavaScript too, in jstest/, run by node's own test runner with no
// packages. These Go tests run them, so "go test ./..." covers the
// emulator wherever node is installed, and skip, saying why, where it
// isn't: the Go suite passes on a machine without node.

// minNodeMajor is the oldest node the tests run under: version 22 runs a
// ".js" file that uses import as a module with no package.json, and has
// node --test.
const minNodeMajor = 22

// nodeVersion matches "node --version"'s answer, such as "v26.13.1".
var nodeVersion = regexp.MustCompile(`^v(\d+)\.`)

// findNode returns the node program the tests run: GOVAX_NODE's, if set,
// or node on PATH. It skips the test when there is none, or when it is
// older than minNodeMajor.
func findNode(t *testing.T) string {
	t.Helper()

	node := os.Getenv("GOVAX_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node isn't installed (or set GOVAX_NODE to its path): the JavaScript tests aren't run")
		}

		node = found
	}

	out, err := exec.Command(node, "--version").Output()
	if err != nil {
		t.Skipf("%s --version failed (%v): the JavaScript tests aren't run", node, err)
	}

	m := nodeVersion.FindStringSubmatch(strings.TrimSpace(string(out)))
	if m == nil {
		t.Skipf("%s --version answered %q: the JavaScript tests aren't run", node, out)
	}

	if major, _ := strconv.Atoi(m[1]); major < minNodeMajor {
		t.Skipf("node %s is older than version %d: the JavaScript tests aren't run",
			strings.TrimSpace(string(out)), minNodeMajor)
	}

	return node
}

// TestVT100Core runs the emulator core's node tests (jstest/*.test.js)
// and fails with node's report if any fails.
func TestVT100Core(t *testing.T) {
	t.Parallel()

	node := findNode(t)

	files, err := filepath.Glob(filepath.Join("jstest", "*.test.js"))
	if err != nil {
		t.Fatal(err)
	}

	if len(files) == 0 {
		t.Fatal("no jstest/*.test.js files")
	}

	args := append([]string{"--test", "--test-reporter=spec"}, files...)

	out, err := exec.Command(node, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("node --test failed (%v):\n%s", err, out)
	}
}

// TestVT100CoreASCII checks that the emulator's files, the page's, and
// their tests are plain ASCII: characters beyond it (table 3-9's line drawing, the
// error character) are written as "\u" escapes, so no editor or
// encoding can change them unseen.
func TestVT100CoreASCII(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("static", "vt100", "*.js"))
	if err != nil {
		t.Fatal(err)
	}

	// The page's own files too (Phase 182), which a browser loads.
	for _, pattern := range []string{"jstest/*.js", "static/*.js", "static/*.html", "static/*.css", "static/*.svg"} {
		more, err := filepath.Glob(filepath.FromSlash(pattern))
		if err != nil {
			t.Fatal(err)
		}

		files = append(files, more...)
	}

	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		for i, b := range data {
			if b >= 0x80 {
				line := 1 + strings.Count(string(data[:i]), "\n")
				t.Errorf("%s:%d: a byte beyond ASCII (0x%02X); write the character as a \\u escape", name, line, b)

				break
			}
		}
	}
}
