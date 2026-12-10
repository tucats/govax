package multitest_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// The Phase 153 oracle (docs/planning/PHASE-153 - password
// expiration.md, subtask 8): the pwd153 probe's login cases, both rounds,
// replayed at govax and held to what VMS 7.1 sent, one SEND at a time, as
// the Phase 150 oracle does (opr150oracle_test.go's opening comment).
//
// On the VAX every case logged in at the console, typing Return, the
// username, and the password; govax's console asks neither, and a
// multiuser govax's console session is the operator's for the system's
// life. So each case is replayed at a session of its own: its first
// three SENDs are the login (System.Login), and VMS's piece for the
// password, what the login wrote, is held to the session's first output,
// to which the line feed VMS echoed for the password's Return is added.
// The rest of the case's SENDs are typed as the driver typed them.
//
// The accounts are made as PWD153.COM and PWD153R2.COM made them, with
// govax's AUTHORIZE. What the clock did on the VAX is done to the record
// just before the case that needs it: P153G's two-minute lifetime has
// passed (G01), and P153D's expiration (D01).
//
// The administrator's cases (S00, X01, J01, K02, K04, P02, Z98, Z99) are
// AUTHORIZE's reports and a batch job's, which the phase's other tests
// hold (authorize's expiry_test.go, TestBatchExpiry); K02's
// /PWDEXPIRED, which K03 needs, is made here.

// pwd153Probe is the probe's directory, from this package's.
var pwd153Probe = filepath.Join("..", "..", "testdata", "pwd153")

// pwd153Masks are the probe's masks, after oracleMasks.
var pwd153Masks = []oracleMask{
	// The VAX's console login's messages, which a session's login has
	// no counterpart of: no license, and the console's own permission.
	{re: regexp.MustCompile(`%LICENSE-I-NOLICENSE[^\n]*\n`), with: ""},
	{re: regexp.MustCompile(`%LOGIN-S-LOGOPRCON[^\n]*\n`), with: ""},
	// The welcome: VMS's own, govax's own.
	{re: regexp.MustCompile(`[ \t]*Welcome to [^\n\x1b]*`), with: "WELCOME"},
	// SYSLOGIN.COM's look at the terminal on the VAX (SET TERMINAL
	// /INQUIRE), which govax's has not.
	{re: regexp.MustCompile(`\x1b\[c\x1b7\x1b\[255;255H\x1b\[6n\x1b8\x1b>`), with: ""},
	// The security audit's OPCOM messages, which AUDIT$SERVER sent the
	// console at each login failure and password change; govax has no
	// security auditing. A message cut by the console's other output
	// leaves lines of it about: those go too.
	{re: regexp.MustCompile(`(?s)\a%{11}  OPCOM .*?(\n\n|$)`), with: ""},
	{re: regexp.MustCompile(`(?m)^ *(Message from user AUDIT|Security alarm|Auditable event|Event time|PID|Process name|Process owner|Username|Terminal name|Image name|Status|Object class name|Object name|User record|Password Date|Original)[ :][^\n]*\n`), with: ""},
	// A day and a time to the minute: the warning's, the last login's.
	{re: regexp.MustCompile(`[A-Z][a-z]+day, +\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d`), with: "Day, dd-mmm-yyyy hh:mm"},
	// VMS ends a record with a carriage return, its line feed starting
	// the next: the logout's line feed hadn't come when the driver
	// logged the next case's marker. govax ends the line with both.
	{re: regexp.MustCompile(`(logged out at [^\n]*)\n$`), with: "$1"},
}

// pwd153Differences are the pieces govax sends otherwise than VMS 7.1
// did, by case and SEND ("E01#1" is the login's), and why: the run's, and
// govax's (DEVIATIONS.md's Phase 153 entry).
var pwd153Differences = map[string]string{
	// The run's.
	"M01#5": "the VAX's console was 132 columns wide (an LA36's, opr150's T04#1); the replay's session is 80, so INVPWDLEN's line wraps",
}

