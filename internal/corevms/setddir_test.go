package corevms

import (
	"testing"

	"github.com/tucats/govax/internal/rms"
)

// TestSetddir: $SETDDIR gives the default directory, its length, or both,
// and makes a new one the default, the old one given back; a new one that
// isn't a directory alone is RMS$_DIR, and an argument it can't reach
// RMS$_IAL, nothing changed either way.
func TestSetddir(t *testing.T) {
	env, _ := fixture()
	env.UseSession(rms.NewSession(env.Mounts))
	a := newArena(t, env)

	// current reads the directory the cur-dir buffer and the length word
	// were given.
	current := func(buf, length uint32) string {
		t.Helper()

		s, err := loadString(env, buf, int(wordAt(t, env, length)))
		if err != nil {
			t.Fatal(err)
		}

		return s
	}

	if err := env.Session.SetDefault("[USER]"); err != nil {
		t.Fatal(err)
	}

	cur, buf := a.outDesc(64)
	length := a.alloc(2)

	wantR0(t, callLNM(t, env, serviceSysSetddir, 0, length, cur), rmsNormal)

	if got := current(buf, length); got != "[USER]" {
		t.Errorf("current directory %q, want [USER]", got)
	}

	// A new directory: the old one is given back.
	wantR0(t, callLNM(t, env, serviceSysSetddir, a.desc("[USER.WORK]"), length, cur), rmsNormal)

	if got, now := current(buf, length), env.Session.DefaultDirectory(); got != "[USER]" || now != "[USER.WORK]" {
		t.Errorf("given back %q, now %q; want [USER], [USER.WORK]", got, now)
	}

	// The length alone, and nothing at all.
	putWord(t, env, length, 0)
	wantR0(t, callLNM(t, env, serviceSysSetddir, 0, length), rmsNormal)

	if got := wordAt(t, env, length); got != uint16(len("[USER.WORK]")) {
		t.Errorf("length %d, want %d", got, len("[USER.WORK]"))
	}

	wantR0(t, callLNM(t, env, serviceSysSetddir), rmsNormal)

	// A device or a file name isn't a directory alone.
	for _, bad := range []string{"DUA0:[X]", "[X]A.TXT", "X", ""} {
		wantR0(t, callLNM(t, env, serviceSysSetddir, a.desc(bad)), rmsDIR)
	}

	wantR0(t, callLNM(t, env, serviceSysSetddir, badAddr), rmsIAL)
	wantR0(t, callLNM(t, env, serviceSysSetddir, 0, badAddr), rmsIAL)

	if now := env.Session.DefaultDirectory(); now != "[USER.WORK]" {
		t.Errorf("a failed call changed the default to %q", now)
	}
}
