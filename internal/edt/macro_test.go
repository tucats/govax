package edt

import (
	"strings"
	"testing"
)

// Macros' rules the capture doesn't replay (startup_probe_test.go holds
// M01 to M06, M09, and C13's MEMO), worked by hand.

// TestMacroDepth is a macro that calls itself (M11): VMS's EDT faults;
// govax's runs it 64 deep, says so once, stops every macro and the rest
// of the line, and goes on at the prompt.
func TestMacroDepth(t *testing.T) {
	t.Parallel()

	_, out := runFiles(t, &fakeFiles{in: letter()}, Options{},
		line("FIND =LOOP"), line("INSERT;INSERT;a line from LOOP"), line("INSERT;LOOP"),
		line("DEFINE MACRO LOOP"), line("FIND =MAIN"), line("LOOP;TYPE 1"), line("SHOW BUFFER"), line("QUIT"))

	if n := strings.Count(out, msgMacroDepth); n != 1 {
		t.Errorf("the message %d times:\n%s", n, out)
	}

	// TYPE 1 isn't done; SHOW BUFFER is: MAIN has the 64 lines the
	// macros put in, and the 2 of its input read so far.
	if !strings.Contains(out, msgMacroDepth+"\n LOOP   2       lines\n=MAIN   66*     lines\n") {
		t.Errorf("after the macros stopped:\n%s", out)
	}
}

// TestMacroForms are macro rules the probe didn't reach, by hand: a
// macro's QUIT ends the session; CLEAR of a running macro's buffer ends
// it; SHOW COMMAND in a macro a startup file runs names the file; an error
// under SET VERIFY shows its line once (M06); a word after the name.
func TestMacroForms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		startup []string
		reads   []string
		want    string
	}{
		{
			name:  "QUIT",
			reads: []string{"FIND =Q", "INSERT;QUIT", "DEFINE MACRO Q", "Q", "SHOW WRAP"},
			want:  "    1       Dear Pat,\n[EOB]\n",
		},
		{
			name: "CLEAR ends it",
			reads: []string{
				"FIND =ZAP", "INSERT;CLEAR ZAP", "INSERT;SET WRAP 50", "DEFINE MACRO ZAP", "FIND =MAIN", "ZAP",
				"SHOW WRAP", "ZAP", "QUIT",
			},
			want: "    1       Dear Pat,\n[EOB]\n[EOB]\nnowrap\n ^\nUnrecognized command\n",
		},
		{
			name:    "SHOW COMMAND in a startup file's macro",
			startup: []string{"FIND =M", "INSERT;SHOW COMMAND", "DEFINE MACRO M", "FIND =MAIN", "M"},
			reads:   []string{"QUIT"},
			want:    "S\n    1       Dear Pat,\n",
		},
		{
			name:  "an error under SET VERIFY",
			reads: []string{"FIND =E", "INSERT;BOGUS", "DEFINE MACRO E", "FIND =MAIN", "SET VERIFY", "E", "QUIT"},
			want:  "    1       Dear Pat,\n[EOB]\nBOGUS\n ^\nUnrecognized command\n\n",
		},
		{
			name:  "a word after the name, any case",
			reads: []string{"FIND =W", "DEFINE MACRO W", "FIND =MAIN", "w x", "QUIT"},
			want:  "    1       Dear Pat,\n   ^\nUnexpected characters after end of command\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := &fakeFiles{in: letter()}
			opts := Options{}

			if tt.startup != nil {
				files.commands = map[string][]string{"S " + commandDefault: tt.startup}
				opts.Command = FileOption{Given: true, Spec: "S"}
			}

			reads := make([]Input, len(tt.reads))
			for i, r := range tt.reads {
				reads[i] = line(r)
			}

			if _, out := runFiles(t, files, opts, reads...); out != tt.want {
				t.Errorf("output %q, want %q", out, tt.want)
			}
		})
	}
}
