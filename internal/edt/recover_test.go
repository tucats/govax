package edt

import (
	"slices"
	"strings"
	"testing"
)

// EDIT/EDT/RECOVER (recover.go; testdata/edt171b's R01 to R08), worked by
// hand from the capture's forms over the test's letter. multitest's
// TestEDTRecover replays a journal through RMS.

// recoverFiles is a journalFiles whose OpenJournal gives records, or
// openErr; opened records how it was asked ("spec input write").
type recoverFiles struct {
	*journalFiles

	records []string
	openErr error
	opened  []string
}

func (f *recoverFiles) OpenJournal(spec, input string, write bool) ([]string, Journal, error) {
	w := "nowrite"
	if write {
		w = "write"
	}

	f.opened = append(f.opened, spec+" "+input+" "+w)

	if f.openErr != nil {
		return nil, nil, f.openErr
	}

	if !write {
		return f.records, nil, nil
	}

	j := &fakeJournal{records: slices.Clone(f.records)}
	f.journals = append(f.journals, j)

	return f.records, j, nil
}

func newRecoverFiles(records ...string) *recoverFiles {
	return &recoverFiles{journalFiles: newJournalFiles(), records: records}
}

// recoverRun runs EDIT/EDT/RECOVER over files at an interactive terminal,
// giving back its status and output.
func recoverRun(t *testing.T, files *recoverFiles, opts Options, reads ...Input) (uint32, string) {
	t.Helper()

	term := &fakeTerminal{reads: reads, interactive: true}
	opts.Files = files
	opts.Input = "LETTER.TXT"
	opts.Recover = true

	return Run(term, opts), term.out.String()
}

// TestRecoverLineMode is R01's replay over the letter: each record written
// as read, its output after it but no current line after INSERT or
// DELETE and no SUBSTITUTE count; the insert state's lines and its ^Z
// written; a QUIT/SAVE written with QUIT's empty line and not done (R05);
// then the current line, and the session going on, journaling after the
// records it replayed.
func TestRecoverLineMode(t *testing.T) {
	t.Parallel()

	files := newRecoverFiles(
		"TYPE WHOLE", "INSERT 2;inserted above line 2", "SUBSTITUTE/meeting/party/ WHOLE", "DELETE 3",
		"INSERT END", "Yours,", "^Z", "QUIT/SAVE", "TYPE 1")

	status, out := recoverRun(t, files, Options{}, line("TYPE WHOLE"), line("QUIT"))

	want := "\rTYPE WHOLE\n" +
		"    1       Dear Pat,\n    2       The meeting\n    3       Regards\n[EOB]\n" +
		"INSERT 2;inserted above line 2\n" +
		"SUBSTITUTE/meeting/party/ WHOLE\n    2       The party\n" +
		"DELETE 3\n1 line deleted\n" +
		"INSERT END\nYours,\n^Z\n" +
		"QUIT/SAVE\n\n" +
		"TYPE 1\n    1       Dear Pat,\n" +
		"    1       Dear Pat,\n" +
		"\r    1       Dear Pat,\n    1.1     inserted above line 2\n    2       The party\n    3       Yours,\n[EOB]\n" +
		"\r\n" + reset

	if status != StatusSuccess || out != want {
		t.Errorf("status %#x, output\n%q\nwant\n%q", status, out, want)
	}

	if want := []string{" DUA1:[EDT]LETTER.TXT;1 write"}; !slices.Equal(files.opened, want) {
		t.Errorf("opened %q, want %q", files.opened, want)
	}

	j := files.journals[0]
	if want := append(slices.Clone(files.records), "TYPE WHOLE", "QUIT"); !slices.Equal(j.records, want) || !j.deleted {
		t.Errorf("journal %q (deleted %v), want %q deleted", j.records, j.deleted, want)
	}
}

