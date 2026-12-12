package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

// asGovaxVariable, set in a process's environment, makes the test binary
// govax itself (TestMain): the variable's value is govax's arguments, a
// JSON array of strings. The authorization and queue files are
// still the temporary ones TestMain makes, there is no system volume,
// and the root is the home directory.
const asGovaxVariable = "GOVAX_TEST_AS_GOVAX"

// asGovax returns a command that runs this test binary as govax with
// args, in a home directory of its own, so that no profile or history of
// the user's is read or written.
func asGovax(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()

	return asGovaxAt(t, t.TempDir(), "", args...)
}

// asGovaxAt is asGovax with the home directory given, so that two runs
// share their history files, and dir, if not "", as the working
// directory, where host files named without a directory are.
func asGovaxAt(t *testing.T, home, dir string, args ...string) *exec.Cmd {
	t.Helper()

	cmd := exec.Command(os.Args[0])
	encoded, err := json.Marshal(append([]string{}, args...))
	if err != nil {
		t.Fatal(err)
	}

	cmd.Env = append(os.Environ(), "HOME="+home, "TMPDIR="+home, asGovaxVariable+"="+string(encoded))
	cmd.Dir = dir

	return cmd
}
