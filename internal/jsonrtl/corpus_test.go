package jsonrtl_test

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/vmsdef"
)

// corpusLines returns the lines of one of the corpus files,
// testdata/json213 at the root of the repository, without its comments
// and blank lines.
func corpusLines(t *testing.T, name string) []string {
	t.Helper()

	f, err := os.Open(consoletest.RepoPath(t, "testdata", "json213", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	var lines []string

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	return lines
}

// TestCorpus runs the hand-written cases of testdata/json213 (its
// README.md says what they are). A valid text must parse, and the
// document that the query routines show must be the model's. An invalid
// text must be refused with JSON$_SYNTAX at the position that the file
// gives, which the model must give too.
func TestCorpus(t *testing.T) {
	t.Parallel()

	t.Run("valid", func(t *testing.T) {
		t.Parallel()

		var list [][]byte

		for _, line := range corpusLines(t, "valid.txt") {
			text, err := strconv.Unquote(line)
			if err != nil {
				t.Fatalf("valid.txt: %s: %v", line, err)
			}

			if lines := model(1, []byte(text)); !strings.HasSuffix(lines[0], " 00000001 0") {
				t.Errorf("valid.txt has %q, which the model refuses: %s", text, lines[0])
			}

			list = append(list, []byte(text))
		}

		newDumper(t).compare(list, model)
	})

	t.Run("invalid", func(t *testing.T) {
		t.Parallel()

		var (
			list      [][]byte
			positions []int
		)

		for _, line := range corpusLines(t, "invalid.txt") {
			number, quoted, _ := strings.Cut(line, " ")

			position, err := strconv.Atoi(number)
			if err != nil {
				t.Fatalf("invalid.txt: %s: %v", line, err)
			}

			text, err := strconv.Unquote(quoted)
			if err != nil {
				t.Fatalf("invalid.txt: %s: %v", line, err)
			}

			// The hand-worked position against the model's.
			want := fmt.Sprintf("# 1 %08X %d", vmsdef.JSONSyntax, position)
			if lines := model(1, []byte(text)); len(lines) != 1 || lines[0] != want {
				t.Errorf("invalid.txt has %q at %d; the model says %q", text, position, lines[0])
			}

			list = append(list, []byte(text))
			positions = append(positions, position)
		}

		newDumper(t).compare(list, func(number int, _ []byte) []string {
			return []string{fmt.Sprintf("# %d %08X %d", number, vmsdef.JSONSyntax, positions[number-1])}
		})
	})
}

// TestRawBytes parses strings that hold bytes of 128 and above which are
// not UTF-8: a text in the DEC Multinational character set, say. The
// library copies a string's bytes as they are and compares keys byte for
// byte (docs/planning/PHASE-213 - JSON library.md, Decision 9). Go's
// decoder replaces such bytes, so the model cannot say what to expect,
// and the lines here were worked by hand.
func TestRawBytes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		text string
		want []string
	}{
		{"\"\xe9\"", []string{"S 1", "= e9"}},
		{"\"a\xff\xfeb\"", []string{"S 4", "= 61fffe62"}},
		{"\"\x80\\u00e9\xa0\"", []string{"S 4", "= 80c3a9a0"}},
		{"{\"\xc0\":\"\x80\",\"\xc1\":7}", []string{
			"O 2", "k 1", "= c0", "m 1", "S 1", "= 80",
			"k 1", "= c1", "m 1", "I 7", "t 1", "= 37", "D 000041E0 00000000",
		}},
	}

	list := make([][]byte, len(cases))
	for i, tc := range cases {
		list[i] = []byte(tc.text)
	}

	newDumper(t).compare(list, func(number int, _ []byte) []string {
		lines := []string{fmt.Sprintf("# %d 00000001 0", number)}
		lines = append(lines, cases[number-1].want...)

		return append(lines, "E 00000001 00000000")
	})
}
