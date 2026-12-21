package termscript

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// testConnection is a connection file the tests load: a host program at
// a console's "sim> ", booted to Username:, shut down at the end.
const testConnection = `! test.connection: a console to boot.
PROCEDURE BOOT
    TYPE "BOOT"
    WAIT "Username: "
END PROCEDURE

CONNECTION test
    TRANSPORT COMMAND "playvax"
    LOGINS 2
    ACCOUNT system
    ACCOUNT TESTER
    FORBID KEY CTRL/E
    CONNECT
        WAIT "sim> "
        BOOT
    END CONNECT
    DISCONNECT
        KEY CTRL/E
        WAIT "sim> "
        TYPE "EXIT"
    END DISCONNECT
END CONNECTION
`

// loadWith loads script with the connection file named file holding
// conn.
func loadWith(file, conn, script string) (*Script, error) {
	return ParseWith("probe.script", script, LoadOptions{
		Connection: &ConnectionFile{Name: file, Src: conn},
		Include:    noHostFiles,
	})
}

// noHostFiles is an Includer that finds nothing, so an INCLUDE reads the
// library.
func noHostFiles(name, _ string) (string, string, error) {
	return "", "", errors.New("the included file " + name + " can't be read")
}

// labels are the statements' labels, in order.
func labels(sts []*Statement) []string {
	out := make([]string, len(sts))
	for i, st := range sts {
		out[i] = st.Label
	}

	return out
}

// TestConnectionLoad: a connection file's settings, its CONNECT and
// DISCONNECT as lists of their own labelled with the file's name, its
// procedures callable, and its TARGET the run's.
func TestConnectionLoad(t *testing.T) {
	t.Parallel()

	sc, err := loadWith("dir/test.connection", testConnection, "IF TARGET VMS\n    TYPE \"ON VMS\"\nEND IF\nBOOT\n")
	if err != nil {
		t.Fatal(err)
	}

	c := sc.Connection
	if c == nil {
		t.Fatal("no Connection")
	}

	if c.Name != "test" || c.File != "dir/test.connection" || c.Transport != TransportCommand || c.Command != "playvax" ||
		c.Target != TargetVMS || c.Logins != 2 || c.LoggedIn || !slices.Equal(c.Accounts, []string{"SYSTEM", "TESTER"}) ||
		len(c.Forbid) != 1 || c.Forbid[0].Name != "CTRL/E" || string(c.Forbid[0].code) != "\x05" {
		t.Errorf("the connection: %+v", c)
	}

	if got, want := labels(c.Connect), []string{"test.connection:14", "test.connection:15", "test.connection:15.1", "test.connection:15.2"}; !slices.Equal(got, want) {
		t.Errorf("CONNECT's labels: %q, want %q", got, want)
	}

	if got, want := labels(c.Disconnect), []string{"test.connection:18", "test.connection:19", "test.connection:20"}; !slices.Equal(got, want) {
		t.Errorf("DISCONNECT's labels: %q, want %q", got, want)
	}

	for _, st := range append(slices.Clone(c.Connect), c.Disconnect...) {
		if st.Source != "dir/test.connection" {
			t.Errorf("%s: Source %q", st.Label, st.Source)
		}
	}

	// The script's own statements: IF TARGET VMS chose its TYPE, and its
	// call of the connection's procedure is the script's.
	if got, want := labels(sc.Statements), []string{"2", "4", "4.1", "4.2"}; !slices.Equal(got, want) {
		t.Errorf("the script's labels: %q, want %q", got, want)
	}

	for _, st := range sc.Statements {
		if st.Source != "" {
			t.Errorf("%s: Source %q", st.Label, st.Source)
		}
	}
}

// TestConnectionBrowser: TRANSPORT BROWSER, with and without its page's
// URL, is a connection to govax.
func TestConnectionBrowser(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ transport, url string }{
		{"TRANSPORT BROWSER", ""},
		{`TRANSPORT browser "http://127.0.0.1:8080/"`, "http://127.0.0.1:8080/"},
	} {
		sc, err := loadWith("web.connection", "CONNECTION web\n    "+c.transport+"\nEND CONNECTION\n", "")
		if err != nil {
			t.Fatalf("%s: %v", c.transport, err)
		}

		if got := sc.Connection; got.Transport != TransportBrowser || got.URL != c.url || got.Target != TargetGovax {
			t.Errorf("%s: %+v", c.transport, got)
		}
	}
}

