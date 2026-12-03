package console

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestParseTimeSessionWords: the file selection qualifiers' BOOT and
// LOGIN, alone and with a delta, are the system's boot time and the
// process's login time; F$CVTIME's words still parse, and a word that
// only starts with BOOT is no time.
func TestParseTimeSessionWords(t *testing.T) {
	t.Parallel()

	c, _ := newTestConsole(t)

	boot, login := c.RTL.BootTime, c.RTL.Process.LoginTime
	hour := uint64(3600 * vmsdef.TicksPerSecond)

	for text, want := range map[string]uint64{
		"BOOT":        boot,
		"boot":        boot,
		"LOGIN":       login,
		"BOOT+1:00":   boot + hour,
		"LOGIN-1:00":  login - hour,
		"LOGIN+1-0:0": login + 24*hour,
	} {
		if got, ok := c.ParseTime(text); !ok || got != want {
			t.Errorf("%s: %d, %v, want %d", text, got, ok, want)
		}
	}

	if _, ok := c.ParseTime("TODAY"); !ok {
		t.Error("TODAY: not a time")
	}

	for _, text := range []string{"BOOTS", "BOOT+", "LOGIN+SOON"} {
		if _, ok := c.ParseTime(text); ok {
			t.Errorf("%s: a time", text)
		}
	}
}

// TestSelectionQualifiersDates: BACKUP's input file-selection qualifiers
// read through the shared binding: BACKUP's default date is /MODIFIED,
// one date kind is taken, and two are BADQUALIFIERCOMBO.
func TestSelectionQualifiersDates(t *testing.T) {
	t.Parallel()

	g := loadEvaxGrammar(t)

	parse := func(line string) (rms.DateKind, error) {
		t.Helper()

		r, err := g.Parse(line)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		cmd, err := backupCommand(r, line)

		return cmd.Selection.Date, err
	}

	for line, want := range map[string]rms.DateKind{
		"BACKUP [A]*.* X.BCK/SAVE_SET":                      rms.DateModified,
		"BACKUP [A]*.*/SINCE=TODAY/EXPIRED X.BCK/SAVE_SET":  rms.DateExpired,
		"BACKUP [A]*.*/BEFORE=TODAY/CREATED X.BCK/SAVE_SET": rms.DateCreated,
		"BACKUP [A]*.*/BACKUP/SINCE=TODAY X.BCK/SAVE_SET":   rms.DateBackup,
	} {
		if got, err := parse(line); err != nil || got != want {
			t.Errorf("%s: %v, %v, want %v", line, got, err, want)
		}
	}

	var vmsErr vmserrors.VMSError
	if _, err := parse("BACKUP [A]*.*/CREATED/MODIFIED X.BCK/SAVE_SET"); !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_BADQUALIFIERCOMBO {
		t.Errorf("/CREATED/MODIFIED: %v, want BADQUALIFIERCOMBO", err)
	}
}
