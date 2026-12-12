package edt

import (
	"fmt"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is EDT's files (the phase doc's Decision 16): the input read
// into MAIN when a session starts, and the file EXIT (and, from Phase 167,
// WRITE) makes. The files themselves are the caller's FileSystem's, which
// reads and writes them by RMS's rules; what EDT says about them, and the
// lines and numbers it makes of them, are here.

// FileSystem reads and writes the files of an EDT session for it.
type FileSystem interface {
	// Open reads the file to edit, named spec as the command gave it. A
	// file that isn't there is an InputFile with Missing set; a file that
	// can't be read is an *OpenError.
	Open(spec string) (*InputFile, error)

	// Write makes a new file of req's lines, returning its full name. A
	// file that can't be made is a *CreateError; one whose records can't
	// all be written, a *WriteError.
	Write(req WriteRequest) (string, error)

	// Include reads the lines of the file INCLUDE names, spec, what it
	// leaves out taken from def, the input's name (a field that is "*"
	// alone too). A file it can't read is an *IncludeError.
	Include(spec, def string) ([]string, error)

	// Command reads the lines of a startup file (startup.go), named spec,
	// what it leaves out taken from def (SYS$DISK:[].EDT, or
	// SYS$LIBRARY:.EDT for EDTSYS), a logical name translated as RMS
	// translates one. A file it can't read is an *IncludeError.
	Command(spec, def string) ([]string, error)
}

// IncludeError is a file INCLUDE or a startup file couldn't read
// (testdata/edt167b's W01, edt167c's X05, edt171's C03): Missing says it
// isn't there, EDT's "Include file does not exist", rather than "Include
// file could not be opened"; Name is the file as shown after "File
// name:", and Text RMS's reasons, as CreateError's.
type IncludeError struct {
	Missing bool
	Name    string
	Text    string
}

func (e *IncludeError) Error() string { return e.Name + ": " + e.Text }

// InputFile is the file a session edits, as the FileSystem read it.
type InputFile struct {
	// Name is the file: its full name with its version, or, for a file
	// that isn't there, the name it would have without one. What an
	// output file's name leaves out is taken from it.
	Name string

	// Missing says there is no such file: EDT starts with MAIN empty, or
	// with /NOCREATE ends.
	Missing bool

	// NotText says the file hasn't standard text format: a fixed-length
	// file, whose lines are read, or one that isn't sequential, whose
	// lines aren't.
	NotText bool

	// Lines are the file's lines, in order.
	Lines []string

	// Sequence, if not nil, are the lines' sequence numbers, as EXIT
	// /SEQUENCE writes them: the lines' EDT line numbers.
	Sequence []int

	// Keep is what EXIT is to keep of the file in the one it writes (a
	// fixed-length file's record format), the FileSystem's own, given
	// back in a WriteRequest.
	Keep any
}

// WriteRequest is a file for the FileSystem to make.
type WriteRequest struct {
	// Spec is the file's name as EXIT or /OUTPUT gave it, "" for none.
	// What it leaves out is taken from Default, the input's name.
	Spec    string
	Default string

	Lines []string

	// Sequence, if not nil, gives each line's sequence number, a word:
	// EXIT and WRITE /SEQUENCE.
	Sequence []int

	// Keep is the input's InputFile.Keep for EXIT; nil for EDT's own
	// attributes, as WRITE's file always has them.
	Keep any
}

// OpenError is an input file that couldn't be read: EDT shows Text (the
// whole message, "%EDT-F-OPENIN, error opening ..." and RMS's reasons)
// and ends, leaving Status in $STATUS.
type OpenError struct {
	Text   string
	Status uint32
}

func (e *OpenError) Error() string { return e.Text }

// CreateError is an output file that couldn't be made: Name is the file
// as EDT shows it after "File name:", Text RMS's reasons, the first
// line's facility after "%" ("%RMS-E-DNF, directory not found").
type CreateError struct {
	Name string
	Text string
}

func (e *CreateError) Error() string { return e.Name + ": " + e.Text }

