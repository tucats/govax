package lnm

import "testing"

// TestInnerModes: a view limited to executive mode translates only
// executive- and kernel-mode names, whatever mode a translation asks
// for, while the database itself still sees the outer ones first; the
// view shares the database's tables (docs/planning/PHASE-159 - WHAT
// utility.md, V.9).
func TestInnerModes(t *testing.T) {
	db := NewDatabase(0o1<<16 | 0o4)

	mustDefine(t, db, "LNM$PROCESS_TABLE", "SHR", User, "USER.EXE")
	mustDefine(t, db, "LNM$PROCESS_TABLE", "SHR", Executive, "EXEC.EXE")
	mustDefine(t, db, "LNM$PROCESS_TABLE", "ONLYUSER", Supervisor, "SUPER.EXE")

	view := db.InnerModes(Executive)

	for _, c := range []struct {
		db   *Database
		name string
		want string
	}{
		{db, "SHR", "USER.EXE"},
		{view, "SHR", "EXEC.EXE"},
		{db, "ONLYUSER", "SUPER.EXE"},
	} {
		e, err := c.db.Translate(FileDevName, c.name, User, 0)
		if err != nil || e.Equivalences[0].Value != c.want {
			t.Errorf("%s: %v %v, want %s", c.name, e, err, c.want)
		}
	}

	if _, err := view.Translate(FileDevName, "ONLYUSER", User, 0); err == nil {
		t.Error("the view translated a supervisor-mode name")
	}

	if fs, err := view.TranslateFileSpec("SHR", User); err != nil || len(fs) != 1 || fs[0].Spec != "EXEC.EXE" {
		t.Errorf("the view's TranslateFileSpec: %+v %v", fs, err)
	}

	// A name defined later in the database is in the view too.
	mustDefine(t, db, "LNM$SYSTEM_TABLE", "LATER", Executive, "LATER.EXE")

	if _, err := view.Translate(FileDevName, "LATER", User, 0); err != nil {
		t.Errorf("a later executive-mode name: %v", err)
	}
}
