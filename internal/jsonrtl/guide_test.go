package jsonrtl_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/jsonrtl"
	"github.com/tucats/govax/internal/libmsg"
	"github.com/tucats/govax/internal/vmsdef"
)

// The tests here hold the guide, docs/JSON-LIBRARY.md, to the library:
// every program in it is compiled and run, and what the guide shows as
// a program's output is what the program printed.
//
// The guide marks the blocks that the tests read with a comment on the
// line before the block, which a reader of the rendered page does not
// see:
//
//	<!-- example NAME.EXT -->  a whole program, in the file NAME.EXT
//	<!-- output NAME -->       what RUN NAME prints
//	<!-- file NAME.EXT -->     a file that the programs read
//	<!-- report -->            the sample programs' report

// guidePath is the guide, from this package's directory.
const guidePath = "../../docs/JSON-LIBRARY.md"

// guideBlock is one marked block of the guide.
type guideBlock struct {
	kind  string   // "example", "output", "file", or "report"
	name  string   // the marker's name, if it has one
	lines []string // the lines between the fences
}

// guideMarker matches a marker's line.
var guideMarker = regexp.MustCompile(`^<!-- (example|output|file|report)(?: (\S+))? -->$`)

// readGuide returns the guide's text and its marked blocks, in order.
func readGuide(t *testing.T) (string, []guideBlock) {
	t.Helper()

	data, err := os.ReadFile(filepath.FromSlash(guidePath))
	if err != nil {
		t.Fatal(err)
	}

	var (
		blocks []guideBlock
		lines  = strings.Split(string(data), "\n")
	)

	for i := 0; i < len(lines); i++ {
		m := guideMarker.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}

		// The block starts at the next line, with a fence, and runs to
		// the next fence.
		if i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "```") {
			t.Fatalf("line %d: no block follows the marker %s", i+1, lines[i])
		}

		block := guideBlock{kind: m[1], name: m[2]}

		for i += 2; i < len(lines) && lines[i] != "```"; i++ {
			block.lines = append(block.lines, lines[i])
		}

		blocks = append(blocks, block)
	}

	return string(data), blocks
}

// compilers gives the command that compiles a file of each type.
var compilers = map[string]string{"F90": "FORTRAN", "FOR": "FORTRAN", "PLI": "PLI", "MAR": "MACRO"}

// TestGuideExamples compiles, links, and runs every program of the
// guide, in one directory with the files that the guide shows, and
// compares what each prints with the output that the guide shows for
// it. A program must compile and link with no message, and every
// program must have its output in the guide.
func TestGuideExamples(t *testing.T) {
	t.Parallel()

	_, blocks := readGuide(t)

	outputs := map[string][]string{}

	for _, b := range blocks {
		if b.kind == "output" {
			outputs[b.name] = b.lines
		}
	}

	s := newSystem(t)

	for _, b := range blocks {
		if b.kind == "file" {
			s.WriteText("[TEST]"+b.name, b.lines...)
		}
	}

	examples := 0

	for _, b := range blocks {
		if b.kind != "example" {
			continue
		}

		examples++

		name, ext, _ := strings.Cut(b.name, ".")

		want, ok := outputs[name]
		if !ok {
			t.Errorf("%s: the guide does not show its output", b.name)
			continue
		}

		delete(outputs, name)
		s.WriteText("[TEST]"+b.name, b.lines...)

		built := true

		for _, command := range []string{compilers[ext] + " " + b.name, "LINK " + name} {
			if out := s.Run(command); out != "" {
				t.Errorf("%s printed:\n%s", command, out)

				built = false

				break
			}
		}

		if !built {
			continue
		}

		// FORTRAN fills a line out with the blanks of a variable, which
		// the guide's block does not show.
		got := strings.Split(strings.TrimSuffix(s.Run("RUN "+name), "\n"), "\n")
		for i := range got {
			got[i] = strings.TrimRight(got[i], " ")
		}

		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("RUN %s printed:\n%s\nand the guide shows:\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	if examples < 6 {
		t.Errorf("%d examples found in the guide: the markers have changed?", examples)
	}

	for name := range outputs {
		t.Errorf("the guide shows the output of %s, which is no example", name)
	}
}

// TestGuideFacts holds the guide's tables to the definitions: the
// report of the sample programs, a heading for every routine, and every
// type code and condition with its value and message.
func TestGuideFacts(t *testing.T) {
	t.Parallel()

	text, blocks := readGuide(t)

	found := false

	for _, b := range blocks {
		if b.kind == "report" {
			found = true

			compareLines(t, b.lines, report)
		}
	}

	if !found {
		t.Error("the guide has no report of the sample programs")
	}

	for _, routine := range vmsdef.JSONRoutines {
		if !strings.Contains(text, "\n### "+routine+"\n") {
			t.Errorf("the guide has no section for %s", routine)
		}
	}

	for name, value := range vmsdef.JSONDefinitions {
		switch {
		case strings.HasPrefix(name, "JSON$K_"):
			if row := "| `" + name + "` | " + strconv.Itoa(int(value)) + " |"; !strings.Contains(text, row) {
				t.Errorf("the guide's table of types has no row %s", row)
			}

		case name == "JSON$_FACILITY":
			// The facility's number, not a condition.
			if !strings.Contains(text, "`JSON$_FACILITY`, is "+strconv.Itoa(int(value))) {
				t.Errorf("the guide does not give JSON$_FACILITY as %d", value)
			}

		case strings.HasPrefix(name, "JSON$_"):
			message, ok := libraryMessage(t, value)
			if !ok {
				t.Errorf("%s has no message", name)
				continue
			}

			severity := "WSEIF"[value&7]

			row := "| `" + name + "` | `" + condition(value) + "` | `%" + message.Facility + "-" + string(severity) + "-" + message.Ident + ", " + message.Text + "` |"
			if !strings.Contains(text, row) {
				t.Errorf("the guide's table of conditions has no row %s", row)
			}
		}
	}
}

// libraryMessage finds condition value code in the message section of
// the committed JSONRTL.EXE, where a program that uses the library finds
// it: the messages compiled from JSONMSG.MSG.
func libraryMessage(t *testing.T, code uint32) (vmsdef.Message, bool) {
	t.Helper()

	image, ok := jsonrtl.Image("jsonrtl")
	if !ok {
		t.Fatal("no built-in JSONRTL")
	}

	sections, err := libmsg.Sections(image)
	if err != nil || len(sections) != 1 {
		t.Fatalf("jsonrtl.exe: %d message sections, %v; want 1", len(sections), err)
	}

	return libmsg.FromSection(sections[0], code)
}
