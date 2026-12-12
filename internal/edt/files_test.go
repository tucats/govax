package edt

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/edt/buffer"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/lbr"
)

// fakeFiles is a FileSystem with one input, which keeps the requests to
// write and answers them with name or err.
type fakeFiles struct {
	in      *InputFile
	openErr error
	name    string
	err     error
	writes  []WriteRequest

	// includes are the files Include reads, by the name given, and
	// commands the startup files Command reads, by the name and default
	// given ("EDTINI SYS$DISK:[].EDT"); commandsRead are the names Command
	// was asked for, in order.
	includes     map[string][]string
	commands     map[string][]string
	commandsRead []string

	// help is the library OpenHelp opens, EDTHELP.HLB's built-in copy
	// if nil; noHelp says it opens none.
	help   help.Library
	noHelp bool
}

// OpenHelp is HelpReader's: f.help, or EDTHELP.HLB.
func (f *fakeFiles) OpenHelp(string, bool) (help.Library, error) {
	switch {
	case f.noHelp:
		return nil, errors.New("no help library")
	case f.help != nil:
		return f.help, nil
	}

	return edtHelpLibrary()
}

// edtHelp is EDTHELP.HLB's built-in copy, read once.
var edtHelp = sync.OnceValues(func() (*lbr.Library, error) {
	data, err := fs.ReadFile(bootdata.FS, bootdata.EDTHelpLibrary)
	if err != nil {
		return nil, err
	}

	return lbr.Open(data)
})

// edtHelpLibrary opens EDTHELP.HLB's built-in copy afresh: a Library keeps
// the modules it has parsed, and the tests run in parallel.
func edtHelpLibrary() (help.Library, error) {
	l, err := edtHelp()
	if err != nil {
		return nil, err
	}

	return help.NewLBRLibrary(l), nil
}

func (f *fakeFiles) Open(spec string) (*InputFile, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}

	return f.in, nil
}

func (f *fakeFiles) Include(spec, def string) ([]string, error) {
	if lines, ok := f.includes[spec]; ok {
		return lines, nil
	}

	return nil, &IncludeError{Missing: true, Name: spec + ";", Text: "%RMS-E-FNF, file not found"}
}

func (f *fakeFiles) Command(spec, def string) ([]string, error) {
	f.commandsRead = append(f.commandsRead, spec)

	if lines, ok := f.commands[spec+" "+def]; ok {
		return lines, nil
	}

	return nil, &IncludeError{Missing: true, Name: spec, Text: "%RMS-E-FNF, file not found"}
}

func (f *fakeFiles) Write(req WriteRequest) (string, error) {
	f.writes = append(f.writes, req)

	if f.err != nil {
		return "", f.err
	}

	return f.name, nil
}

// letter is a three-line input file.
func letter() *InputFile {
	return &InputFile{
		Name:  "DUA1:[EDT]LETTER.TXT;1",
		Lines: []string{"Dear Pat,", "The meeting", "Regards"},
		Keep:  "letter's format",
	}
}

// runFiles runs a session of reads over files, giving back its status
// and output.
func runFiles(t *testing.T, files *fakeFiles, opts Options, reads ...Input) (uint32, string) {
	t.Helper()

	term := &fakeTerminal{reads: reads}
	opts.Files = files
	opts.Input = "LETTER.TXT"

	return Run(term, opts), term.out.String()
}

