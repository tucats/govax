package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// docs/SECURITY.md's first audit (2026-12-15): what an unprivileged
// remote user's own programs could reach through govax's doors into Go,
// XFC and the microkernel's CHMK dispatcher, and a read of the terminal
// that stopped the machine. Each test is the audit's probe, held to the
// fixed behavior: the program is refused, nothing reaches the operator's
// console or the host, and the system goes on for everyone.

// security1Program writes the MACRO source DUA1:[ALICE]name.MAR: a
// program whose code is body, ending with RET, its data data.
func security1Program(s *multitest.System, name string, data []string, body ...string) {
	lines := []string{"\t.TITLE\t" + name, "\t.PSECT\tDATA,NOEXE,WRT", "DATA:\t.LONG\t0"}
	lines = append(lines, data...)
	lines = append(lines, "\t.PSECT\tCODE,EXE,NOWRT", "\t.ENTRY\tSTART,^M<R2,R3,R4,R5>")
	lines = append(lines, body...)
	lines = append(lines, "\tRET", "\t.END\tSTART")
	s.WriteFile("DUA1:[ALICE]"+name+".MAR", lines...)
}

// security1Output is what the transcript shows after command, up to the
// next prompt.
func security1Output(transcript, command string) string {
	_, after, ok := strings.Cut(transcript, "$ "+command+"\n")
	if !ok {
		return "(not run)"
	}

	out, _, _ := strings.Cut(after, "\n$ ")

	return out
}

// security1Run builds and runs each program at ALICE's remote terminal,
// with the operator logged in at the console, then shows ALICE's
// privileges and the time; it returns ALICE's transcript and what reached
// the machine's console output.
func security1Run(t *testing.T, s *multitest.System, programs []string, extra ...string) (string, string) {
	t.Helper()

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SET NOON")

	for _, p := range programs {
		remote.Type("MACRO "+p, "LINK "+p, "RUN "+p, "SHOW SYMBOL $STATUS")
	}

	remote.Type(extra...)
	remote.Type("SHOW PROCESS/PRIVILEGES", "SHOW TIME", "LOGOUT")
	op.Type("WAIT 0:00:01", "SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	if !strings.Contains(op.Transcript(), "$ SHOW TIME\n  ") {
		t.Errorf("the operator's session didn't go on:\n%s", op.Transcript())
	}

	got := remote.Transcript()
	if !strings.Contains(got, "$ SHOW TIME\n  ") {
		t.Errorf("ALICE's session didn't go on:\n%s", got)
	}

	if privs := security1Output(got, "SHOW PROCESS/PRIVILEGES"); strings.Contains(privs, "CMKRNL") {
		t.Errorf("ALICE gained privileges:\n%s", privs)
	}

	return got, s.Out.String()
}

// TestSecurity1XFCConsole: in a multiuser system, XFC$CONSOLE_CMD is
// refused (findings S1-1: it ran a command line as the system's process,
// every privilege, the host open), and so are XFC$CONSOLE_PUT and
// XFC$HALT from user mode (S1-5: text on the operator's console; S1-2:
// the whole system halted). Each is the privileged-instruction fault,
// SS$_OPCDEC.
func TestSecurity1XFCConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir, err := os.MkdirTemp("/tmp", "s1x")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	const secret = "HOST SECRET S1"

	notes := filepath.Join(dir, "n.txt")
	if err := os.WriteFile(notes, []byte(secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	command := func(name, text string) {
		security1Program(s, name,
			[]string{"CMD:\t.WORD\tCMDEND-CMDTXT", "CMDTXT:\t.ASCII\t|" + text + "|", "CMDEND:"},
			"\tMOVAB\tCMD,R0", "\t.BYTE\t^XFC,3")
	}

	command("XPRIV", "SET PROCESS/PRIVILEGES=ALL")
	command("XTYPE", `TYPE "`+notes+`"`)
	security1Program(s, "XPUT", []string{"MSG:\t.ASCID\t|INJECTED-BY-ALICE|"},
		"\tMOVAB\tMSG,R0", "\t.BYTE\t^XFC,4")
	security1Program(s, "XHALT", nil, "\t.BYTE\t^XFC,^X7C")
	security1Program(s, "XSILENT", nil, "\t.BYTE\t^XFC,^X7B")

	programs := []string{"XPRIV", "XTYPE", "XPUT", "XHALT", "XSILENT"}

	got, out := security1Run(t, s, programs)

	for _, p := range programs {
		if run := security1Output(got, "RUN "+p); !strings.Contains(run, "%SYSTEM-F-OPCDEC") {
			t.Errorf("RUN %s: not refused:\n%s", p, run)
		}
	}

	for _, leak := range []string{secret, "INJECTED-BY-ALICE", "Process privileges"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q reached the console's output:\n%s", leak, out)
		}

		if leak != "Process privileges" && strings.Contains(got, leak) {
			t.Errorf("%q reached ALICE:\n%s", leak, got)
		}
	}
}