// TestLibraryConnections: each built-in connection loads with an empty
// script, as Decision 3 describes it.
func TestLibraryConnections(t *testing.T) {
	t.Parallel()

	if got, want := LibraryConnections(), []string{"govax", "manual", "simh", "ssh-govax", "telnet", "web-govax"}; !slices.Equal(got, want) {
		t.Fatalf("LibraryConnections() = %v, want %v", got, want)
	}

	want := map[string]struct {
		transport, target string
		loggedIn          bool
		forbid            []string
		connect, discon   bool
	}{
		"govax":     {TransportGovax, TargetGovax, true, nil, false, false},
		"manual":    {TransportCommand, TargetVMS, false, nil, true, true},
		"simh":      {TransportCommand, TargetVMS, false, []string{"CTRL/E"}, true, true},
		"ssh-govax": {TransportCommand, TargetGovax, true, nil, true, true},
		"telnet":    {TransportCommand, TargetVMS, false, []string{"CTRL/]"}, true, true},
		"web-govax": {TransportBrowser, TargetGovax, false, nil, false, false},
	}

	for _, name := range LibraryConnections() {
		cf, ok := LibraryConnection(strings.ToUpper(name))
		if !ok || cf.Name != "library:"+name+".connection" {
			t.Fatalf("LibraryConnection(%s): %v, %v", name, cf, ok)
		}

		sc, err := ParseWith("empty.script", "", LoadOptions{Connection: cf, Include: noHostFiles})
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		c, w := sc.Connection, want[name]

		var forbid []string
		for _, fk := range c.Forbid {
			forbid = append(forbid, fk.Name)
		}

		if c.Name != name || c.Transport != w.transport || c.Target != w.target || c.LoggedIn != w.loggedIn ||
			!slices.Equal(forbid, w.forbid) || (len(c.Connect) > 0) != w.connect || (len(c.Disconnect) > 0) != w.discon {
			t.Errorf("%s: %+v", name, c)
		}

		src, _ := LibraryFile(name + ".connection")
		if !strings.HasPrefix(firstLine(src), "! "+name+".connection: ") {
			t.Errorf("%s's first line is %q", name, firstLine(src))
		}
	}

	if _, ok := LibraryConnection("nowhere"); ok {
		t.Error("LibraryConnection(nowhere) found one")
	}
}

// firstLine is a text's first line.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")

	return line
}