func TestStart(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		files  *fakeFiles
		opts   Options
		status uint32
		want   string
	}{
		{name: "a file", files: &fakeFiles{in: letter()}, status: StatusSuccess, want: "    1       Dear Pat,\n"},
		{
			name:   "no file",
			files:  &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]NEW.TXT", Missing: true}},
			status: StatusSuccess, want: "Input file does not exist\n[EOB]\n",
		},
		{
			name:   "no records",
			files:  &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]EMPTY.TXT;1"}},
			status: StatusSuccess, want: "[EOB]\n",
		},
		{
			name:   "nocreate",
			files:  &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]NEW.TXT", Missing: true}},
			opts:   Options{NoCreate: true},
			status: StatusInputMissing,
			want:   "Input file does not exist\n%EDT-W-INPFILNEX, Input file does not exist\n",
		},
		{
			name:   "nocreate, a file",
			files:  &fakeFiles{in: letter()},
			opts:   Options{NoCreate: true},
			status: StatusSuccess, want: "    1       Dear Pat,\n",
		},
		{
			name: "fixed",
			files: &fakeFiles{in: &InputFile{
				Name: "DUA1:[EDT]FIXED.DAT;2", NotText: true, Lines: []string{"exactly twenty chars"},
			}},
			status: StatusSuccess,
			want:   "Input file does not have standard text file format\n    1       exactly twenty chars\n",
		},
		{
			name:   "indexed",
			files:  &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]IDX.DAT;1", NotText: true}},
			status: StatusSuccess,
			want:   "Input file does not have standard text file format\n[EOB]\n",
		},
		{
			name:   "sequence numbers",
			files:  &fakeFiles{in: &InputFile{Name: "SEQ.TXT;1", Lines: []string{"a", "b"}, Sequence: []int{100, 110}}},
			status: StatusSuccess, want: "  100       a\n",
		},
		{
			name: "openin",
			files: &fakeFiles{openErr: &OpenError{
				Text:   "%EDT-F-OPENIN, error opening DUA1:[EDT]*.TXT; as input\n-RMS-F-WLD, invalid wildcard operation",
				Status: 0x1085109C,
			}},
			status: 0x1085109C,
			want:   "%EDT-F-OPENIN, error opening DUA1:[EDT]*.TXT; as input\n-RMS-F-WLD, invalid wildcard operation\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			status, out := runFiles(t, tt.files, tt.opts, line("QUIT"))

			if status != tt.status {
				t.Errorf("status %#x, want %#x", status, tt.status)
			}

			if out != tt.want {
				t.Errorf("output %q, want %q", out, tt.want)
			}
		})
	}
}

// TestInputSource: a file's sequence numbers are its lines' numbers if
// they rise; otherwise the lines are numbered 1, 2, 3.
func TestInputSource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		seq  []int
		want []buffer.Number
	}{
		{nil, []buffer.Number{buffer.Whole(1), buffer.Whole(2), buffer.Whole(3)}},
		{[]int{100, 110, 120}, []buffer.Number{buffer.Whole(100), buffer.Whole(110), buffer.Whole(120)}},
		{[]int{100, 90, 120}, []buffer.Number{buffer.Whole(1), buffer.Whole(2), buffer.Whole(3)}},
		{[]int{0, 1, 2}, []buffer.Number{buffer.Whole(1), buffer.Whole(2), buffer.Whole(3)}},
	}

	for _, tt := range tests {
		src := inputSource(&InputFile{Lines: []string{"a", "b", "c"}, Sequence: tt.seq})

		var got []buffer.Number

		for l, ok := src(); ok; l, ok = src() {
			got = append(got, l.Num)
		}

		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("sequence %v: numbers %v, want %v", tt.seq, got, tt.want)
		}
	}
}

