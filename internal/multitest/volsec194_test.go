package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The security review of SET VOLUME and the volume's profile
// (docs/planning/PHASE-194 - SET VOLUME.md, subtask 10): what a user at a
// remote terminal, as an SSH or web user logs in, can change of a
// volume, and that a volume's protection can't shut out its owner or
// govax's own work. The rest of the review is rms's: a label changed
// under held record locks (TestRecordLock_labelChanged) and a damaged
// SECURITY.SYS (TestVolumeProfileDamaged).

// volSecSystem is a system with ALICE (no privilege) and VERA (VOLPRO
// authorized, no SYSNAM), both in group 200, and a scratch volume, ONE,
// attached to DUA3 and mounted /SYSTEM by SYSTEM at the console.
func volSecSystem(t *testing.T) *multitest.System {
	t.Helper()

	vera := corevms.UserAccount{Name: "VERA", UIC: 0o200<<16 | 0o5, Privileges: privilegeMask(t, "VOLPRO")}
	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice, vera}})

	attach(t, s, "DUA3", filepath.Join(secDir(t), "one.dsk"))

	if out := s.Dispatch("MOUNT/SYSTEM DUA3: ONE"); !strings.Contains(out, "MOUNTED") {
		t.Fatalf("MOUNT/SYSTEM DUA3: ONE: %s", out)
	}

	return s
}

// volSecExpect checks that each command's output on l contains its
// expected text.
func volSecExpect(t *testing.T, l *multitest.Line, want map[string]string) {
	t.Helper()

	for command, text := range want {
		if out := after(l.Transcript(), command); !strings.Contains(out, text) {
			t.Errorf("$ %s\n%s\nwant %q", command, out, text)
		}
	}
}

// TestVolumeSecurity194Remote: at a remote terminal, SET VOLUME and SET
// SECURITY/CLASS=VOLUME change no volume the user neither owns nor
// controls. ALICE is refused each, on ONE and on DUA1, the users' homes:
// SET VOLUME's NOTSET over RMS$_PRV, SET SECURITY's NOPRIV, and
// /ACCESSED's NOOPER before either. VERA's VOLPRO doesn't reach ONE,
// mounted /SYSTEM, without SYSNAM (VMS 7.1's E04), and never SET VOLUME.
// Every home block and profile is as it was.
func TestVolumeSecurity194Remote(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := volSecSystem(t)

	homes := map[string]string{}
	for _, d := range []string{"DUA1", "DUA3"} {
		home, err := s.C.RTL.Mounts.VolumeHomeBlock(d)
		if err != nil {
			t.Fatal(err)
		}

		homes[d] = home.VolumeName
	}

	before3, _ := s.C.RTL.Mounts.VolumeHomeBlock("DUA3")

	a := secLogin(t, s, "ALICE")
	v := secLogin(t, s, "VERA", "VOLPRO")

	notset := "%SET-E-NOTSET, error modifying _DUA"
	nopriv := "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation"
	aliceWants := map[string]string{
		"SET VOLUME/EXTENSION=7 DUA3:":                                     notset,
		"SET VOLUME/LABEL=MINE DUA1:":                                      notset,
		"SET VOLUME/PROTECTION=(W:RWCD) DUA1:":                             notset,
		"SET VOLUME/OWNER_UIC=[200,1] DUA3:":                               notset,
		"SET VOLUME/ACCESSED=4 DUA3:":                                      "%SYSTEM-F-NOOPER, operation requires OPER privilege",
		"SET SECURITY/CLASS=VOLUME/PROTECTION=(W:RWCD) DUA1:":              nopriv,
		"SET SECURITY/CLASS=VOLUME/OWNER_UIC=[200,1] DUA3:":                nopriv,
		"SET SECURITY/CLASS=VOLUME/ACL=(IDENT=ALICE,ACCESS=CONTROL) DUA3:": nopriv,
	}

	veraWants := map[string]string{
		"SET VOLUME/EXTENSION=7 DUA3:":                        notset,
		"SET VOLUME/LABEL=MINE DUA1:":                         notset,
		"SET VOLUME/PROTECTION=(W:RWCD) DUA3:":                notset,
		"SET SECURITY/CLASS=VOLUME/PROTECTION=(W:RWCD) DUA3:": nopriv,
	}

	for command := range aliceWants {
		a.Type(command)
	}

	for command := range veraWants {
		v.Type(command)
	}

	a.Type(`WRITE SYS$OUTPUT "DONE"`)
	v.Type(`WRITE SYS$OUTPUT "DONE"`)
	runUntil(t, s, "DONE\n", a, v)
	runUntil(t, s, "DONE\n", v, a)

	volSecExpect(t, a, aliceWants)
	volSecExpect(t, v, veraWants)

	for d, label := range homes {
		home, _ := s.C.RTL.Mounts.VolumeHomeBlock(d)
		if home.VolumeName != label {
			t.Errorf("%s's label is %q after the remote commands, want %q", d, home.VolumeName, label)
		}
	}

	after3, _ := s.C.RTL.Mounts.VolumeHomeBlock("DUA3")
	if after3.DefaultExtendSize != before3.DefaultExtendSize || after3.Protection != before3.Protection ||
		after3.VolumeOwner != before3.VolumeOwner || after3.WindowSize != before3.WindowSize {
		t.Errorf("DUA3's home block changed: %+v, was %+v", after3, before3)
	}

	if p, has, _ := s.C.RTL.Mounts.VolumeSecurity("DUA3"); has && len(p.ACL()) != 0 {
		t.Errorf("DUA3's profile has an ACL after the remote commands: % x", p.ACL())
	}
}

