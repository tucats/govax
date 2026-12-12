package edt

import (
	"slices"
	"testing"
)

// The journal's records and life (journal.go; testdata/edt171b's J01 to
// J05, R05, R06, C17). multitest's TestEDTJournal writes one through RMS.

// journalFiles is a fakeFiles that keeps journals: each CreateJournal's
// request ("spec input") and the journal it made, or createErr.
type journalFiles struct {
	*fakeFiles

	asked     []string
	journals  []*fakeJournal
	createErr error
}

func (f *journalFiles) CreateJournal(spec, input string) (Journal, error) {
	f.asked = append(f.asked, spec+" "+input)

	if f.createErr != nil {
		return nil, f.createErr
	}

	j := &fakeJournal{}
	f.journals = append(f.journals, j)

	return j, nil
}

// fakeJournal is a journal's records, and how it was closed.
type fakeJournal struct {
	records         []string
	closed, deleted bool
}

func (j *fakeJournal) Append(record []byte) error {
	if j.closed {
		panic("journal written after its close")
	}

	j.records = append(j.records, string(record))

	return nil
}

func (j *fakeJournal) Close() error { j.closed = true; return nil }

func (j *fakeJournal) Delete() error { j.closed, j.deleted = true, true; return nil }

// journalOf runs a session at an interactive terminal over the letter and
// gives back its journal, nil if none was made.
func journalOf(t *testing.T, files *journalFiles, opts Options, reads ...Input) *fakeJournal {
	t.Helper()

	term := &fakeTerminal{reads: reads, interactive: true}
	opts.Files = files
	opts.Input = "LETTER.TXT"

	Run(term, opts)

	switch len(files.journals) {
	case 0:
		return nil
	case 1:
		j := files.journals[0]
		if !j.closed {
			t.Errorf("journal left open")
		}

		return j
	}

	t.Fatalf("%d journals made", len(files.journals))

	return nil
}

func newJournalFiles() *journalFiles {
	return &journalFiles{fakeFiles: &fakeFiles{in: letter(), name: "DUA1:[EDT]LETTER.TXT;2"}}
}

// ctrlZ is Ctrl/Z at a line read.
var ctrlZ = Input{Kind: InputEnd}

// TestJournalRecords is J05's session, written as VMS wrote it: each line
// as typed, the insert state's lines, its Ctrl/Z as "^Z", an empty line
// for RETURN, and Ctrl/C's and Ctrl/Y's cancelled reads as empty lines;
// a Ctrl/Z at the "*" prompt isn't written. A lost session keeps it.
func TestJournalRecords(t *testing.T) {
	t.Parallel()

	files := newJournalFiles()
	j := journalOf(t, files, Options{},
		line("TYPE WHOLE"), line("INSERT 2;inserted above line 2"), line("INSERT END"),
		line("Yours truly,"), line("J. Smith"), ctrlZ, line("SET WRAP 58"), line(""),
		ctrlZ, line("TYPE ."), Input{Kind: InputCancelled}, Input{Kind: InputResumed},
		line("FIND =NOTES"))

	want := []string{
		"TYPE WHOLE", "INSERT 2;inserted above line 2", "INSERT END", "Yours truly,", "J. Smith", "^Z",
		"SET WRAP 58", "", "TYPE .", "", "", "FIND =NOTES",
	}

	if j == nil || !slices.Equal(j.records, want) {
		t.Fatalf("journal %#v, want %q", j, want)
	}

	if j.deleted {
		t.Errorf("a lost session's journal deleted")
	}

	if want := []string{" DUA1:[EDT]LETTER.TXT;1"}; !slices.Equal(files.asked, want) {
		t.Errorf("asked for %q, want %q", files.asked, want)
	}
}