func TestExit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		files  *fakeFiles
		opts   Options
		reads  []Input
		want   string // after the first line
		left   int    // reads not taken
		writes []WriteRequest
	}{
		{
			name:  "exit",
			files: &fakeFiles{in: letter(), name: "DUA1:[EDT]LETTER.TXT;2"},
			reads: []Input{line("EXIT"), line("QUIT")}, left: 1,
			want: "DUA1:[EDT]LETTER.TXT;2 3 lines\n",
			writes: []WriteRequest{{
				Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Keep: "letter's format",
			}},
		},
		{
			name:  "exit a file, /output",
			files: &fakeFiles{in: letter(), name: "DUA1:[EDT]OTHER.TXT;1"},
			opts:  Options{Output: FileOption{Given: true, Spec: "OUT.TXT"}},
			reads: []Input{line("EXI OTHER")},
			want:  "DUA1:[EDT]OTHER.TXT;1 3 lines\n",
			writes: []WriteRequest{{
				Spec: "OTHER", Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Keep: "letter's format",
			}},
		},
		{
			name:  "output",
			files: &fakeFiles{in: letter(), name: "DUA1:[EDT]OUT.TXT;1"},
			opts:  Options{Output: FileOption{Given: true, Spec: "OUT.TXT"}},
			reads: []Input{line("ex")},
			want:  "DUA1:[EDT]OUT.TXT;1 3 lines\n",
			writes: []WriteRequest{{
				Spec: "OUT.TXT", Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Keep: "letter's format",
			}},
		},
		{
			name:  "nooutput",
			files: &fakeFiles{in: letter(), name: "DUA1:[EDT]RO.TXT;1"},
			opts:  Options{Output: FileOption{Given: true, Negated: true}},
			reads: []Input{line("EXIT"), line("SET NOSUMMARY"), line("EXIT RO.TXT")},
			want:  "File specification required\n",
			writes: []WriteRequest{{
				Spec: "RO.TXT", Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Keep: "letter's format",
			}},
		},
		{
			name:  "read only",
			files: &fakeFiles{in: letter()},
			opts:  Options{ReadOnly: true},
			reads: []Input{line("EXIT"), line("QUIT")},
			want:  "File specification required\n",
		},
		{
			name:  "no lines",
			files: &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]NEW.TXT", Missing: true}, name: "DUA1:[EDT]NEW.TXT;1"},
			reads: []Input{line("EXIT")},
			want:  "[EOB]\nDUA1:[EDT]NEW.TXT;1 No lines\n",
			writes: []WriteRequest{{
				Default: "DUA1:[EDT]NEW.TXT", Lines: []string{},
			}},
		},
		{
			name:  "one line",
			files: &fakeFiles{in: &InputFile{Name: "ONE.TXT;1", Lines: []string{"only"}}, name: "ONE.TXT;2"},
			reads: []Input{line("EXIT")},
			want:  "ONE.TXT;2 1 line\n",
			writes: []WriteRequest{{
				Default: "ONE.TXT;1", Lines: []string{"only"},
			}},
		},
		{
			name: "create failed",
			files: &fakeFiles{in: letter(), err: &CreateError{
				Name: "[NOSUCHDIR]OTHER.TXT",
				Text: "%RMS-E-DNF, directory not found\n-SYSTEM-W-NOSUCHFILE, no such file",
			}},
			reads: []Input{line("EXIT [NOSUCHDIR]OTHER.TXT"), line("QUIT")},
			want: "Output file could not be created\nFile name:[NOSUCHDIR]OTHER.TXT\n" +
				"%RMS-E-DNF, directory not found\n-SYSTEM-W-NOSUCHFILE, no such file\n",
			writes: []WriteRequest{{
				Spec: "[NOSUCHDIR]OTHER.TXT", Default: "DUA1:[EDT]LETTER.TXT;1",
				Lines: []string{"Dear Pat,", "The meeting", "Regards"}, Keep: "letter's format",
			}},
		},
		{
			name: "write failed",
			files: &fakeFiles{in: letter(), err: &WriteError{
				Name: "DUA1:[EDT]LETTER.TMP;1", Text: "%RMS-F-RSZ, invalid record size",
			}},
			reads: []Input{line("EXIT"), line("QUIT")},
			want: "Error writing to output file\nFile name:DUA1:[EDT]LETTER.TMP;1\n" +
				"%RMS-F-RSZ, invalid record size\nNo output file written\n",
			writes: []WriteRequest{{
				Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Keep: "letter's format",
			}},
		},
		{
			name:  "sequence 100:10",
			files: &fakeFiles{in: letter(), name: "SEQ.TXT;1"},
			reads: []Input{line("EXIT SEQ.TXT /SEQUENCE:100:10")},
			want:  "SEQ.TXT;1 3 lines\n",
			writes: []WriteRequest{{
				Spec: "SEQ.TXT", Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Sequence: []int{100, 110, 120}, Keep: "letter's format",
			}},
		},
		{
			name:  "sequence 5",
			files: &fakeFiles{in: letter(), name: "SEQ.TXT;1"},
			reads: []Input{line("EXIT SEQ.TXT /SEQUENCE:5")},
			want:  "SEQ.TXT;1 3 lines\n",
			writes: []WriteRequest{{
				Spec: "SEQ.TXT", Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Sequence: []int{5, 6, 7}, Keep: "letter's format",
			}},
		},
		{
			name: "sequence kept",
			files: &fakeFiles{
				in:   &InputFile{Name: "SEQ.TXT;1", Lines: []string{"a", "b"}, Sequence: []int{100, 110}},
				name: "SEQ2.TXT;1",
			},
			reads: []Input{line("EXIT SEQ2.TXT /SEQUENCE /SAVE")},
			want:  "SEQ2.TXT;1 2 lines\n",
			writes: []WriteRequest{{
				Spec: "SEQ2.TXT", Default: "SEQ.TXT;1", Lines: []string{"a", "b"}, Sequence: []int{100, 110},
			}},
		},
		{
			name:  "nosummary",
			files: &fakeFiles{in: letter(), name: "DUA1:[EDT]LETTER.TXT;2"},
			reads: []Input{line("SET NOSUMMARY"), line("SET SUMMARY"), line("SET NOSUMMARY"), line("EXIT")},
			writes: []WriteRequest{{
				Default: "DUA1:[EDT]LETTER.TXT;1", Lines: []string{"Dear Pat,", "The meeting", "Regards"},
				Keep: "letter's format",
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			term := &fakeTerminal{reads: tt.reads}
			opts := tt.opts
			opts.Files, opts.Input = tt.files, "LETTER.TXT"

			if got := Run(term, opts); got != StatusSuccess {
				t.Errorf("status %#x", got)
			}

			_, out, _ := strings.Cut(term.out.String(), "\n")
			if out != tt.want {
				t.Errorf("output %q, want %q", out, tt.want)
			}

			if len(term.reads) != tt.left {
				t.Errorf("%d reads left, want %d", len(term.reads), tt.left)
			}

			if !reflect.DeepEqual(tt.files.writes, tt.writes) {
				t.Errorf("writes\n%#v\nwant\n%#v", tt.files.writes, tt.writes)
			}
		})
	}
}

