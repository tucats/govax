package dclcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestCopyQuotedHostList: COPY's input may be a list of quoted host
// files, their names kept as typed, each copied to an output that takes
// its name, as a list of VMS files is.
func TestCopyQuotedHostList(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for name, text := range map[string]string{"Notes.txt": "notes\n", "report.txt": "report\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[QL]", "SET DEFAULT SYS$SYSDEVICE:[QL]")

	a, b := filepath.Join(dir, "Notes.txt"), filepath.Join(dir, "report.txt")
	got := s.Run(`COPY/LOG "` + a + `","` + b + `" []`)
	want := `%COPY-S-COPIED, "` + a + `" copied to DUA0:[QL]NOTES.TXT;1` + "\n" +
		`%COPY-S-COPIED, "` + b + `" copied to DUA0:[QL]REPORT.TXT;1` + "\n" +
		"%COPY-S-NEWFILES, 2 files created\n"
	if got != want {
		t.Errorf("COPY/LOG of a quoted list\n%s\nwant\n%s", got, want)
	}

	if got := s.Run("TYPE NOTES.TXT,REPORT.TXT"); !strings.Contains(got, "notes\n") || !strings.Contains(got, "report\n") {
		t.Errorf("TYPE NOTES.TXT,REPORT.TXT\n%s", got)
	}
}
