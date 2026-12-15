package corevms

import "testing"

// TestRemoteOriginInherited: a detached process's new job takes its
// creator's origin, remote or local (docs/planning/PHASE-186 - host
// lockdown.md, D.2), and a subprocess shares its job's.
func TestRemoteOriginInherited(t *testing.T) {
	env, _, _, _ := qioFixture(t, "")

	if env.RemoteOrigin() {
		t.Fatal("process 1 is remote")
	}

	for _, remote := range []bool{false, true} {
		env.Process.Job.remote = remote

		child, err := env.newDetachedProcess(nil, true)
		if err != nil {
			t.Fatal(err)
		}

		if child.Process.Job == env.Process.Job {
			t.Fatal("a detached process shares its creator's job")
		}

		if child.RemoteOrigin() != remote {
			t.Errorf("creator remote %v: the detached process's job remote %v", remote, child.RemoteOrigin())
		}
	}
}
