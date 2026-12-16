package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSecurity1FConfig: in a multiuser system, F$CONFIG needs SYSPRV
// unless the configuration says otherwise (docs/SECURITY.md, finding
// S1-10). With vax.sysprv.fconfig not given, ALICE, a remote user
// without SYSPRV, is refused, and the operator, SYSTEM, is answered;
// given false, as the operator may choose, ALICE is answered too.
func TestSecurity1FConfig(t *testing.T) {
	testproc.Parallel(t)

	for _, c := range []struct {
		name    string
		key     map[string]string
		refused bool
	}{
		{name: "default", refused: true},
		{name: "false", key: map[string]string{corevms.FConfigSYSPRVSetting: "false"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			s := multitest.New(t, multitest.Options{System: true, Homes: true,
				Accounts: []corevms.UserAccount{alice}, Settings: c.key})

			op, err := s.LoginConsole("SYSTEM")
			if err != nil {
				t.Fatal(err)
			}

			remote, err := s.Login("ALICE")
			if err != nil {
				t.Fatal(err)
			}

			const read = `WRITE SYS$OUTPUT "Q=", F$CONFIG("vax.process.quantum")`

			remote.Type("SET NOON", read, "LOGOUT")
			op.Type("WAIT 0:00:01", read, "LOGOUT")

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s\n%s", err, remote.Transcript(), op.Transcript())
			}

			got := security1Output(remote.Transcript(), read)
			if refused := strings.Contains(got, "NOPRIV"); refused != c.refused {
				t.Errorf("ALICE's F$CONFIG refused %v, want %v:\n%s", refused, c.refused, remote.Transcript())
			}

			if !c.refused && !strings.Contains(got, "Q=100000") {
				t.Errorf("ALICE's F$CONFIG wasn't answered:\n%s", remote.Transcript())
			}

			if got := security1Output(op.Transcript(), read); !strings.Contains(got, "Q=100000") {
				t.Errorf("the operator's F$CONFIG wasn't answered:\n%s", op.Transcript())
			}
		})
	}
}