// TestConnectionErrors: what a connection file may not say, each refused
// when loading at its line, and a CONNECTION in a script.
func TestConnectionErrors(t *testing.T) {
	t.Parallel()

	block := func(lines string) string {
		return "CONNECTION bad\n" + lines + "END CONNECTION\n"
	}

	cases := []struct {
		name, conn string
		line       int
		reason     string
	}{
		{"none", "! nothing\n", 1, "a connection file holds a CONNECTION block, and this one has none"},
		{"no END", "CONNECTION bad\n    TRANSPORT GOVAX\n", 1, "the CONNECTION block has no END CONNECTION"},
		{"two", block("    TRANSPORT GOVAX\n") + block("    TRANSPORT GOVAX\n"), 4, "a connection file holds one CONNECTION block, and this one's begins at line 1"},
		{"no TRANSPORT", block("    TARGET VMS\n"), 1, `the CONNECTION has no TRANSPORT: TRANSPORT GOVAX, TRANSPORT COMMAND "command", or TRANSPORT BROWSER ["url"]`},
		{"TRANSPORT's form", block("    TRANSPORT COMMAND\n"), 2, transportForm},
		{"BROWSER's URL", block("    TRANSPORT BROWSER URL\n"), 2, transportForm},
		{"BROWSER to VMS", block("    TRANSPORT BROWSER\n    TARGET VMS\n"), 1, "a connection by TRANSPORT BROWSER is to govax: its TARGET is GOVAX"},
		{"two TRANSPORTs", block("    TRANSPORT GOVAX\n    TRANSPORT GOVAX\n"), 3, "the CONNECTION has a TRANSPORT already, at line 2"},
		{"TARGET", block("    TRANSPORT GOVAX\n    TARGET VAX\n"), 3, "TARGET is followed by VMS or GOVAX"},
		{"GOVAX to VMS", block("    TRANSPORT GOVAX\n    TARGET VMS\n"), 1, "a connection by TRANSPORT GOVAX is to govax: its TARGET is GOVAX"},
		{"LOGINS", block("    TRANSPORT GOVAX\n    LOGINS 0\n"), 3, "LOGINS is followed by how many logins the connection allows at once, from 1 to 99"},
		{"ACCOUNT", block("    TRANSPORT GOVAX\n    ACCOUNT THIRTEENCHARS\n"), 3, "ACCOUNT is followed by a VMS user name: 1 to 12 letters, digits, _, and $"},
		{"ACCOUNT twice", block("    TRANSPORT GOVAX\n    ACCOUNT A\n    ACCOUNT a\n"), 4, "the account A is named already"},
		{"FORBID", block("    TRANSPORT GOVAX\n    FORBID KEY CTRL/1\n"), 3, `FORBID KEY names a key as KEY does, not "CTRL/1"`},
		{"EXCHANGE", block("    TRANSPORT GOVAX\n    EXCHANGE FILES\n"), 3, `EXCHANGE is written EXCHANGE CONTAINER "device" [BLOCKS n] or EXCHANGE TYPED`},
		{"EXCHANGE's device", block("    TRANSPORT GOVAX\n    EXCHANGE CONTAINER DUA1\n"), 3, `EXCHANGE is written EXCHANGE CONTAINER "device" [BLOCKS n] or EXCHANGE TYPED`},
		{"EXCHANGE's name", block("    TRANSPORT GOVAX\n    EXCHANGE CONTAINER \"DUA1:[X]\"\n"), 3, `a container exchange's device is a VMS device's name, such as "DUA1:", not "DUA1:[X]"`},
		{"EXCHANGE's BLOCKS", block("    TRANSPORT GOVAX\n    EXCHANGE CONTAINER \"DUA1\" BLOCKS 10\n"), 3, "BLOCKS is followed by the exchange volume's size, from 1000 to 2940951 blocks"},
		{"EXCHANGE twice", block("    TRANSPORT GOVAX\n    EXCHANGE TYPED\n    EXCHANGE TYPED\n"), 4, "the CONNECTION has an EXCHANGE already, at line 3"},
		{"WATCH's form", block("    TRANSPORT GOVAX\n    WATCH \"X\"\n"), 3, `WATCH is written WATCH "text" STOP, WATCH "text" FAIL, or WATCH "text" HALTED`},
		{"WATCH's action", block("    TRANSPORT GOVAX\n    WATCH \"X\" END\n"), 3, `WATCH is written WATCH "text" STOP, WATCH "text" FAIL, or WATCH "text" HALTED`},
		{"WATCH's text", block("    TRANSPORT GOVAX\n    WATCH \"\" STOP\n"), 3, "WATCH needs some text to watch for"},
		{"unknown", block("    TRANSPORT GOVAX\n    TYPE \"X\"\n"), 3, `a CONNECTION holds ` + connectionWords + `, not "TYPE"`},
		{"no END CONNECT", block("    TRANSPORT GOVAX\n    CONNECT\n"), 3, "the CONNECT block has no END CONNECT"},
		{"stray END", block("    TRANSPORT GOVAX\n    END DISCONNECT\n"), 3, "END DISCONNECT, but no CONNECT, DISCONNECT, or HALTED block is open in the CONNECTION"},
		{"HALTED, no block", block("    TRANSPORT GOVAX\n    WATCH \"X\" HALTED\n"), 3,
			"a WATCH ... HALTED needs a HALTED block in the CONNECTION, to leave the halted target by"},
		{"HALTED, no watch", block("    TRANSPORT GOVAX\n    WATCH \"X\" STOP\n    HALTED\n    END HALTED\n"), 4,
			"a HALTED block runs only after a WATCH ... HALTED, and the CONNECTION has none"},
		{"two HALTEDs", block("    TRANSPORT GOVAX\n    WATCH \"X\" HALTED\n    HALTED\n    END HALTED\n    HALTED\n    END HALTED\n"), 6,
			"the CONNECTION has a HALTED already, at line 4"},
		{"a HALTED in a block", block("    TRANSPORT GOVAX\n    DISCONNECT\n        HALTED\n    END DISCONNECT\n"), 4,
			"a DISCONNECT block can't hold HALTED"},
		{"a CASE", block("    TRANSPORT GOVAX\n    CONNECT\n        CASE C1\n        END CASE\n    END CONNECT\n"), 4, "a CONNECT block can't hold CASE"},
		{"a FOR's END", block("    TRANSPORT GOVAX\n    DISCONNECT\n        FOR X IN A\n    END DISCONNECT\n"), 4, "the FOR block has no END FOR"},
		{"a statement outside", "TYPE \"X\"\n" + block("    TRANSPORT GOVAX\n"), 1, "a connection file holds, outside its CONNECTION block, only PROCEDURE blocks and INCLUDEs"},
		{"the name", "CONNECTION other\n    TRANSPORT GOVAX\nEND CONNECTION\n", 1, "the CONNECTION in bad.connection is named bad, as its file is, not other"},
	}

	for _, c := range cases {
		_, err := loadWith("bad.connection", c.conn, "")

		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v, want a syntax error", c.name, err)

			continue
		}

		if se.Script != "bad.connection" || se.Line != c.line || se.Reason != c.reason {
			t.Errorf("%s: %s line %d: %s\n want line %d: %s", c.name, se.Script, se.Line, se.Reason, c.line, c.reason)
		}
	}

	// A procedure the connection calls in its CONNECT can't make a case.
	_, err := loadWith("bad.connection", "PROCEDURE P\n    CASE C1\n    END CASE\nEND PROCEDURE\n"+
		block("    TRANSPORT GOVAX\n    CONNECT\n        P\n    END CONNECT\n"), "")
	if err == nil || !strings.Contains(err.(*SyntaxError).Reason, "a connection's CONNECT and DISCONNECT can't hold a CASE block") {
		t.Errorf("a CASE from a procedure: %v", err)
	}

	// A script holds no CONNECTION.
	_, err = Parse("probe.script", "CONNECTION x\n    TRANSPORT GOVAX\nEND CONNECTION\n")

	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 1 || !strings.HasPrefix(se.Reason, "a CONNECTION is a file of its own") {
		t.Errorf("a CONNECTION in a script: %v", err)
	}
}