// WriteError is an output file whose records couldn't all be written (a
// line of the wrong length for a fixed-length file): Name is the file as
// it was being written, Text RMS's reason, as CreateError's. No file is
// left.
type WriteError struct {
	Name string
	Text string
}

func (e *WriteError) Error() string { return e.Name + ": " + e.Text }

// The messages EDT shows about its files (testdata/edt166).
const (
	msgInputMissing  = "Input file does not exist"
	msgNotText       = "Input file does not have standard text file format"
	msgSpecRequired  = "File specification required"
	msgCreateFailed  = "Output file could not be created"
	msgWriteFailed   = "Error writing to output file"
	msgNothingWrote  = "No output file written"
	msgFileName      = "File name:"
	msgInpFilNexLine = "%EDT-W-INPFILNEX, Input file does not exist"
	msgNoInclude     = "Include file does not exist"
	msgIncludeFailed = "Include file could not be opened"
)

// StatusInputMissing is $STATUS after /NOCREATE found no input file:
// EDT's INPFILNEX, a warning (VMS's %X00858148, A.6's B12).
const StatusInputMissing uint32 = 0x00858148

// maxSequence is the largest sequence number a file holds: a word.
const maxSequence = 0xFFFF

// openInput reads the input into MAIN, as EDT does when a session starts
// (A.5's E01 to E03), before the startup file runs. It reports false, with
// the status to leave, when EDT ends there: an input it can't read, or one
// that isn't there under /NOCREATE.
func (s *session) openInput() (uint32, bool) {
	// With no files (the frame's own tests) there is nothing to read.
	if s.files == nil {
		return 0, true
	}

	in, err := s.files.Open(s.opts.Input)
	if err != nil {
		if oe, ok := err.(*OpenError); ok {
			s.write(oe.Text + "\n")

			return oe.Status, false
		}

		s.write(err.Error() + "\n")

		return StatusInputMissing, false
	}

	s.input = in

	if in.Missing && s.opts.NoCreate {
		s.write(msgInputMissing + "\n" + msgInpFilNexLine + "\n")

		return StatusInputMissing, false
	}

	s.buffers.Get(buffer.Main).SetSource(inputSource(in))

	return 0, true
}

// showStart is what a session shows when it starts, after the startup
// file's output (testdata/edt171's C07, C10): what is wrong with the input,
// then the current line, the one the startup file left (MAIN's first, if
// it moved nowhere).
func (s *session) showStart() {
	if s.files == nil {
		return
	}

	s.showInputState()

	b := s.buffers.Current()
	s.showLine(b, b.Current(), 0)
}

// showInputState says that the input isn't there, or hasn't standard text
// format.
func (s *session) showInputState() {
	switch {
	case s.input == nil:
	case s.input.Missing:
		s.write(msgInputMissing + "\n")
	case s.input.NotText:
		s.write(msgNotText + "\n")
	}
}

// inputSource gives the input's lines to MAIN as they are needed, numbered
// by their sequence numbers if the file has them, and 1, 2, 3, ...
// otherwise. Sequence numbers that don't rise from one line to the next
// can't be line numbers, and the lines are numbered 1, 2, 3 (unconfirmed:
// a file EDT didn't write).
func inputSource(in *InputFile) buffer.Source {
	seq := in.Sequence
	if len(seq) != len(in.Lines) || !rising(seq) {
		seq = nil
	}

	i := 0

	return func() (buffer.Line, bool) {
		if i >= len(in.Lines) {
			return buffer.Line{}, false
		}

		n := i + 1
		if seq != nil {
			n = seq[i]
		}

		l := buffer.Line{Num: buffer.Whole(n), Text: in.Lines[i]}
		i++

		return l, true
	}
}

// rising reports whether every number is above the one before it, and the
// first above 0.
func rising(nums []int) bool {
	prev := 0

	for _, n := range nums {
		if n <= prev {
			return false
		}

		prev = n
	}

	return true
}

