package corevms

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/rms"
)

// recordReader is a process at env's driven terminal reading records as
// RMS's $GET does (ReadTerminalRecord), the read made again while it
// waits, as the service is.
func recordReader(t *testing.T, env *Environment) func(read rms.TerminalRead) (rms.TerminalRecord, error) {
	t.Helper()

	p := newProcess(t, env)
	p.terminal = env.terminal

	return func(read rms.TerminalRead) (rms.TerminalRecord, error) {
		rec, handled, err := p.ReadTerminalRecord(read)
		if !handled {
			t.Fatal("a driven terminal's record read wasn't handled")
		}

		p.enterWait(errors.Is(err, ErrWait))

		return rec, err
	}
}

// TestRecordRead_terminator: a record read gives its line and the
// terminator that ended it, its prompt at the left margin written with
// no carriage return before it (testdata/get190's G03).
func TestRecordRead_terminator(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	read := recordReader(t, env)

	if _, err := read(rms.TerminalRead{MaxLen: 80, Prompt: "G> "}); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	line.Feed("abc\r")
	env.pollEvents()

	rec, err := read(rms.TerminalRead{MaxLen: 80, Prompt: "G> "})
	if err != nil || string(rec.Data) != "abc" || string(rec.Terminator) != "\r" || rec.Status != rms.TerminalEnded {
		t.Errorf("the record %+v, %v; want abc ended by Return", rec, err)
	}

	if got := line.TakeOutput(); got != "G> abc\r\n" {
		t.Errorf("echoed %q, want the prompt and abc", got)
	}
}

// TestRecordRead_options: RAB$V_CVT makes the record upper case, and
// RAB$V_RNE echoes nothing and leaves the row open, the next record
// owed CR LF (G16, G17).
func TestRecordRead_options(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	read := recordReader(t, env)

	line.Feed("abc\r")

	if rec, err := read(rms.TerminalRead{MaxLen: 80, Upcase: true}); err != nil || string(rec.Data) != "ABC" {
		t.Errorf("CVT: %q, %v; want ABC", rec.Data, err)
	}

	line.TakeOutput()
	line.Feed("secret\r")

	if rec, err := read(rms.TerminalRead{MaxLen: 80, Prompt: "G> ", NoEcho: true}); err != nil || string(rec.Data) != "secret" {
		t.Errorf("RNE: %q, %v; want secret", rec.Data, err)
	}

	// No carriage return before the prompt, though Return's echo left
	// one owed: G17's prompt followed DCL's command so.
	if got := line.TakeOutput(); got != "G> " {
		t.Errorf("RNE echoed %q, want the prompt alone", got)
	}

	if !env.terminal.drv.cursor.crlfOwed {
		t.Error("the open row owes the next record nothing")
	}
}

// TestRecordRead_ctrlZ: Ctrl/Z after text ends the record, and the next
// read is end of file at once, with neither its prompt nor Exit written
// (G14); Ctrl/Z alone is end of file (G13).
func TestRecordRead_ctrlZ(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	read := recordReader(t, env)

	line.Feed("ab\x1a")

	rec, err := read(rms.TerminalRead{MaxLen: 80, Prompt: "G> "})
	if err != nil || string(rec.Data) != "ab" || string(rec.Terminator) != "\x1a" || rec.Status != rms.TerminalEnded {
		t.Fatalf("the record %+v, %v; want ab ended by Ctrl/Z", rec, err)
	}

	line.TakeOutput()

	if rec, err := read(rms.TerminalRead{MaxLen: 80, Prompt: "2> "}); err != nil || rec.Status != rms.TerminalEndOfFile {
		t.Errorf("the next read %+v, %v; want end of file", rec, err)
	}

	if got := line.TakeOutput(); got != "" {
		t.Errorf("the end of file wrote %q, want nothing", got)
	}

	line.Feed("\x1a")

	if rec, err := read(rms.TerminalRead{MaxLen: 80}); err != nil || rec.Status != rms.TerminalEndOfFile {
		t.Errorf("Ctrl/Z alone: %+v, %v; want end of file", rec, err)
	}
}

// TestRecordRead_notDriven: a terminal the host edits isn't the record
// read's: RMS reads its bytes.
func TestRecordRead_notDriven(t *testing.T) {
	env, _ := fixture()

	if _, handled, _ := env.ReadTerminalRecord(rms.TerminalRead{MaxLen: 80}); handled {
		t.Error("a terminal the host edits was read as a driven one")
	}
}