// TestVolumeSecurity194Lockout: a volume's protection can't shut out its
// owner, who may always change it, nor govax's own work. ALICE, given
// ONE, takes every access from every category, her own too: she can make
// nothing on it, but SET VOLUME puts the protection back, and then she
// can. With the protection of DUA1, the users' homes, narrowed to R for
// everyone, a user who logs in afterwards can make no file in her own
// directory, but logs in, and SYSTEM, whose BYPASS is govax's own
// work's, still makes files there and puts the protection back.
func TestVolumeSecurity194Lockout(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := volSecSystem(t)

	for _, command := range []string{"SET VOLUME/OWNER_UIC=[200,1] DUA3:", "SET VOLUME/PROTECTION=(S:R,O:R,G:R,W:R) DUA1:"} {
		if out := s.Dispatch(command); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", command, out)
		}
	}

	a := secLogin(t, s, "ALICE")
	a.Type(
		"SET VOLUME/PROTECTION=(S,O,G,W) DUA3:",
		"CREATE/DIRECTORY DUA3:[SHUT]",
		"SET VOLUME/PROTECTION=(S:RWCD,O:RWCD,G:RWCD,W:RWCD) DUA3:",
		"CREATE/DIRECTORY DUA3:[OPEN]",
		"CREATE/DIRECTORY/LOG DUA3:[OPEN.SUB]",
		"CREATE SYS$LOGIN:NARROWED.TXT",
		"SET VOLUME/PROTECTION=(W:RWCD) DUA1:",
		`WRITE SYS$OUTPUT "DONE"`)
	runUntil(t, s, "DONE\n", a)

	volSecExpect(t, a, map[string]string{
		"CREATE/DIRECTORY DUA3:[SHUT]":         "%CREATE-E-DIRNOTCRE, DUA3:[SHUT] directory file not created",
		"CREATE/DIRECTORY/LOG DUA3:[OPEN.SUB]": "%CREATE-I-CREATED, DUA3:[OPEN.SUB] created",
		"CREATE SYS$LOGIN:NARROWED.TXT":        "-RMS-E-PRV, insufficient privilege or file protection violation",
		"SET VOLUME/PROTECTION=(W:RWCD) DUA1:": "%SET-E-NOTSET, error modifying _DUA1:",
	})

	for _, command := range []string{"SET VOLUME/PROTECTION=(S,O,G,W) DUA3:", "SET VOLUME/PROTECTION=(S:RWCD,O:RWCD,G:RWCD,W:RWCD) DUA3:", "CREATE/DIRECTORY DUA3:[OPEN]"} {
		if out := after(a.Transcript(), command); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Errorf("$ %s\n%s", command, out)
		}
	}

	// SYSTEM, at the console, still makes a directory on DUA1, then puts
	// its protection back.
	for _, command := range []string{"CREATE/DIRECTORY DUA1:[V194]", "SET VOLUME/PROTECTION=(S:RWCD,O:RWCD,G:RWCD,W:RWCD) DUA1:"} {
		if out := s.Dispatch(command); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Errorf("SYSTEM's %s: %s", command, out)
		}
	}

	a.Type("CREATE SYS$LOGIN:WIDENED.TXT", "\x1a", `WRITE SYS$OUTPUT "AGAIN"`)
	runUntil(t, s, "AGAIN\n", a)

	if out := after(a.Transcript(), "CREATE SYS$LOGIN:WIDENED.TXT"); strings.Contains(out, "-E-") {
		t.Errorf("ALICE's CREATE after the protection was put back:\n%s", out)
	}
}
