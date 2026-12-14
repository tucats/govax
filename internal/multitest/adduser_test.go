package multitest_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestAddUserPasswordRows: ADDUSER.COM's password prompts, at a driven
// terminal, each on a row of its own. Such a terminal echoes nothing of
// a read without echo, its Return included, as VMS's does, so the
// procedure ends each row itself.
func TestAddUserPasswordRows(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true})

	// The system has no system volume: ADDUSER.COM, govax's own, is put
	// on DUA1.
	data, err := fs.ReadFile(bootdata.FS, "adduser.com")
	if err != nil {
		t.Fatal(err)
	}

	s.WriteFile("DUA1:[000000]ADDUSER.COM", strings.Split(strings.TrimRight(string(data), "\n"), "\n")...)

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("@DUA1:[000000]ADDUSER", "mary", "Mary Cole", "", "5", "secret01", "secret01", "", "", "1")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	// SET TERMINAL/NOECHO and /ECHO send ESC > (the keypad numeric), as
	// VMS's did at a VT100 (Phase 178); it takes no column.
	got := strings.ReplaceAll(op.Transcript(), "\x1b>", "")

	if want := "Password (Return for none): \nPassword again: \nHome device"; !strings.Contains(got, want) {
		t.Errorf("ADDUSER's transcript has no %q:\n%s", want, got)
	}

	if strings.Contains(strings.ToLower(got), "secret01") {
		t.Errorf("the password was shown:\n%s", got)
	}
}
