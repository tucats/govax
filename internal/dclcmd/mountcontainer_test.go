package dclcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// withoutOPCOM is text with OPCOM's messages taken out: the console is
// an operator, and sees each attach and detach.
func withoutOPCOM(text string) string {
	var kept []string

	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.Contains(lines[i], "%%%%%%%%%%%  OPCOM") {
			for i < len(lines) && lines[i] != "" {
				i++
			}

			continue
		}

		kept = append(kept, lines[i])
	}

	return strings.Join(kept, "\n")
}

// TestMountContainer: MOUNT/CONTAINER attaches the container for the
// mount, the label checked only when given, and DISMOUNT takes it out;
// a failed mount takes it out too (docs/planning/PHASE-191 - containers
// and devices.md, Decision 3).
func TestMountContainer(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	path := filepath.Join(t.TempDir(), "four.dsk")

	if err := damage.BuildSample(path, "FOUR"); err != nil {
		t.Fatal(err)
	}

	for _, label := range []string{"", " FOUR", ` "FOUR "`} {
		line := `MOUNT/CONTAINER="` + path + `" DUA4:` + label

		if got := s.Run(line); !strings.Contains(got, "%MOUNT-I-MOUNTED, FOUR mounted on _") {
			t.Errorf("%s:\n%s", line, got)
		}

		if a, ok := s.Console.Mounts.AttachmentOf("DUA4"); !ok || a.Kind != rms.AttachForMount {
			t.Errorf("%s: DUA4's attachment %+v, %v", line, a, ok)
		}

		if got := s.Run("DISMOUNT/UNLOAD DUA4:"); got != "" {
			t.Errorf("DISMOUNT/UNLOAD DUA4:\n%s", got)
		}

		if _, ok := s.Console.Mounts.AttachmentOf("DUA4"); ok {
			t.Errorf("%s: DUA4's container stayed after DISMOUNT", line)
		}
	}

	got := s.Run(`MOUNT/CONTAINER="` + path + `" DUA4: WRONG`)
	if !strings.HasPrefix(got, "%MOUNT-F-INCVOLLABEL, incorrect volume label\n-MOUNT-I-VOLIDENT, label = 'FOUR        '") {
		t.Errorf("MOUNT/CONTAINER DUA4: WRONG:\n%s", got)
	}

	if _, ok := s.Console.Mounts.AttachmentOf("DUA4"); ok {
		t.Errorf("DUA4's container stayed after a failed mount")
	}

	// A drive that holds a container refuses another.
	got = s.Run(`MOUNT/CONTAINER="` + path + `" DUA2: FOUR`)
	if !strings.HasPrefix(got, "%MOUNT-F-DRIVEFULL, _") || !strings.Contains(got, "DUA2: holds container \"") {
		t.Errorf("MOUNT/CONTAINER of a full drive:\n%s", got)
	}

	// A container that isn't there.
	missing := filepath.Join(t.TempDir(), "missing.dsk")

	got = s.Run(`MOUNT/CONTAINER="` + missing + `" DUA5:`)
	if !strings.HasPrefix(got, `%MOUNT-F-OPENIN, error opening "`+missing+`" as input`+"\n-RMS-E-FNF, file not found") {
		t.Errorf("MOUNT/CONTAINER of a missing file:\n%s", got)
	}

	// /NOUNLOAD is taken too, and a standing attachment stays.
	s.Quietly("MOUNT/NOLOG DUA2: SCR191")

	if got := s.Run("DISMOUNT/NOUNLOAD DUA2:"); got != "" {
		t.Errorf("DISMOUNT/NOUNLOAD DUA2:\n%s", got)
	}

	if _, ok := s.Console.Mounts.AttachmentOf("DUA2"); !ok {
		t.Errorf("DUA2's container went with DISMOUNT/NOUNLOAD")
	}
}

// TestMountContainerList: with containers.json, MOUNT/CONTAINER takes
// only the names it lists.
func TestMountContainerList(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	path := filepath.Join(root, "five.dsk")

	if err := damage.BuildSample(path, "FIVE"); err != nil {
		t.Fatal(err)
	}

	list := `{"five": "five.dsk"}`
	if err := os.WriteFile(filepath.Join(root, "containers.json"), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)
	s.Console.HostRoot = root

	got := withoutOPCOM(s.Run(`MOUNT/CONTAINER="` + path + `" DUA5:`))
	if !strings.HasPrefix(got, `%MOUNT-F-NOTLISTED, no container called `+path+` is in the container list`) {
		t.Errorf("MOUNT/CONTAINER of a path:\n%s", got)
	}

	got = withoutOPCOM(s.Run(`MOUNT/CONTAINER=FIVE DUA5: FIVE`))
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, FIVE mounted on _") {
		t.Errorf("MOUNT/CONTAINER=FIVE:\n%s", got)
	}
}