// pwd153Setup are the accounts, as the probe's procedures made them
// (HOME is DUA1:[P153] here).
var pwd153Setup = []string{
	"ADD P153A/UIC=[153,2]/PASSWORD=AQ7ZK3WX9P/FLAGS=NODISUSER",
	"ADD P153B/UIC=[153,3]/PASSWORD=BQ7ZK3WX9P/FLAGS=(NODISUSER,DISFORCE_PWD_CHANGE)",
	"ADD P153C/UIC=[153,4]/PASSWORD=CQ7ZK3WX9P/NOPWDEXPIRED/FLAGS=NODISUSER/EXPIRATION=1-JAN-2001",
	"ADD P153D/UIC=[153,5]/PASSWORD=DQ7ZK3WX9P/NOPWDEXPIRED/FLAGS=NODISUSER",
	`ADD P153E/UIC=[153,6]/PASSWORD=EQ7ZK3WX9P/NOPWDEXPIRED/PWDLIFETIME="4-23:00"/FLAGS=NODISUSER`,
	`ADD P153F/UIC=[153,7]/PASSWORD=FQ7ZK3WX9P/NOPWDEXPIRED/PWDLIFETIME="5-01:00"/FLAGS=NODISUSER`,
	`ADD P153G/UIC=[153,15]/PASSWORD=GQ7ZK3WX9P/NOPWDEXPIRED/PWDLIFETIME="0-00:02"/FLAGS=NODISUSER`,
	"ADD P153H/UIC=[153,16]/PASSWORD=HQ7ZK3WX9P/PWDLIFETIME=NONE/FLAGS=NODISUSER",
	"ADD P153K/UIC=[153,17]/PASSWORD=KQ7ZK3WX9P/NOPWDEXPIRED/FLAGS=NODISUSER",
	"ADD P153L/UIC=[153,11]/PASSWORD=LQ7ZK3WX9P/FLAGS=(NODISUSER,LOCKPWD)",
	"ADD P153M/UIC=[153,12]/PASSWORD=MQ7ZK3WX9P/NOPWDEXPIRED/PWDMINIMUM=10/FLAGS=NODISUSER",
	"ADD P153N/UIC=[153,13]/PASSWORD=NQ7ZK3WX9P/NOPWDEXPIRED/FLAGS=(NODISUSER,DISPWDHIS)",
	"ADD P153P/UIC=[153,20]/PASSWORD=PQ7ZK3WX9P/FLAGS=(NODISUSER,DISFORCE_PWD_CHANGE)",
}

// pwd153Cases are the cases replayed, in the order they ran: round 1's,
// then round 2's ("2:" before the id). Round 1's H01 and G01 never ran
// (their accounts weren't made); round 2's are those. L01's run stopped
// after the login (the log's three pieces only).
var pwd153Cases = []string{
	"E01", "E02", "A01", "A02", "A03", "A04", "A05", "A06", "A07", "B01", "B02", "C01",
	"L01", "M01", "N01", "D01",
	"2:H01", "2:K01", "2:K03", "2:P01", "2:G01",
}

// TestPwd153Oracle replays the pwd153 probe's login cases (this file's
// opening comment).
func TestPwd153Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Budget: 5 * time.Minute})
	s.Dispatch("CREATE/DIRECTORY DUA1:[P153]")

	for _, cmd := range pwd153Setup {
		if out := s.Dispatch("AUTHORIZE " + cmd + "/DEVICE=DUA1:/DIRECTORY=[P153]"); strings.Contains(out, "-E-") || strings.Contains(out, "-W-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	scripts := map[string][]oracleCase{
		"":   oracleScript(t, filepath.Join(pwd153Probe, "pwd153.script")),
		"2:": oracleScript(t, filepath.Join(pwd153Probe, "pwd153r2.script")),
	}
	logs := map[string]map[string][]string{
		"":   oracleLog(t, filepath.Join(pwd153Probe, "vax", "pwd153.raw")),
		"2:": oracleLog(t, filepath.Join(pwd153Probe, "vax", "pwd153r2.raw")),
	}

	want, got := map[string][]string{}, map[string][]string{}

	var ids, transcript []string

	for _, name := range pwd153Cases {
		round, id := "", name
		if strings.HasPrefix(name, "2:") {
			round, id = "2:", name[2:]
		}

		c := pwd153Case(t, scripts[round], id)
		pieces := logs[round][id]

		if len(pieces) < 3 {
			t.Fatalf("%s: the log has %d pieces", name, len(pieces))
		}

		pwd153Before(t, s, name)

		ids = append(ids, name)
		want[name] = pieces[2:]

		// L01's run stopped after the login.
		if id == "L01" {
			c.steps = nil
		}

		got[name] = pwd153Replay(t, s, c)
		transcript = append(transcript, "#### "+name+"\n"+strings.Join(got[name], "\n#### SEND\n"))
	}

	// PWD153_LOG, set, names a file for govax's pieces, to look at.
	if out := os.Getenv("PWD153_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(strings.Join(transcript, "\n")), 0o600)
	}

	oracleCompareWith(t, oracleRules{masks: pwd153Masks, differences: pwd153Differences, stopped: map[string]bool{"L01": true}},
		ids, want, got)
}