// TestRecoverForms is the rest: no journal (OPENIN, EDT ends before the
// startup file), /NOJOURNAL and /READ_ONLY (replayed, nothing written),
// the startup file first (R07), and an empty journal.
func TestRecoverForms(t *testing.T) {
	t.Parallel()

	t.Run("no journal", func(t *testing.T) {
		t.Parallel()

		files := newRecoverFiles()
		files.openErr = &OpenError{Text: "%EDT-F-OPENIN, error opening DUA1:[EDT]LETTER.JOU; as input\n-RMS-E-FNF, file not found", Status: 0x1085109C}
		files.commands = map[string][]string{"EDTINI " + commandDefault: {"SHOW COMMAND"}}

		status, out := recoverRun(t, files, Options{})
		if want := "\r" + files.openErr.(*OpenError).Text + "\n"; status != 0x1085109C || out != want {
			t.Errorf("status %#x, output %q, want %q", status, out, want)
		}

		if len(files.commandsRead) != 0 || len(files.asked) != 0 {
			t.Errorf("startup files read %q, journals made %q", files.commandsRead, files.asked)
		}
	})

	for _, opts := range []Options{{Journal: FileOption{Given: true, Negated: true}}, {ReadOnly: true}} {
		t.Run("nothing written", func(t *testing.T) {
			t.Parallel()

			files := newRecoverFiles("INSERT 1;x")

			_, out := recoverRun(t, files, opts, line("QUIT"))
			if want := "\rINSERT 1;x\n    1       Dear Pat,\n\r\n" + reset; out != want {
				t.Errorf("output %q, want %q", out, want)
			}

			if len(files.journals) != 0 || len(files.asked) != 0 || files.opened[0] != " DUA1:[EDT]LETTER.TXT;1 nowrite" {
				t.Errorf("journals %d, made %q, opened %q", len(files.journals), files.asked, files.opened)
			}
		})
	}

	t.Run("the startup file first", func(t *testing.T) {
		t.Parallel()

		files := newRecoverFiles("SET WRAP 34", "INSERT;typed")
		files.commands = map[string][]string{"EDTINI " + commandDefault: {"SET WRAP 33", "INSERT;from EDTINI", "SHOW COMMAND"}}

		_, out := recoverRun(t, files, Options{}, line("SHOW WRAP"), line("TYPE WHOLE"))

		want := "\rEDTINI\nSET WRAP 34\nINSERT;typed\n    1       Dear Pat,\n" +
			"\r34\n" +
			"\r    0.1     from EDTINI\n    0.2     typed\n    1       Dear Pat,\n    2       The meeting\n    3       Regards\n[EOB]\n"
		if out != want {
			t.Errorf("output\n%q\nwant\n%q", out, want)
		}
	})

	t.Run("an empty journal", func(t *testing.T) {
		t.Parallel()

		_, out := recoverRun(t, newRecoverFiles(), Options{})
		if want := "\r    1       Dear Pat,\n"; out != want {
			t.Errorf("output %q, want %q", out, want)
		}
	})
}

// TestReplayKeys is the journal's records read as keys: one stream, an
// escape sequence cut between records joined again, an empty record
// passed over, and a line read after keys taking the rest of a record.
func TestReplayKeys(t *testing.T) {
	t.Parallel()

	r := &replay{records: []string{"ab\x1b", "[B", "", "\x1bOP\x1bO", "wSET", "x"}}

	var keys []string

	for range 5 {
		k, ok := r.key()
		if !ok {
			t.Fatalf("keys ran out after %q", keys)
		}

		keys = append(keys, k)
	}

	if want := []string{"a", "b", "\x1b[B", "\x1bOP", "\x1bOw"}; !slices.Equal(keys, want) {
		t.Errorf("keys %q, want %q", keys, want)
	}

	if text, _ := r.line(); text != "SET" {
		t.Errorf("line %q, want the rest of the record, %q", text, "SET")
	}

	if text, _ := r.line(); text != "x" {
		t.Errorf("line %q, want %q", text, "x")
	}

	if r.more() {
		t.Errorf("records left")
	}
}

// TestRecoverScreen is R06: CHANGE replayed, its keys done on the screen;
// at their end the screen is left and entered again, and the terminal's
// keys go on there; back in line mode no start is shown. The new keys
// are journaled after the old.
func TestRecoverScreen(t *testing.T) {
	t.Parallel()

	files := newRecoverFiles("CHANGE", "\x1b[B", "x")
	term := &keyTerminal{
		fakeTerminal: fakeTerminal{interactive: true, reads: []Input{line("TYPE 2"), line("QUIT/SAVE")}},
		keys:         []Input{line("y"), line("\x1a")},
	}

	Run(term, Options{Input: "LETTER.TXT", Files: files, Recover: true})

	if len(term.keys) != 0 || len(term.reads) != 0 {
		t.Fatalf("%d keys and %d lines left unread: %q", len(term.keys), len(term.reads), term.out.String())
	}

	j := files.journals[0]
	if want := []string{"CHANGE", "\x1b[B", "x", "y", "\x1a", "TYPE 2", "QUIT/SAVE"}; !slices.Equal(j.records, want) {
		t.Errorf("journal %q, want %q", j.records, want)
	}

	if want := "\r    2       xyThe meeting\n"; !strings.Contains(term.out.String(), want) {
		t.Errorf("no %q in the output:\n%q", want, term.out.String())
	}
}
