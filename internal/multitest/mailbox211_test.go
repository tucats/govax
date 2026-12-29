package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDCLMailbox211 is DCL's OPEN, READ, WRITE, and CLOSE of a mailbox
// (docs/planning/PHASE-211 - deviations round.md, subtask 4), between two
// users' command procedures:
//
//   - ALICE's program makes a permanent mailbox, DCLBOX, that the world
//     may not use. Her procedure opens it to write and writes two
//     records. Each WRITE finishes when its message has been read, as
//     RMS's $PUT of a mailbox does, so she waits for BOB.
//   - BOB's procedure opens the mailbox to read and reads until the end
//     of the file. His first READ may come before her first WRITE, and
//     then he waits for her.
//   - ALICE's second program writes an end-of-file message, which ends
//     BOB's loop at his READ/END_OF_FILE label.
//   - CAROL, in another group, is refused the mailbox with RMS$_PRV.
func TestDCLMailbox211(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := corevms.UserAccount{Name: "CAROL", UIC: 0o300<<16 | 0o1}
	maker := alice
	maker.Privileges = privilegeMask(t, "TMPMBX", "NETMBX", "PRMMBX", "SYSNAM")

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{maker, bob, carol}})

	// MKBOX makes the mailbox. PROMSK's set bits deny: ^XF000 denies the
	// world everything and leaves system, owner, and group their access.
	s.WriteFile("DUA1:[ALICE]MKBOX.MAR",
		"        .TITLE  MKBOX",
		"        .PSECT  DATA,NOEXE,WRT",
		"CHAN:   .BLKW   1",
		"NAME:   .ASCID  /DCLBOX/",
		"        .PSECT  CODE,EXE,NOWRT",
		"        .ENTRY  START,^M<>",
		"        $CREMBX_S PRMFLG=#1,CHAN=CHAN,MAXMSG=#64,PROMSK=#^XF000,LOGNAM=NAME",
		"        RET",
		"        .END    START")

	// WREOF writes an end-of-file message without waiting for its reader
	// (IO$M_NOW).
	s.WriteFile("DUA1:[ALICE]WREOF.MAR",
		"        .TITLE  WREOF",
		"        $IODEF",
		"        .PSECT  DATA,NOEXE,WRT",
		"CHAN:   .BLKW   1",
		"NAME:   .ASCID  /DCLBOX/",
		"        .PSECT  CODE,EXE,NOWRT",
		"        .ENTRY  START,^M<>",
		"        $ASSIGN_S DEVNAM=NAME,CHAN=CHAN",
		"        BLBC    R0,10$",
		"        $QIOW_S CHAN=CHAN,FUNC=#IO$_WRITEOF!IO$M_NOW",
		"10$:    RET",
		"        .END    START")

	s.WriteFile("DUA1:[ALICE]SEND.COM",
		`$ OPEN/WRITE OUT DCLBOX`,
		`$ WRITE OUT "first record"`,
		`$ WRITE SYS$OUTPUT "FIRST WAS READ"`,
		`$ WRITE OUT "second ", "record"`,
		`$ WRITE SYS$OUTPUT "SECOND WAS READ"`,
		`$ CLOSE OUT`,
		`$ RUN WREOF`)

	s.WriteFile("DUA1:[BOB]RECV.COM",
		`$ OPEN/READ IN DCLBOX`,
		`$ LOOP:`,
		`$ READ/END_OF_FILE=DONE IN LINE`,
		`$ WRITE SYS$OUTPUT "GOT <", LINE, ">"`,
		`$ GOTO LOOP`,
		`$ DONE:`,
		`$ CLOSE IN`,
		`$ WRITE SYS$OUTPUT "END OF THE MAILBOX"`)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET PROCESS/PRIVILEGES=(PRMMBX,SYSNAM)", "MACRO MKBOX", "LINK MKBOX", "MACRO WREOF", "LINK WREOF", "RUN MKBOX")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	// The mailbox is there. CAROL is refused it; BOB and ALICE exchange
	// their records.
	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("OPEN/READ IN DCLBOX", "LOGOUT")

	// ALICE writes first, with no one reading: her WRITE waits, and the
	// system is idle with her procedure not yet past it.
	a.Type("@SEND")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\nALICE:\n%s", err, a.Transcript())
	}

	if strings.Contains(a.Transcript(), "FIRST WAS READ") {
		t.Fatalf("ALICE's WRITE didn't wait for a reader:\n%s", a.Transcript())
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("@RECV", "LOGOUT")
	a.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\nALICE:\n%s\nBOB:\n%s", err, a.Transcript(), b.Transcript())
	}

	for _, want := range []string{"FIRST WAS READ\n", "SECOND WAS READ\n"} {
		if !strings.Contains(a.Transcript(), want) {
			t.Errorf("ALICE: want %q in:\n%s", want, a.Transcript())
		}
	}

	if strings.Contains(a.Transcript(), "%") {
		t.Errorf("ALICE: a message:\n%s", a.Transcript())
	}

	if want := "GOT <first record>\nGOT <second record>\nEND OF THE MAILBOX\n"; !strings.Contains(b.Transcript(), want) {
		t.Errorf("BOB: want %q in:\n%s", want, b.Transcript())
	}

	if want := "%DCL-E-OPENIN, error opening DCLBOX as input\n-RMS-E-PRV, "; !strings.Contains(c.Transcript(), want) {
		t.Errorf("CAROL: want %q in:\n%s", want, c.Transcript())
	}
}