// pwd153Case is case id of a script, its login's SENDs (the first three)
// and the WAITs before them taken off; its steps hold the username in
// the case's own field, user.
func pwd153Case(t *testing.T, script []oracleCase, id string) pwd153Login {
	t.Helper()

	for _, c := range script {
		if c.id != id {
			continue
		}

		sends := 0

		for i, step := range c.steps {
			if step.op != "SEND" {
				continue
			}

			sends++

			if sends == 2 {
				return pwd153Login{id: id, user: strings.TrimSuffix(step.text, "\r"), steps: pwd153After(c.steps[i+1:])}
			}
		}
	}

	t.Fatalf("no case %s", id)

	return pwd153Login{}
}

// pwd153After is a case's steps after its username's SEND: the
// password's SEND, and what comes before it, taken off.
func pwd153After(steps []oracleStep) []oracleStep {
	for i, step := range steps {
		if step.op == "SEND" {
			return steps[i+1:]
		}
	}

	return nil
}

// pwd153Login is a case to replay at a session of its own.
type pwd153Login struct {
	id, user string
	steps    []oracleStep
}

// pwd153Before does to the records what the VAX's clock, and the
// administrator's case before, did before case name.
func pwd153Before(t *testing.T, s *multitest.System, name string) {
	t.Helper()

	sys := s.C.RTL.System
	now := sys.Now()

	change := func(user string, fn func(r *uaf.Record)) {
		if err := sys.UpdateAuthorization(func(f *uaf.File) error {
			if r, ok := f.Find(user); ok {
				fn(r)
			}

			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	switch name {
	case "D01":
		change("P153D", func(r *uaf.Record) { r.Expiration = now.Add(-time.Minute) })
	case "2:G01":
		change("P153G", func(r *uaf.Record) { r.PasswordChanged = now.Add(-3 * time.Minute) })
	case "2:K03":
		// K02: the administrator's MODIFY P153K/PWDEXPIRED.
		if out := s.Dispatch("AUTHORIZE MODIFY P153K/PWDEXPIRED"); strings.Contains(out, "-E-") {
			t.Fatal(out)
		}
	}
}

// pwd153Replay logs c's account in at a session of its own and types the
// rest of c's SENDs there: its pieces, the login's first.
func pwd153Replay(t *testing.T, s *multitest.System, c pwd153Login) []string {
	t.Helper()

	l, err := s.Login(c.user)
	if err != nil {
		var le *corevms.LoginError
		if !errors.As(err, &le) {
			t.Fatalf("%s: %v", c.id, err)
		}

		return []string{"\n" + le.Shown() + "\n"}
	}

	r := newOracleReplay(s, l)
	r.add(oracleCase{id: c.id, steps: c.steps})

	if err := s.Run(); err != nil {
		t.Fatalf("%s: %v\n%s", c.id, err, l.Transcript())
	}

	out := l.RawOutput()

	login := out[r.marks[0]:]
	if len(r.marks) > 1 {
		login = out[r.marks[0]:r.marks[1]]
	}

	return append([]string{"\n" + login}, r.pieces()[c.id]...)
}