// TestJournalKept is which ends keep the journal and which delete it (J02,
// J04, C17, edt171d's C15): EXIT and QUIT delete it, with /SAVE keep it,
// three Ctrl/Z keep it, and so does a /COMMAND file that isn't there; a
// startup file's QUIT deletes it. /NOJOURNAL and /READ_ONLY make none,
// /NOOUTPUT one.
func TestJournalKept(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		opts     Options
		commands map[string][]string
		reads    []Input
		made     bool
		deleted  bool
		records  []string
	}{
		{name: "EXIT", reads: []Input{line("EXIT")}, made: true, deleted: true, records: []string{"EXIT"}},
		{name: "QUIT", reads: []Input{line("QUIT")}, made: true, deleted: true, records: []string{"QUIT"}},
		{name: "EXIT/SAVE", reads: []Input{line("EXIT/SAVE")}, made: true, records: []string{"EXIT/SAVE"}},
		{name: "QUIT/SAVE", reads: []Input{line("INSERT 1;x"), line("QUIT/SAVE")}, made: true, records: []string{"INSERT 1;x", "QUIT/SAVE"}},
		{name: "three Ctrl/Z", reads: []Input{line("INSERT 1;x"), ctrlZ, ctrlZ, ctrlZ}, made: true, records: []string{"INSERT 1;x"}},
		{name: "a failed QUIT goes on", reads: []Input{line("QUIT/FOO"), line("QUIT/SAVE")}, made: true, records: []string{"QUIT/FOO", "QUIT/SAVE"}},
		{
			name:     "a /COMMAND file that isn't there",
			opts:     Options{Command: FileOption{Given: true, Spec: "NOSUCH"}},
			made:     true,
			records:  []string{},
			commands: map[string][]string{},
		},
		{
			name:     "a startup file's QUIT",
			commands: map[string][]string{"EDTINI " + commandDefault: {"SET WRAP 70", "QUIT"}},
			made:     true,
			deleted:  true,
			records:  []string{},
		},
		{
			name:     "a startup file's lines aren't written",
			commands: map[string][]string{"EDTINI " + commandDefault: {"SET WRAP 70"}},
			reads:    []Input{line("SHOW WRAP")},
			made:     true,
			records:  []string{"SHOW WRAP"},
		},
		{name: "/NOJOURNAL", opts: Options{Journal: FileOption{Given: true, Negated: true}}, reads: []Input{line("QUIT")}},
		{name: "/READ_ONLY", opts: Options{ReadOnly: true}, reads: []Input{line("QUIT")}},
		{
			name:    "/NOOUTPUT",
			opts:    Options{Output: FileOption{Given: true, Negated: true}},
			reads:   []Input{line("QUIT")},
			made:    true,
			deleted: true,
			records: []string{"QUIT"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := newJournalFiles()
			files.commands = tt.commands

			j := journalOf(t, files, tt.opts, tt.reads...)
			if (j != nil) != tt.made {
				t.Fatalf("journal made %v, want %v", j != nil, tt.made)
			}

			if j == nil {
				return
			}

			if j.deleted != tt.deleted {
				t.Errorf("deleted %v, want %v", j.deleted, tt.deleted)
			}

			if len(j.records) != 0 || len(tt.records) != 0 {
				if !slices.Equal(j.records, tt.records) {
					t.Errorf("records %q, want %q", j.records, tt.records)
				}
			}
		})
	}
}

// TestJournalName is what the Journaler is asked for: /JOURNAL's file and
// the input's name.
func TestJournalName(t *testing.T) {
	t.Parallel()

	files := newJournalFiles()
	journalOf(t, files, Options{Journal: FileOption{Given: true, Spec: "SAVE"}}, line("QUIT"))

	if want := []string{"SAVE DUA1:[EDT]LETTER.TXT;1"}; !slices.Equal(files.asked, want) {
		t.Errorf("asked for %q, want %q", files.asked, want)
	}
}

// TestJournalCannotBeMade is a journal that can't be made: its message,
// and EDT ends with its status before the startup file runs.
func TestJournalCannotBeMade(t *testing.T) {
	t.Parallel()

	files := newJournalFiles()
	files.createErr = &OpenError{
		Text:   "%EDT-F-OPENOUT, error opening DUA1:[NOSUCH]LETTER.JOU; as output\n-RMS-E-DNF, directory not found",
		Status: 0x1085109C,
	}
	files.commands = map[string][]string{"EDTINI " + commandDefault: {"SHOW COMMAND"}}

	term := &fakeTerminal{interactive: true}
	status := Run(term, Options{Input: "LETTER.TXT", Files: files})

	if status != 0x1085109C {
		t.Errorf("status %#x", status)
	}

	if got, want := term.out.String(), "\r"+files.createErr.(*OpenError).Text+"\n"; got != want {
		t.Errorf("output %q, want %q", got, want)
	}

	if len(files.commandsRead) != 0 {
		t.Errorf("startup files read: %q", files.commandsRead)
	}
}

// TestJournalKeys is the screen's keys, written as their bytes as they are
// read (R06), the line that entered the screen before them and the line
// after it left.
func TestJournalKeys(t *testing.T) {
	t.Parallel()

	files := newJournalFiles()
	term := &keyTerminal{
		fakeTerminal: fakeTerminal{interactive: true, reads: []Input{line("CHANGE"), line("QUIT/SAVE")}},
		keys:         []Input{line("\x1b[B"), line("a"), line("\x1bOq"), line("\x1a")},
	}

	Run(term, Options{Input: "LETTER.TXT", Files: files})

	if len(term.keys) != 0 || len(term.reads) != 0 {
		t.Fatalf("%d keys and %d lines left unread: %q", len(term.keys), len(term.reads), term.out.String())
	}

	want := []string{"CHANGE", "\x1b[B", "a", "\x1bOq", "\x1a", "QUIT/SAVE"}
	if j := files.journals[0]; !slices.Equal(j.records, want) || j.deleted {
		t.Errorf("records %q (deleted %v), want %q", j.records, j.deleted, want)
	}
}