// TestConnectionForbidLoading: a script statement that types a forbidden
// key is refused when loading, at its line, with its label; the
// connection's own statements may type it.
func TestConnectionForbidLoading(t *testing.T) {
	t.Parallel()

	cases := []struct{ script, reason string }{
		{"KEY RETURN CTRL/E\n", "1 types CTRL/E, which the connection test forbids (FORBID KEY CTRL/E)"},
		{"WAIT \"$ \"\nTYPE \"A<ENQ>B\"\n", "2 types CTRL/E, which the connection test forbids (FORBID KEY CTRL/E)"},
		{"SEND \"<^E>\"\n", "1 types CTRL/E, which the connection test forbids (FORBID KEY CTRL/E)"},
		{"PROCEDURE STOP\n    KEY CTRL/E\nEND PROCEDURE\nSTOP\n", "4.1 types CTRL/E, which the connection test forbids (FORBID KEY CTRL/E)"},
	}

	for _, c := range cases {
		_, err := loadWith("test.connection", testConnection, c.script)

		var se *SyntaxError
		if !errors.As(err, &se) || se.Script != "probe.script" || se.Reason != c.reason {
			t.Errorf("%q: %v, want %q", c.script, err, c.reason)
		}
	}

	// What a match gives isn't known until the run; INTERACT isn't checked.
	if _, err := loadWith("test.connection", testConnection, "WAIT MATCH \"(.)\"\nTYPE \"<$1>\"\nINTERACT \"go\"\n"); err != nil {
		t.Errorf("a key from a match: %v", err)
	}
}

