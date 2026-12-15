package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/uaf"
)

// asGovaxVariable, set in a process's environment, makes the test binary
// govax itself (TestMain): the variable's value is govax's arguments, a
// JSON array of strings. The authorization and queue files are
// still the temporary ones TestMain makes, there is no system volume,
// and the root is the home directory.
const asGovaxVariable = "GOVAX_TEST_AS_GOVAX"

// asGovaxSettingsVariable, set beside asGovaxVariable, gives the run
// configuration keys and their values, a JSON object, set for that run
// only (settings.SetDefault, never saved in a profile): withSettings
// sets it.
const asGovaxSettingsVariable = "GOVAX_TEST_SETTINGS"

// withSettings gives cmd, an asGovax command, the configuration keys
// and values in values for its run only.
func withSettings(t *testing.T, cmd *exec.Cmd, values map[string]string) *exec.Cmd {
	t.Helper()

	encoded, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}

	cmd.Env = append(cmd.Env, asGovaxSettingsVariable+"="+string(encoded))

	return cmd
}

// logoutShutsDown gives cmd, an asGovax command, the configuration
// that lets the console's LOGOUT shut a multiuser system down
// (dclshell.LogoutShutdownSetting).
func logoutShutsDown(t *testing.T, cmd *exec.Cmd) *exec.Cmd {
	t.Helper()

	return withSettings(t, cmd, map[string]string{dclshell.LogoutShutdownSetting: "true"})
}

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

// withAuthorization gives cmd, an asGovax command, an authorization file
// of the test's own, written first with SYSTEM's record changed by
// change: the run uses it in place of the temporary one TestMain makes.
func withAuthorization(t *testing.T, cmd *exec.Cmd, change func(r *uaf.Record)) *exec.Cmd {
	t.Helper()

	path := filepath.Join(t.TempDir(), "sysuaf.json")

	f := uaf.Default()
	if r, ok := f.Find("SYSTEM"); ok {
		change(r)
	}

	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}

	return withSettings(t, cmd, map[string]string{"vax.authorization.file": path})
}
