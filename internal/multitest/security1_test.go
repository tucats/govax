package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/registers"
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

	got, _, out := security1Sessions(t, s, programs, extra...)

	return got, out
}

// security1Sessions is security1Run, returning the operator's transcript
// too, between ALICE's and the machine's console output.
func security1Sessions(t *testing.T, s *multitest.System, programs []string, extra ...string) (remoteText, operatorText, out string) {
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

	return got, op.Transcript(), s.Out.String()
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

// TestSecurity1CHMK: in a multiuser system, CHMK and CHME answer
// SS$_ILLSER, as VMS answers a change mode code with no service behind
// it (finding S1-3): the microkernel's dispatcher, which ran halt, quit,
// and EXE$READ and EXE$WRITE in kernel mode on the caller's own argument
// list, is out of reach. CHMK #4 would have read the executive stack, a
// page user mode can't read; CHMK #1 and #7 halted the system.
func TestSecurity1CHMK(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	esp := s.C.CPU.PR(registers.ESP) - 16

	chm := func(name, instruction string, args string) {
		var data []string
		body := []string{}

		if args != "" {
			data = []string{"ARGS:\t.LONG\t" + args}
			body = append(body, "\tMOVL\tAP,R4", "\tMOVAL\tARGS,AP")
		}

		body = append(body, "\t"+instruction)

		if args != "" {
			body = append(body, "\tMOVL\tR4,AP")
		}

		security1Program(s, name, data, body...)
	}

	chm("CHMK0", "CHMK\t#0", "")
	chm("CHMK1", "CHMK\t#1", "")
	chm("CHMK4", "CHMK\t#4", fmt.Sprintf("3,1,^X%08X,16", esp))
	chm("CHMK3", "CHMK\t#3", fmt.Sprintf("3,0,^X%08X,16", esp))
	chm("CHME", "CHME\t#0", "")
	chm("CHMK7", "CHMK\t#7", "")

	programs := []string{"CHMK0", "CHMK1", "CHMK4", "CHMK3", "CHME", "CHMK7"}

	got, _ := security1Run(t, s, programs)

	for _, p := range programs {
		status := security1Output(got, "SHOW SYMBOL $STATUS")
		_, after, _ := strings.Cut(got, "$ RUN "+p+"\n")

		if run, _, _ := strings.Cut(after, "\n$ SHOW SYMBOL"); !strings.Contains(run, "ILLSER") {
			t.Errorf("RUN %s: not SS$_ILLSER:\n%s\n%s", p, run, status)
		}
	}
}

// TestSecurity1ReadTerminal: a program's read(0, ...) (DECC$READ, which
// is EXE$READ) waits for its line as other terminal reads do, while the
// other sessions run (finding S1-4: it read the terminal in place, which
// stopped the whole machine until the line came).
func TestSecurity1ReadTerminal(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]RD.MAR",
		"\t.TITLE\tRD",
		"\t.PSECT\tDATA,NOEXE,WRT",
		"BUF:\t.BLKB\t80",
		"\t.PSECT\tCODE,EXE,NOWRT",
		"\t.ENTRY\tSTART,^M<>",
		"\tPUSHL\t#80",
		"\tPUSHAB\tBUF",
		"\tPUSHL\t#0",
		"\tCALLS\t#3,G^DECC$READ",
		"\tRET",
		"\t.END\tSTART")

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SET NOON", "MACRO RD", "LINK RD")
	remote.Type("RUN RD")
	// The line is typed only once the operator's session has gone on
	// while the program waits for it.
	remote.TypeWhen(func() bool { return strings.Contains(op.Transcript(), "OPERATOR WENT ON") },
		"HELLO\r")
	remote.Type("SHOW SYMBOL $STATUS", "LOGOUT")
	op.Type(`WRITE SYS$OUTPUT "OPERATOR WENT ON"`, "WAIT 0:00:01", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	// DECC$READ's R0 is the count of the line it read, HELLO's 5 and its
	// newline.
	if got := security1Output(remote.Transcript(), "SHOW SYMBOL $STATUS"); !strings.Contains(got, `"%X00000006"`) {
		t.Errorf("the read didn't get its line:\n%s", remote.Transcript())
	}
}
