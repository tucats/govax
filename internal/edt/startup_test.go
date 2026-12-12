package edt

import (
	"slices"
	"strings"
	"testing"
)

// The startup files' rules that testdata/edt171's capture doesn't replay
// (startup_probe_test.go does the rest): the search's names, a SET COMMAND
// loop stopped, comments at the prompt, and the forms worked out by hand.

// startupFiles is a FileSystem with the letter and the given startup files,
// by "name default" as Command is asked for them.
func startupFiles(commands map[string][]string) *fakeFiles {
	return &fakeFiles{in: letter(), commands: commands}
}

// TestStartupSearch is the order the files are looked for (Decision 1):
// /COMMAND's alone; otherwise EDTSYS in SYS$LIBRARY, then EDTINI, only one
// read; /NOCOMMAND none.
func TestStartupSearch(t *testing.T) {
	t.Parallel()

	sys, ini := "EDTSYS "+systemDefault, "EDTINI "+commandDefault

	tests := []struct {
		name     string
		command  FileOption
		commands map[string][]string
		asked    []string
		want     string
	}{
		{name: "none", asked: []string{"EDTSYS", "EDTINI"}, want: "    1       Dear Pat,\n"},
		{
			name:     "EDTINI",
			commands: map[string][]string{ini: {"SHOW COMMAND"}},
			asked:    []string{"EDTSYS", "EDTINI"},
			want:     "EDTINI\n    1       Dear Pat,\n",
		},
		{
			name:     "EDTSYS first, and alone",
			commands: map[string][]string{sys: {"SHOW COMMAND"}, ini: {"SHOW COMMAND"}},
			asked:    []string{"EDTSYS"},
			want:     "EDTSYS\n    1       Dear Pat,\n",
		},
		{
			name:     "/COMMAND alone is the search",
			command:  FileOption{Given: true},
			commands: map[string][]string{ini: {"SHOW COMMAND"}},
			asked:    []string{"EDTSYS", "EDTINI"},
			want:     "EDTINI\n    1       Dear Pat,\n",
		},
		{
			name:     "/COMMAND=file",
			command:  FileOption{Given: true, Spec: "MINE"},
			commands: map[string][]string{"MINE " + commandDefault: {"SHOW COMMAND"}, ini: {"SHOW COMMAND"}},
			asked:    []string{"MINE"},
			want:     "MINE\n    1       Dear Pat,\n",
		},
		{
			name:     "/NOCOMMAND",
			command:  FileOption{Given: true, Negated: true},
			commands: map[string][]string{ini: {"SHOW COMMAND"}},
			want:     "    1       Dear Pat,\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := startupFiles(tt.commands)

			_, out := runFiles(t, files, Options{Command: tt.command})
			if out != tt.want {
				t.Errorf("output %q, want %q", out, tt.want)
			}

			if !slices.Equal(files.commandsRead, tt.asked) {
				t.Errorf("asked for %q, want %q", files.commandsRead, tt.asked)
			}
		})
	}
}

// TestStartupMissingCommandFile is a /COMMAND file that isn't there (C03,
// C17): the messages, and EDITORABO's status, EDT ending.
func TestStartupMissingCommandFile(t *testing.T) {
	t.Parallel()

	status, out := runFiles(t, startupFiles(nil), Options{Command: FileOption{Given: true, Spec: "NOSUCH"}},
		line("SHOW WRAP"))

	want := "Command file does not exist\nFile name:NOSUCH\n%RMS-E-FNF, file not found\n" +
		"%EDT-F-EDITORABO, Editor aborted\n"
	if status != StatusEditorAborted || out != want {
		t.Errorf("status %#x, output %q; want %#x, %q", status, out, StatusEditorAborted, want)
	}
}

// TestStartupTransferLimit is a startup file that names itself with SET
// COMMAND (C14): VMS's EDT reads it again until Ctrl/Y; govax's stops
// after maxTransfers, says so, and goes on to the session.
func TestStartupTransferLimit(t *testing.T) {
	t.Parallel()

	files := startupFiles(map[string][]string{
		"SELF " + commandDefault: {"SHOW COMMAND", "SET COMMAND SELF"},
	})

	status, out := runFiles(t, files, Options{Command: FileOption{Given: true, Spec: "SELF"}}, line("QUIT"))

	want := strings.Repeat("SELF\n", maxTransfers+1) + msgTransferLimit + "\n    1       Dear Pat,\n"
	if status != StatusSuccess || out != want {
		t.Errorf("status %#x, output %q; want %q", status, out, want)
	}
}

// TestStartupForms are a startup file's commands as the probe didn't try
// them, by hand: EXIT ends EDT as QUIT does once the start is shown;
// SET COMMAND with no file; SET MODE CHANGE in a procedure stays in line
// mode; a startup file's DELETE shows no current line.
func TestStartupForms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		lines  []string
		reads  []Input
		status uint32
		want   string
	}{
		{
			name: "EXIT", lines: []string{"SET NOSUMMARY", "EXIT", "SHOW WRAP"},
			status: StatusSuccess, want: "    1       Dear Pat,\n",
		},
		{
			name: "SET COMMAND alone", lines: []string{"SET COMMAND", "SHOW COMMAND"},
			reads:  []Input{line("SET COMMAND"), line("QUIT")},
			status: StatusSuccess, want: "Invalid string\nS\n    1       Dear Pat,\nInvalid string\n",
		},
		{
			name: "SET MODE CHANGE in a procedure", lines: []string{"SET MODE CHANGE"},
			reads:  []Input{line("SHOW MODE"), line("QUIT")},
			status: StatusSuccess, want: "    1       Dear Pat,\nChange\n",
		},
		{
			name: "DELETE", lines: []string{"DELETE 1"},
			status: StatusSuccess, want: "1 line deleted\n    2       The meeting\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := startupFiles(map[string][]string{"S " + commandDefault: tt.lines})

			status, out := runFiles(t, files, Options{Command: FileOption{Given: true, Spec: "S"}}, tt.reads...)
			if status != tt.status || out != tt.want {
				t.Errorf("status %#x, output %q; want %#x, %q", status, out, tt.status, tt.want)
			}
		})
	}
}

// TestComments is "!" at the prompt as in a startup file (the manual's
// 1.6, C13): a line that is a comment does nothing, and one after a
// command or a ";" ends the line (unconfirmed at the prompt).
func TestComments(t *testing.T) {
	t.Parallel()

	_, out := runFiles(t, &fakeFiles{in: letter()}, Options{},
		line("! nothing at all"), line("TYPE 2   ! the second"), line("TYPE 3; !why"), line("QUIT"))

	want := "    1       Dear Pat,\n    2       The meeting\n    3       Regards\n"
	if out != want {
		t.Errorf("output %q, want %q", out, want)
	}
}
