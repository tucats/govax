package corevms

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The cases here are VMS 7.1's, from testdata/dev192's S00 and H01 to
// H08: SHOW AUDIT's lines and SET AUDIT's alarms.

// hasStatus reports whether err is a VMS error with status.
func hasStatus(err error, status uint32) bool {
	var v vmserrors.VMSError

	return errors.As(err, &v) && v.Equals(status)
}

// TestShowAuditShipped: SHOW AUDIT's events as VMS 7.1 ships them (S00).
func TestShowAuditShipped(t *testing.T) {
	t.Parallel()

	want := []string{
		"  ACL",
		"  Authorization",
		"  Audit:         illformed",
		"  Breakin:       dialup,local,remote,network,detached",
		"  Logfailure:    batch,dialup,local,remote,network,subprocess,detached",
	}

	if got := shippedAuditEvents().showLines(); !slices.Equal(got, want) {
		t.Errorf("shipped:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestAuditApply: /ENABLE's and /DISABLE's keywords, with their values as
// DCL's keyword list gives them, ACCESS's conditions with or without
// kinds of access (H02, H04, H05).
func TestAuditApply(t *testing.T) {
	t.Parallel()

	e := shippedAuditEvents()

	if err := e.apply([]string{"ACCESS=(SUCCESS:READ,WRITE)", "MOUNT"}, "DEVICE", true); err != nil {
		t.Fatal(err)
	}

	if !e.Access("DEVICE", "SUCCESS", "READ") || !e.Access("DEVICE", "SUCCESS", "WRITE") || e.Access("DEVICE", "SUCCESS", "PHYSICAL") {
		t.Error("ACCESS=(SUCCESS:READ,WRITE) set the wrong kinds")
	}

	if !e.Flag("MOUNT") {
		t.Error("MOUNT not enabled")
	}

	// A condition alone is every kind of access; a colon as good as =.
	if err := e.apply([]string{"ACCESS:FAILURE", "CREATE", "DEL"}, "DEVICE", true); err != nil {
		t.Fatal(err)
	}

	for _, a := range classAccesses["DEVICE"] {
		if !e.Access("DEVICE", "FAILURE", a) {
			t.Errorf("FAILURE:%s not enabled", a)
		}
	}

	want := []string{
		"  ACL",
		"  Mount",
		"  Authorization",
		"  Audit:         illformed",
		"  Breakin:       dialup,local,remote,network,detached",
		"  Logfailure:    batch,dialup,local,remote,network,subprocess,detached",
		"  DEVICE access:",
		"    Failure:     read,write,physical,logical,control",
		"    Success:     read,write",
		"    Other:       create,delete",
	}

	if got := e.showLines(); !slices.Equal(got, want) {
		t.Errorf("after enabling:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// BREAKIN=(ALL), LOGIN=(LOCAL,REMOTE), then DISABLE of a value.
	if err := e.apply([]string{"BREAKIN=(ALL)", "LOGIN=(LOCAL,REMOTE)"}, "FILE", true); err != nil {
		t.Fatal(err)
	}

	if err := e.apply([]string{"BREAKIN=DIALUP"}, "FILE", false); err != nil {
		t.Fatal(err)
	}

	if e.Option("BREAKIN", "DIALUP") || !e.Option("BREAKIN", "LOCAL") || !e.Option("LOGIN", "REMOTE") || e.Option("LOGIN", "BATCH") {
		t.Error("BREAKIN and LOGIN values")
	}

	// A keyword it doesn't know is %CLI-W-IVKEYW, and nothing changes.
	before := e.showLines()

	for _, items := range [][]string{{"MOUNT", "BOGUS"}, {"ACCESS=(NOSUCH:READ)"}, {"ACCESS=(FAILURE:EXECUTE)"}, {"BREAKIN=SOMEWHERE"}} {
		err := e.apply(items, "DEVICE", false)
		if !hasStatus(err, vmserrors.CLI_IVKEYW) {
			t.Errorf("%q: %v, want IVKEYW", items, err)
		}
	}

	if got := e.showLines(); !slices.Equal(got, before) {
		t.Errorf("a refused change changed the settings:\n%s", strings.Join(got, "\n"))
	}
}

// TestAuditAlarmFlags: the "Alarm flags:" values of SET AUDIT's alarm:
// the system's (H07, H08), LOGFAIL's list broken after a comma and AUDIT
// last, and a class's (H02, H04, H05), "none" when it has none.
func TestAuditAlarmFlags(t *testing.T) {
	t.Parallel()

	e := shippedAuditEvents()
	e.setFlag("MOUNT", true)

	want := []string{
		"ACL,MOUNT,AUTHORIZATION",
		"BREAKIN: (DIALUP,LOCAL,REMOTE,NETWORK,DETACHED)",
		"LOGFAIL: (BATCH,DIALUP,LOCAL,REMOTE,NETWORK,SUBPROCESS,",
		"DETACHED)",
		"AUDIT: (ILLFORMED)",
	}

	if got := e.flagLines(); !slices.Equal(got, want) {
		t.Errorf("flags:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if got := e.classFlagLines("DEVICE"); !slices.Equal(got, []string{"none"}) {
		t.Errorf("no DEVICE events: %q", got)
	}

	_ = e.apply([]string{"ACCESS=FAILURE"}, "DEVICE", true)

	if got := e.classFlagLines("DEVICE"); !slices.Equal(got, []string{"FAILURE: (READ,WRITE,PHYSICAL,LOGICAL,CONTROL)"}) {
		t.Errorf("ACCESS=FAILURE: %q", got)
	}

	_ = e.apply([]string{"ACCESS=FAILURE"}, "DEVICE", false)
	_ = e.apply([]string{"CREATE", "DELETE", "DEACCESS"}, "DEVICE", true)

	if got := e.classFlagLines("DEVICE"); !slices.Equal(got, []string{"OTHER: (CREATE,DEACCESS,DELETE)"}) {
		t.Errorf("CREATE, DELETE, DEACCESS: %q", got)
	}
}

// TestAuditFileRoundTrip: VMS$AUDIT_SERVER.DAT's records give back the
// settings they were made from, and a file govax didn't write is refused.
func TestAuditFileRoundTrip(t *testing.T) {
	t.Parallel()

	alarms := shippedAuditEvents()
	_ = alarms.apply([]string{"ACCESS=(SUCCESS:READ,WRITE)", "MOUNT", "DELETE", "PROCESS=(CREPRC,FORCEX)"}, "DEVICE", true)
	_ = alarms.apply([]string{"BREAKIN=DIALUP"}, "FILE", false)

	audits := shippedAuditEvents()
	_ = audits.apply([]string{"LOGIN=ALL"}, "FILE", true)

	gotAlarms, gotAudits, err := decodeAudit(encodeAudit(alarms, audits))
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(gotAlarms.showLines(), alarms.showLines()) || !slices.Equal(gotAlarms.flagLines(), alarms.flagLines()) {
		t.Errorf("alarms:\n%s\nwant:\n%s", strings.Join(gotAlarms.showLines(), "\n"), strings.Join(alarms.showLines(), "\n"))
	}

	if !slices.Equal(gotAudits.showLines(), audits.showLines()) {
		t.Errorf("audits:\n%s\nwant:\n%s", strings.Join(gotAudits.showLines(), "\n"), strings.Join(audits.showLines(), "\n"))
	}

	for _, records := range [][][]byte{
		nil,
		{[]byte("SOMETHING ELSE")},
		{[]byte(auditHeader), []byte("ALARM NOSUCH X")},
	} {
		if _, _, err := decodeAudit(records); err == nil {
			t.Errorf("%q decoded", records)
		}
	}
}

// TestSetAuditAlarm: SET AUDIT needs SECURITY (H07: TESTER was refused
// SS$_NOSECURITY); given it, each of /ENABLE and /DISABLE raises its own
// alarm to the security operators, /DISABLE's last (H08).
func TestSetAuditAlarm(t *testing.T) {
	env, out, _, _, _ := operatorFixture(t)
	env.Operator.console |= opcClassSecurity

	user := stranger(t, env)

	err := user.SetAudit(AuditChange{Alarm: true, Enable: []string{"MOUNT"}, HasEnable: true})
	if !hasStatus(err, vmsdef.Symbols["SS$_NOSECURITY"]) {
		t.Errorf("TESTER's SET AUDIT: %v, want NOSECURITY", err)
	}

	if _, err := user.ShowAudit(true, false, false); !hasStatus(err, vmsdef.Symbols["SS$_NOSECURITY"]) {
		t.Errorf("TESTER's SHOW AUDIT: %v, want NOSECURITY", err)
	}

	err = env.SetAudit(AuditChange{Alarm: true, Enable: []string{"MOUNT"}, HasEnable: true, Disable: []string{"MOUNT"}, HasDisable: true})
	if err != nil {
		t.Fatal(err)
	}

	if env.System.alarmEvents().Flag("MOUNT") {
		t.Error("MOUNT enabled after /DISABLE")
	}

	text := out.String()

	if n := strings.Count(text, "Auditable event:          Security alarm state set"); n != 2 {
		t.Errorf("%d alarms, want 2:\n%s", n, text)
	}

	first := strings.Index(text, "Alarm flags:              ACL,MOUNT,AUTHORIZATION")
	second := strings.Index(text, "Alarm flags:              ACL,AUTHORIZATION")

	if first < 0 || second < first {
		t.Errorf("the alarms' flags, /ENABLE's then /DISABLE's:\n%s", text)
	}

	for _, line := range []string{
		"Message from user AUDIT$SERVER on ",
		"Security alarm (SECURITY) and security audit (SECURITY) on ",
		"Username:                 SYSTEM          \n",
		"                          DETACHED)\n",
		"                          AUDIT: (ILLFORMED)\n",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("no %q in\n%s", line, text)
		}
	}

	// A class's events: the class, then its events.
	out.Reset()

	if err := env.SetAudit(AuditChange{Alarm: true, Class: "DEV", Enable: []string{"ACCESS=FAILURE"}, HasEnable: true}); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "Object class name:        DEVICE\nAlarm flags:              FAILURE: (READ,WRITE,PHYSICAL,LOGICAL,CONTROL)\n") {
		t.Errorf("the class's alarm:\n%s", out.String())
	}

	// A class it doesn't know: IVKEYW, nothing set, no alarm.
	out.Reset()

	err = env.SetAudit(AuditChange{Alarm: true, Class: "NOSUCH", Enable: []string{"ACCESS=FAILURE"}, HasEnable: true})
	if !hasStatus(err, vmserrors.CLI_IVKEYW) || out.Len() != 0 {
		t.Errorf("/CLASS=NOSUCH: %v, %q", err, out.String())
	}
}
