//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The single-user console at a terminal, end to end
// (docs/planning/PHASE-152 - one footing.md, subtask 6): govax at a
// pseudo-terminal, its host terminal raw and read by govax's own
// terminal driver (drivenconsole.go), as a multiuser system's console
// is. The keys are typed as a terminal sends them, and what govax writes
// is checked as the terminal receives it.

// typeKeys types keys as they are, with no Return.
func (g *ptyGovax) typeKeys(keys string) {
	g.t.Helper()

	if _, err := g.master.WriteString(keys); err != nil {
		g.t.Fatal(err)
	}
}

// The driver's echo of Ctrl/C and Ctrl/Y: Interrupt in reverse video,
// the cursor put back, and a new line (VMS 7.1's, testdata/tt143).
const ptyInterrupt = "\x1b7\x1b[7m Interrupt \x1b[m\x1b8\n\n"

// consoleFiles writes the test's programs into a new directory, govax's
// working directory: LOOP, which never ends, and ASK, which reads lines
// with LIB$GET_INPUT until Ctrl/Z.
func consoleFiles(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	files := map[string][]string{
		"loop.mar": {
			"        .TITLE  LOOP",
			"        .ENTRY  START,^M<>",
			"10$:    BRB     10$",
			"        .END    START",
		},
		"ask.mar": {
			"        .TITLE  ASK",
			"        .PSECT  DATA,WRT,NOEXE",
			"BUF:    .BLKB   80",
			"DESC:   .WORD   80",
			"        .BYTE   14,1",
			"        .ADDRESS BUF",
			"PRM:    .ASCID  /Line? /",
			"        .PSECT  CODE,NOWRT,EXE",
			"        .ENTRY  START,^M<>",
			"10$:    PUSHAQ  PRM",
			"        PUSHAQ  DESC",
			"        CALLS   #2,G^LIB$GET_INPUT",
			"        BLBS    R0,10$",
			"        RET",
			"        .END    START",
		},
	}

	for name, lines := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// TestConsoleKeyBeforeImage: Ctrl/C or Ctrl/Y typed straight after the
// Return of RUN, before the image has begun, stops the image as it
// begins. The terminal echoes Interrupt for the key at once; the image,
// which loops for ever, must not then run on as if nothing had been
// typed. (A Ctrl/C there used to be forgotten when the image began, and
// TestConsoleTerminalKeys, which types its Ctrl/C as soon as it sees
// RUN's echo, hung now and then on a busy host.)
func TestConsoleKeyBeforeImage(t *testing.T) {
	t.Parallel()

	dir := consoleFiles(t)

	proc := "$ WAIT 0:5:0\n$ WRITE SYS$OUTPUT \"AFTER THE WAIT\"\n"
	if err := os.WriteFile(filepath.Join(dir, "w.com"), []byte(proc), 0o600); err != nil {
		t.Fatal(err)
	}

	proc = "$ RUN LOOP\n$ WRITE SYS$OUTPUT \"AFTER THE IMAGE\"\n"
	if err := os.WriteFile(filepath.Join(dir, "r.com"), []byte(proc), 0o600); err != nil {
		t.Fatal(err)
	}

	g := startPTYCommand(t, asGovaxAt(t, t.TempDir(), dir))

	g.expect("$ ")
	g.typeLine("MACRO LOOP")
	g.expect("$ ")
	g.typeLine("LINK LOOP")
	g.expect("$ ")

	// The Return and the key in one write: the key is there before DCL
	// has looked at the command.
	g.typeKeys("RUN LOOP\r\x03")
	g.expect(ptyInterrupt)
	g.expect("$ ")

	// Ctrl/Y leaves the image at DCL's Ctrl/Y level. A RUN typed there
	// ends the paused image and runs another, which a key typed with
	// the RUN's Return stops as well. STOP ends the last.
	g.typeKeys("RUN LOOP\r\x19")
	g.expect(ptyInterrupt)
	g.expect("$ ")
	g.typeKeys("RUN LOOP\r\x03")
	g.expect(ptyInterrupt)
	g.expect("$ ")
	g.typeKeys("RUN LOOP\r\x19")
	g.expect(ptyInterrupt)
	g.expect("$ ")
	g.typeLine("STOP")
	g.expect("$ ")

	// A WAIT ends for a key typed with its Return.
	g.typeKeys("WAIT 0:5:0\r\x03")
	g.expect(ptyInterrupt)
	g.expect("$ ")

	// A procedure is at its Ctrl/Y level; a RUN typed there ends the
	// procedure and runs, and a key typed with its Return stops it.
	g.typeKeys("@W\r\x19")
	g.expect(ptyInterrupt)
	g.expect("$ ")
	g.typeKeys("RUN LOOP\r\x03")
	g.expect(ptyInterrupt)
	g.expect("$ ")

	// The same with the procedure's image paused beneath the level.
	g.typeKeys("@R\r\x19")
	g.expect(ptyInterrupt)
	g.expect("$ ")
	g.typeKeys("RUN LOOP\r\x03")
	g.expect(ptyInterrupt)
	g.expect("$ ")

	// A key typed at the prompt is the line's alone, and doesn't stop
	// the command typed next.
	g.typeKeys("HALF\x03")
	g.expect("HALF\n" + ptyInterrupt + "$ ")
	g.typeLine(`WRITE SYS$OUTPUT "AFTER"`)
	g.expect("\nAFTER\n$ ")

	g.typeLine("LOGOUT")

	if status := g.exitStatus(); status != 0 {
		t.Errorf("govax exited %d\n%s", status, g.text())
	}

	if strings.Contains(g.text(), "AFTER THE WAIT") || strings.Contains(g.text(), "AFTER THE IMAGE") {
		t.Errorf("the procedure went on after a RUN at its Ctrl/Y level\n%s", g.text())
	}
}

// TestConsoleTerminalKeys is single-user govax's keys at a terminal: the
// editing keys, recall at $, DBG>, and ASM>, Ctrl/C and Ctrl/Y at the
// prompt and in an image, a program's read with its one-line recall, a
// broadcast while a line is typed, and SET TERMINAL/WIDTH's wrap.
func TestConsoleTerminalKeys(t *testing.T) {
	t.Parallel()

	g := startPTYCommand(t, asGovaxAt(t, t.TempDir(), consoleFiles(t)))

	g.expect("$ ")

	// Left over the X, overstrike (DCL's default) puts B in its place;
	// Ctrl/U drops a line; DEL erases the character before the cursor.
	g.typeLine(`WRITE SYS$OUTPUT "AXC"` + "\x1b[D\x1b[D\x1b[DB")
	g.expect("\nABC\n$ ")
	g.typeLine("JUNK\x15" + `WRITE SYS$OUTPUT "U"`)
	g.expect("\nU\n$ ")
	g.typeLine(`WRITE SYS$OUTPUT "DELX` + "\x7f\"")
	g.expect("\nDEL\n$ ")

	// Up, and Ctrl/B, recall DCL's last command.
	g.typeLine("\x1b[A")
	g.expect("\nDEL\n$ ")
	g.typeLine("\x02")
	g.expect("\nDEL\n$ ")

	// The debugger's and the assembler's prompts recall their own lines.
	g.typeLine("SYSDEBUG")
	g.expect("DBG> ")
	g.typeLine("EVALUATE 40+2") // hexadecimal, the debugger's radix
	g.expect("00000042\n")
	g.typeLine("\x1b[A")
	g.expect("EVALUATE 40+2")
	g.expect("00000042\n")
	g.typeLine("ASM")
	g.expect("ASM> ")
	g.typeLine("NOP")
	g.expect("ASM> ")
	g.typeLine("\x1b[A")
	g.expect("ASM> ")
	g.typeLine("END")
	g.expect("DBG> ")
	g.typeLine("EXIT")
	g.expect("$ ")

	// Ctrl/C and Ctrl/Y at the prompt drop the line typed.
	g.typeKeys("HALF\x03")
	g.expect("HALF\n" + ptyInterrupt + "$ ")
	g.typeKeys("HALF\x19")
	g.expect("HALF\n" + ptyInterrupt + "$ ")

	// Ctrl/Y in an image gives DCL's Ctrl/Y level; Ctrl/C ends it.
	g.typeLine("MACRO LOOP")
	g.expect("$ ")
	g.typeLine("LINK LOOP")
	g.expect("$ ")
	g.typeLine("RUN LOOP")
	g.expect("RUN LOOP\n")
	g.typeKeys("\x19")
	g.expect(ptyInterrupt + "$ ")
	g.typeLine("STOP")
	g.expect("$ ")
	g.typeLine("RUN LOOP")
	g.expect("RUN LOOP\n")
	g.typeKeys("\x03")
	g.expect(ptyInterrupt)
	g.expect("$ ")

	// A program's read: edited by the driver, Up recalls the last line,
	// Ctrl/Z is the end of file.
	g.typeLine("MACRO ASK")
	g.expect("$ ")
	g.typeLine("LINK ASK")
	g.expect("$ ")
	g.typeLine("RUN ASK")
	g.expect("Line? ")
	g.typeLine("ONE")
	g.expect("Line? ")
	g.typeLine("\x1b[A")
	g.expect("ONE\nLine? ")
	g.typeKeys("\x1a")
	g.expect(" Exit ")
	g.expect("%RMS-E-EOF")
	g.expect("$ ")

	// A broadcast while a line is typed: the notice on lines of its own,
	// then the prompt and the line again, to be finished.
	g.typeLine("SPAWN/NOWAIT/NOTIFY WAIT 00:00:01")
	g.expect("$ ")
	g.typeKeys(`WRITE SYS$OUTPUT "BRO`)
	g.expect("has completed\n")
	g.expect(`$ WRITE SYS$OUTPUT "BRO`)
	g.typeLine(`KEN"`)
	g.expect("\nBROKEN\n$ ")

	// SET TERMINAL/WIDTH=20 wraps the echo of a long line at its 20th
	// column, and the output's (/WRAP, the default).
	g.typeLine("SET TERMINAL/WIDTH=20")
	g.expect("$ ")
	g.typeLine(`WRITE SYS$OUTPUT "ABCDEFGHIJKLMNOPQRSTUVWXYZ"`)
	g.expect("WRITE SYS$OUTPUT \"\nABCDEFGHIJKLMNOPQRST\nUVWXYZ\"\nABCDEFGHIJKLMNOPQRST\nUVWXYZ\n$ ")

	g.typeLine("LOGOUT")

	if status := g.exitStatus(); status != 0 {
		t.Errorf("exit status %d:\n%s", status, g.text())
	}
}

// TestConsoleRecallAcrossRuns: each prompt's lines are kept in the
// history files between runs (docs/planning/PHASE-152 - one footing.md,
// D.3): a second govax with the same home recalls the first's lines at
// $, at SYSDBG>, and at ASM>, and RECALL/ALL lists the first's commands.
func TestConsoleRecallAcrossRuns(t *testing.T) {
	t.Parallel()

	home := t.TempDir()

	g := startPTYCommand(t, asGovaxAt(t, home, ""))
	g.expect("$ ")
	g.typeLine(`WRITE SYS$OUTPUT "FIRST RUN"`)
	g.expect("$ ")
	g.typeLine("SYSDEBUG")
	g.expect("DBG> ")
	g.typeLine("EVALUATE 6*7")
	g.expect("DBG> ")
	g.typeLine("ASM")
	g.expect("ASM> ")
	g.typeLine("NOP")
	g.expect("ASM> ")
	g.typeLine("END")
	g.expect("DBG> ")
	g.typeLine("EXIT")
	g.expect("$ ")
	g.typeLine("LOGOUT")

	if status := g.exitStatus(); status != 0 {
		t.Fatalf("the first run's exit status %d:\n%s", status, g.text())
	}

	g = startPTYCommand(t, asGovaxAt(t, home, ""))
	g.expect("$ ")
	g.typeLine("RECALL/ALL")
	g.expect(`WRITE SYS$OUTPUT "FIRST RUN"`)
	g.expect("$ ")

	// The first run's lines at DBG> were EVALUATE, ASM, and EXIT, so
	// Up three times is its EVALUATE; at ASM> they were NOP and END, so
	// Up twice is its NOP. Each is entered, and its result seen.
	g.typeLine("SYSDEBUG")
	g.expect("DBG> ")
	g.typeLine("\x1b[A\x1b[A\x1b[A")
	g.expect("EVALUATE 6*7")
	g.expect("0000002A\n")
	g.typeLine("ASM")
	g.expect("ASM> ")
	g.typeLine("\x1b[A\x1b[A")
	g.expect("NOP")
	g.expect("ASM> ")
	g.typeLine("END")
	g.expect("DBG> ")
	g.typeLine("EXIT")
	g.expect("$ ")
	g.typeLine("LOGOUT")

	if status := g.exitStatus(); status != 0 {
		t.Errorf("the second run's exit status %d:\n%s", status, g.text())
	}
}

// TestConsoleOneShotAtTerminal: a one-shot command at a terminal, its
// output the terminal too, is driven (D.10): INQUIRE's reply is edited
// by the driver (Left, then overstrike), and govax ends after it.
func TestConsoleOneShotAtTerminal(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	proc := "$ INQUIRE NAME \"Name\"\n$ WRITE SYS$OUTPUT \"NAME=\",NAME\n"
	if err := os.WriteFile(filepath.Join(dir, "ask.com"), []byte(proc), 0o600); err != nil {
		t.Fatal(err)
	}

	g := startPTYCommand(t, asGovaxAt(t, t.TempDir(), dir, "@ASK.COM"))
	g.expect("Name: ")
	g.typeLine("JON\x1b[DH")
	g.expect("NAME=JOH\n")

	if status := g.exitStatus(); status != 0 {
		t.Errorf("exit status %d:\n%s", status, g.text())
	}

	if raw := g.raw(); !strings.Contains(raw, "JON\bH") {
		t.Errorf("the reply's echo isn't the driver's:\n%q", raw)
	}
}