// TestConnectionRun: CONNECT runs before the script and DISCONNECT after
// it, each statement noted with its label; a forbidden key a match gives
// fails when typed; a failure in a connection's block names its file.
func TestConnectionRun(t *testing.T) {
	t.Parallel()

	sc, err := loadWith("test.connection", testConnection,
		"TYPE \"LOGIN\"\nWAIT MATCH \"key (.)\" INTO K\nTYPE \"<$K.1>\"\nTYPE \"DONE\"\n")
	if err != nil {
		t.Fatal(err)
	}

	f := newFake("sim> ", false,
		cue{on: "BOOT\r", send: "Username: "},
		cue{on: "LOGIN\r", send: "key \x05\r\n$ "},
		cue{on: "DONE\r", send: "$ "},
		cue{on: "\x05", send: "sim> "},
		cue{on: "EXIT\r", send: "Goodbye\r\n", end: true})

	op := &fakeOperator{}
	sess := NewSession(f, Options{Name: "probe.script", Operator: op})
	sess.SetFailureStop(false)

	res := sc.Run(sess)

	if got, want := f.typed(), "BOOT\rLOGIN\rDONE\r\x05EXIT\r"; got != want {
		t.Errorf("typed %q, want %q", got, want)
	}

	if len(res.Failures) != 1 || res.Failures[0].Line != 3 || res.Failures[0].File != "" ||
		res.Failures[0].Reason != "the keys hold CTRL/E, which the connection test forbids (FORBID KEY CTRL/E)" {
		t.Errorf("failures: %+v", res.Failures)
	}

	for _, note := range []string{
		"# test.connection:14 WAIT \"sim> \"",
		"# test.connection:15.1 TYPE \"BOOT\"",
		"# 1 TYPE \"LOGIN\"",
		"# test.connection:18 KEY CTRL/E",
		"# test.connection:20 TYPE \"EXIT\"",
	} {
		if !strings.Contains(res.Capture, note+"\n") {
			t.Errorf("the capture has no %q:\n%s", note, res.Capture)
		}
	}

	// A CONNECT that fails: the script's statements don't run, DISCONNECT
	// does, and the failure names the connection's file.
	f = newFake("nothing here", false, cue{on: "\x05", send: "sim> "}, cue{on: "EXIT\r", end: true})
	sess = NewSession(f, Options{Name: "probe.script"})
	sess.SetTimeout(0)

	res = sc.Run(sess)

	if got, want := f.typed(), "\x05EXIT\r"; got != want {
		t.Errorf("after a failed CONNECT, typed %q, want %q", got, want)
	}

	if len(res.Failures) != 1 || res.Failures[0].File != "test.connection" || res.Failures[0].Line != 14 ||
		res.Failures[0].Label != "test.connection:14" {
		t.Errorf("CONNECT's failure: %+v", res.Failures)
	}

	if !strings.Contains(res.Capture, "# the connection test's CONNECT failed, so the script's statements don't run\n") {
		t.Errorf("the capture doesn't say CONNECT failed:\n%s", res.Capture)
	}
}

// TestConnectionEnded: DISCONNECT doesn't run once the session has ended,
// and a script's WATCH doesn't follow it into DISCONNECT.
func TestConnectionEnded(t *testing.T) {
	t.Parallel()

	conn := "CONNECTION w\n    TRANSPORT COMMAND \"x\"\n    DISCONNECT\n        TYPE \"OFF\"\n        WAIT \"sim> \"\n    END DISCONNECT\nEND CONNECTION\n"

	sc, err := loadWith("w.connection", conn, "HANGUP\n")
	if err != nil {
		t.Fatal(err)
	}

	f := newFake("", false)
	if res := sc.Run(NewSession(f, Options{})); !res.OK() || f.typed() != "" {
		t.Errorf("after a hang-up: typed %q, %+v", f.typed(), res.Failures)
	}

	sc, err = loadWith("w.connection", conn, "WATCH \"sim> \" STOP\n")
	if err != nil {
		t.Fatal(err)
	}

	f = newFake("", false, cue{on: "OFF\r", send: "sim> "})
	if res := sc.Run(NewSession(f, Options{})); !res.OK() || f.typed() != "OFF\r" {
		t.Errorf("a WATCH into DISCONNECT: typed %q, %+v", f.typed(), res.Failures)
	}
}