// Sequence is EXIT's and WRITE's /SEQUENCE[:initial[:increment]].
type Sequence struct {
	// Given says /SEQUENCE was given; Initial and Increment its values,
	// HasInitial and HasIncrement whether each was.
	Given                    bool
	Initial, Increment       int
	HasInitial, HasIncrement bool
}

// sequenceOf is the /SEQUENCE among quals, Given false if there is none.
func sequenceOf(quals []qualifier) Sequence {
	var seq Sequence

	for _, q := range quals {
		if q.name != "SEQUENCE" {
			continue
		}

		seq.Given = true

		if len(q.values) > 0 {
			seq.Initial, seq.HasInitial = q.values[0], true
		}

		if len(q.values) > 1 {
			seq.Increment, seq.HasIncrement = q.values[1], true
		}
	}

	return seq
}

// numbers are the sequence numbers /SEQUENCE gives lines, as words
// (testdata/edt167c's X01): from its initial value by its increment (1
// unless given; :10:5 is 10, 15, 20, :7 is 7, 8, 9, :0:0 is 0 for every
// line), or with no values each line's own number, its fraction dropped
// (2.1 and 2.2 are both 2). A number past a word's 65535 is 65535.
func (q Sequence) numbers(lines []buffer.Line) []int {
	nums := make([]int, len(lines))

	for i, l := range lines {
		n := int(min(l.Num.WholePart(), maxSequence))

		if q.HasInitial {
			step := 1
			if q.HasIncrement {
				step = q.Increment
			}

			n = min(q.Initial+i*step, maxSequence)
		}

		nums[i] = n
	}

	return nums
}

// exit is EXIT: MAIN written to the output file, named by spec (EXIT's
// file, "" for none), and the summary. It reports whether the session
// ends: an EXIT that wrote nothing leaves EDT running (A.5's X02, F02).
func (s *session) exit(spec string, seq Sequence) bool {
	if spec == "" {
		// /NOOUTPUT and /READ_ONLY name no output: EXIT must (A.6's B03).
		if s.opts.ReadOnly || s.opts.Output.Negated {
			s.write(msgSpecRequired + "\n")

			return false
		}

		spec = s.opts.Output.Spec
	}

	main := s.buffers.Get(buffer.Main)

	var keep any
	if s.input != nil {
		keep = s.input.Keep
	}

	return s.writeFile(spec, main.Lines(0, main.Len()), seq, keep)
}

// writeFile writes lines to the file spec names (the input's name filling
// in what it leaves out), as EXIT and WRITE do, and shows the summary
// unless SET NOSUMMARY: the file's full name and how many lines it has
// (A.5). keep is the input's InputFile.Keep for EXIT, nil for WRITE. It
// reports whether the file was written, having shown why not if it
// wasn't.
func (s *session) writeFile(spec string, lines []buffer.Line, seq Sequence, keep any) bool {
	req := WriteRequest{Spec: spec, Keep: keep}

	if s.input != nil {
		req.Default = s.input.Name
	}

	req.Lines = make([]string, len(lines))
	for i, l := range lines {
		req.Lines[i] = l.Text
	}

	if seq.Given {
		req.Sequence = seq.numbers(lines)
	}

	name, err := s.files.Write(req)
	if err != nil {
		s.fileError(err)

		return false
	}

	if s.set.Summary {
		s.write(name + " " + lineCount(len(lines)) + "\n")
	}

	return true
}

// fileError shows why a file wasn't written (A.5's X02 and F02).
func (s *session) fileError(err error) {
	switch e := err.(type) {
	case *CreateError:
		s.write(msgCreateFailed + "\n" + msgFileName + e.Name + "\n" + e.Text + "\n")
	case *WriteError:
		s.write(msgWriteFailed + "\n" + msgFileName + e.Name + "\n" + e.Text + "\n" + msgNothingWrote + "\n")
	default:
		s.write(msgCreateFailed + "\n" + err.Error() + "\n")
	}
}

// lineCount is the summary's count: "No lines", "1 line", "6 lines".
func lineCount(n int) string {
	switch n {
	case 0:
		return "No lines"
	case 1:
		return "1 line"
	}

	return fmt.Sprintf("%d lines", n)
}
