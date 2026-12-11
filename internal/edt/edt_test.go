package edt

import (
	"strings"
	"testing"
)

// fakeTerminal is a Terminal fed from a list of reads, which keeps what
// EDT wrote and the prompts it read with.
type fakeTerminal struct {
	reads       []Input
	out         strings.Builder
	prompts     []string
	interactive bool
	verify      bool
}

func (f *fakeTerminal) ReadLine(prompt string) Input {
	f.prompts = append(f.prompts, prompt)

	if len(f.reads) == 0 {
		return Input{Kind: InputStopped}
	}

	in := f.reads[0]
	f.reads = f.reads[1:]

	return in
}

func (f *fakeTerminal) Write(text string)         { f.out.WriteString(text) }
func (f *fakeTerminal) Interactive() bool         { return f.interactive }
func (f *fakeTerminal) Verify() bool              { return f.verify }
func (f *fakeTerminal) Size() (width, height int) { return 80, 24 }

func line(text string) Input { return Input{Kind: InputLine, Text: text} }

func TestLineModeFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		reads       []Input
		interactive bool
		verify      bool
		want        string
		left        int // reads not taken
	}{
		{name: "quit", reads: []Input{line("quit"), line("TYPE")}, interactive: true, left: 1},
		{name: "unknown", reads: []Input{line("FROB"), line("QUIT")}, interactive: true, want: "Unrecognized command\n"},
		{
			name:        "three ctrl/z",
			reads:       []Input{{Kind: InputEnd}, {Kind: InputEnd}, {Kind: InputEnd}, line("QUIT")},
			interactive: true, left: 1,
		},
		{
			name:        "ctrl/z count starts again",
			reads:       []Input{{Kind: InputEnd}, {Kind: InputEnd}, line(""), {Kind: InputEnd}, line("QUIT")},
			interactive: true,
		},
		{
			name:        "ctrl/c",
			reads:       []Input{{Kind: InputCancelled}, line("QUIT")},
			interactive: true, want: "CTRL/C ignored\n",
		},
		{
			name:        "resumed",
			reads:       []Input{{Kind: InputResumed}, line("QUIT")},
			interactive: true,
		},
		{name: "stopped", reads: []Input{{Kind: InputStopped}, line("QUIT")}, interactive: true, left: 1},
		{name: "procedure end", reads: []Input{{Kind: InputEnd}, line("QUIT")}, left: 1},
		{name: "verified", reads: []Input{line("FROB"), line("QUIT")}, verify: true, want: "FROB\nUnrecognized command\nQUIT\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			term := &fakeTerminal{reads: tt.reads, interactive: tt.interactive, verify: tt.verify}

			if got := Run(term, Options{Input: "LETTER.TXT"}); got != StatusSuccess {
				t.Errorf("status %#x, want %#x", got, StatusSuccess)
			}

			if got := term.out.String(); got != tt.want {
				t.Errorf("output %q, want %q", got, tt.want)
			}

			if len(term.reads) != tt.left {
				t.Errorf("%d reads left, want %d", len(term.reads), tt.left)
			}

			for _, p := range term.prompts {
				if p != linePrompt {
					t.Errorf("prompt %q, want %q", p, linePrompt)
				}
			}
		})
	}
}