// TestConnectionWatch: a connection's WATCH is armed when CONNECT ends,
// so what came before (a simulator's start) isn't watched; it holds in
// every case, and again in CLEANUP after the script's own watches are
// dropped; DISCONNECT goes on whatever it sees. Its failure names the
// connection's line. With STOP, it ends the script.
func TestConnectionWatch(t *testing.T) {
	t.Parallel()

	conn := func(action string) string {
		return "CONNECTION w\n" +
			"    TRANSPORT COMMAND \"x\"\n" +
			"    WATCH \"%SIM-ERROR:\" " + action + "\n" +
			"    CONNECT\n" +
			"        WAIT \"sim> \"\n" +
			"    END CONNECT\n" +
			"    DISCONNECT\n" +
			"        TYPE \"OFF\"\n" +
			"        WAIT \"bye\"\n" +
			"    END DISCONNECT\n" +
			"END CONNECTION\n"
	}

	// The empty RECOVER lets the script go on after case A.
	script := `RECOVER
END RECOVER
CLEANUP
    TYPE "CLEAN"
    WAIT "$ "
END CLEANUP
CASE A "the watched text"
    WATCH "%SIM-ERROR:" FAIL
    TYPE "ONE"
    WAIT "$ "
END CASE
CASE B "nothing watched seen"
    TYPE "TWO"
    WAIT "$ "
END CASE
`

	sc, err := loadWith("w.connection", conn("FAIL"), script)
	if err != nil {
		t.Fatal(err)
	}

	if got := sc.Connection.Watches; len(got) != 1 || string(got[0].Text) != "%SIM-ERROR:" ||
		got[0].Stop || got[0].Line != 3 || got[0].Label != "w.connection:3" {
		t.Fatalf("the connection's watches: %+v", got)
	}

	f := newFake("%SIM-ERROR: at the start\r\nsim> ", false,
		cue{on: "ONE\r", send: "%SIM-ERROR: one\r\n$ "},
		cue{on: "TWO\r", send: "$ "},
		cue{on: "CLEAN\r", send: "%SIM-ERROR: clean\r\n$ "},
		cue{on: "OFF\r", send: "%SIM-ERROR: off\r\nbye", end: true})

	sess := NewSession(f, Options{Name: "probe.script"})
	sess.SetFailureStop(false)

	res := sc.Run(sess)

	if got, want := f.typed(), "ONE\rTWO\rCLEAN\rOFF\r"; got != want {
		t.Errorf("typed %q, want %q", got, want)
	}

	// Case A's own WATCH of the same text stands for the connection's
	// there; CLEANUP's failure is the connection's.
	if len(res.Failures) != 2 || res.Failures[0].Line != 8 || res.Failures[0].Label != "" ||
		res.Failures[1].Label != "w.connection:3" {
		t.Errorf("failures: %+v\n%s", res.Failures, res.Capture)
	}

	if len(res.Cases) != 2 || res.Cases[0].Outcome != Recovered || res.Cases[1].Outcome != Passed {
		t.Errorf("cases: %+v", res.Cases)
	}

	if !strings.Contains(res.Capture, "# the CLEANUP failed\n") {
		t.Errorf("the CLEANUP didn't fail:\n%s", res.Capture)
	}

	// STOP: the script ends at the text, and DISCONNECT runs.
	sc, err = loadWith("w.connection", conn("STOP"), "TYPE \"ONE\"\nWAIT \"$ \"\nTYPE \"TWO\"\n")
	if err != nil {
		t.Fatal(err)
	}

	f = newFake("sim> ", false,
		cue{on: "ONE\r", send: "%SIM-ERROR: one\r\n$ "},
		cue{on: "OFF\r", send: "bye", end: true})

	res = sc.Run(NewSession(f, Options{Name: "probe.script"}))

	if got, want := f.typed(), "ONE\rOFF\r"; got != want {
		t.Errorf("with STOP, typed %q, want %q", got, want)
	}

	if !strings.Contains(res.Capture, "# the script stops, as the WATCH at line w.connection:3 says\n") {
		t.Errorf("with STOP:\n%s", res.Capture)
	}
}

