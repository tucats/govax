package corevms

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/tucats/govax/internal/jobqueue"
)

// TestResumeQueueManagerAutostart: a session's start of the manager
// (ResumeQueueManager) brings each queue back as the last session left it
// with autostart (vax.queue.autostart, govax's default), and stopped
// without it, as VMS's come back after a reboot. A queue that was stopped
// stays stopped either way.
func TestResumeQueueManagerAutostart(t *testing.T) {
	for _, on := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "qman.json")

		// What the last session left: the manager started, RUNNING
		// started, PAUSED paused, IDLE never started.
		if err := jobqueue.Update(path, func(d *jobqueue.Database) error {
			d.StartManager("", time.Unix(0, 0))

			for _, name := range []string{"RUNNING", "PAUSED", "IDLE"} {
				if _, _, err := d.CreateQueue(name, nil); err != nil {
					return err
				}
			}

			if err := d.StartQueue("RUNNING", "GOVAX"); err != nil {
				return err
			}

			if err := d.StartQueue("PAUSED", "GOVAX"); err != nil {
				return err
			}

			return d.PauseQueue("PAUSED")
		}); err != nil {
			t.Fatal(err)
		}

		env, _ := fixture()
		env.System.SetQueueFile(path)
		env.System.QueueManager().SetAutostart(on)

		if err := env.ResumeQueueManager(); err != nil {
			t.Fatalf("autostart %v: %v", on, err)
		}

		if !env.System.QueueManager().Running() {
			t.Fatalf("autostart %v: the manager isn't running", on)
		}

		d, err := jobqueue.Read(path)
		if err != nil {
			t.Fatal(err)
		}

		want := map[string]jobqueue.QueueState{
			"RUNNING": jobqueue.QueueStopped, "PAUSED": jobqueue.QueueStopped, "IDLE": jobqueue.QueueStopped,
		}

		if on {
			want["RUNNING"], want["PAUSED"] = jobqueue.QueueStarted, jobqueue.QueuePaused
		}

		for name, state := range want {
			if got := d.Queue(name).State; got != state {
				t.Errorf("autostart %v: %s came back %s, want %s", on, name, got, state)
			}
		}

		env.System.QueueManager().Close()
	}
}

// TestQueueManagerAutostartNil: a System with no manager has no setting
// to keep, and asking is safe.
func TestQueueManagerAutostartNil(t *testing.T) {
	var m *QueueManager

	m.SetAutostart(true)

	if m.Autostart() {
		t.Error("a nil manager says autostart")
	}
}
