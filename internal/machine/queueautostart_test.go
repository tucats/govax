package machine

import (
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"

	"github.com/tucats/govax/internal/corevms"
)

// TestQueueAutostartSetting: vax.queue.autostart is on unless it is set
// false, and the session's queue manager gets it.
func TestQueueAutostartSetting(t *testing.T) {
	withSettings(t, map[string]string{corevms.QueueAutostartSetting: "true"})
	_ = settings.Delete(corevms.QueueAutostartSetting)

	if !queueAutostart() {
		t.Error("unset: autostart off, want on")
	}

	withSettings(t, map[string]string{corevms.QueueAutostartSetting: "false"})

	if queueAutostart() {
		t.Error("false: autostart on")
	}

	m := corevms.NewQueueManager("")
	m.SetAutostart(queueAutostart())

	if m.Autostart() {
		t.Error("the manager has autostart with the key false")
	}

	withSettings(t, map[string]string{corevms.QueueAutostartSetting: "true"})

	if !queueAutostart() {
		t.Error("true: autostart off")
	}
}