// TestConnectionHalted: a connection's WATCH ... HALTED stops the script
// where its text is seen, as STOP does, and then nothing more is typed at
// the target: not the script's CLEANUP, not DISCONNECT. The HALTED block
// runs in DISCONNECT's place, and the capture says why.
func TestConnectionHalted(t *testing.T) {
	t.Parallel()

	conn := "CONNECTION w\n" +
		"    TRANSPORT COMMAND \"x\"\n" +
		"    WATCH \"%SIM-ERROR:\" HALTED\n" +
		"    CONNECT\n" +
		"        WAIT \"sim> \"\n" +
		"    END CONNECT\n" +
		"    DISCONNECT\n" +
		"        TYPE \"SHUTDOWN\"\n" +
		"        WAIT \"bye\"\n" +
		"    END DISCONNECT\n" +
		"    HALTED\n" +
		"        TYPE \"EXIT\"\n" +
		"        WAIT END\n" +
		"    END HALTED\n" +
		"END CONNECTION\n"

	script := "CLEANUP\n    TYPE \"CLEAN\"\nEND CLEANUP\nTYPE \"ONE\"\nWAIT \"$ \"\nTYPE \"TWO\"\n"

	sc, err := loadWith("w.connection", conn, script)
	if err != nil {
		t.Fatal(err)
	}

	if w := sc.Connection.Watches; len(w) != 1 || !w[0].Stop || !w[0].Halted {
		t.Fatalf("the connection's watches: %+v", w)
	}

	if got := labels(sc.Connection.Halted); !slices.Equal(got, []string{"w.connection:12", "w.connection:13"}) {
		t.Errorf("HALTED's statements: %v", got)
	}

	f := newFake("sim> ", false,
		cue{on: "ONE\r", send: "%SIM-ERROR: Unexpected internal error\r\nsim> "},
		cue{on: "EXIT\r", send: "Goodbye\r\n", end: true})

	res := sc.Run(NewSession(f, Options{Name: "probe.script"}))

	if got, want := f.typed(), "ONE\rEXIT\r"; got != want {
		t.Errorf("typed %q, want %q", got, want)
	}

	for _, note := range []string{
		"# the target has halted, as the WATCH at line w.connection:3 says: nothing more is typed at it\n",
		"# the target has halted, so the CLEANUP doesn't run\n",
		"# w.connection:12 TYPE \"EXIT\"\n",
	} {
		if !strings.Contains(res.Capture, note) {
			t.Errorf("the capture has no %q:\n%s", note, res.Capture)
		}
	}

	if len(res.Failures) != 1 || res.Failures[0].Label != "w.connection:3" {
		t.Errorf("failures: %+v", res.Failures)
	}

	// A script's own WATCH of the text, even FAIL, doesn't make the
	// target any less halted: no RECOVER, no CLEANUP, HALTED.
	plain := sc

	sc, err = loadWith("w.connection", conn, "RECOVER\n    TYPE \"MEND\"\nEND RECOVER\n"+
		"WATCH \"%SIM-ERROR:\" FAIL\nCASE A\n    TYPE \"ONE\"\n    WAIT \"$ \"\nEND CASE\nCASE B\n    TYPE \"TWO\"\nEND CASE\n")
	if err != nil {
		t.Fatal(err)
	}

	f = newFake("sim> ", false,
		cue{on: "ONE\r", send: "%SIM-ERROR: Unexpected internal error\r\nsim> "},
		cue{on: "EXIT\r", send: "Goodbye\r\n", end: true})

	res = sc.Run(NewSession(f, Options{Name: "probe.script"}))

	if got, want := f.typed(), "ONE\rEXIT\r"; got != want {
		t.Errorf("a script's WATCH FAIL: typed %q, want %q\n%s", got, want, res.Capture)
	}

	// Without the text, DISCONNECT runs as ever, and HALTED doesn't.
	f = newFake("sim> ", false,
		cue{on: "ONE\r", send: "$ "},
		cue{on: "SHUTDOWN\r", send: "bye", end: true})

	res = plain.Run(NewSession(f, Options{Name: "probe.script"}))

	if got, want := f.typed(), "ONE\rTWO\rCLEAN\rSHUTDOWN\r"; got != want || !res.OK() {
		t.Errorf("no halt: typed %q, want %q; %+v", got, want, res.Failures)
	}
}