// TestSequenceNumbers is testdata/edt167c's X01: /SEQUENCE with no values
// drops the lines' fractions, and every number stops at a word's 65535.
func TestSequenceNumbers(t *testing.T) {
	t.Parallel()

	num := func(s string) buffer.Number {
		n, ok := buffer.ParseNumber(s)
		if !ok {
			t.Fatalf("number %q", s)
		}

		return n
	}

	lines := func(nums ...string) []buffer.Line {
		var ls []buffer.Line
		for _, n := range nums {
			ls = append(ls, buffer.Line{Num: num(n)})
		}

		return ls
	}

	tests := []struct {
		seq   Sequence
		lines []buffer.Line
		want  []int
	}{
		{Sequence{Given: true}, lines("100", "101", "110"), []int{100, 101, 110}},
		{Sequence{Given: true}, lines("2", "2.1", "2.2", "3", "10"), []int{2, 2, 2, 3, 10}},
		{Sequence{Given: true}, lines("0.1", "0.2", "1", "70000"), []int{0, 0, 1, 65535}},
		{Sequence{Given: true, Initial: 10, HasInitial: true, Increment: 5, HasIncrement: true}, lines("1", "2"), []int{10, 15}},
		{Sequence{Given: true, Initial: 7, HasInitial: true}, lines("1", "2", "3"), []int{7, 8, 9}},
		{Sequence{Given: true, Initial: 0, HasInitial: true, Increment: 0, HasIncrement: true}, lines("1", "2"), []int{0, 0}},
		{Sequence{Given: true, Initial: 65534, HasInitial: true, Increment: 1, HasIncrement: true}, lines("1", "2", "3"), []int{65534, 65535, 65535}},
	}

	for _, tt := range tests {
		if got := tt.seq.numbers(tt.lines); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v: %v, want %v", tt.seq, got, tt.want)
		}
	}
}
