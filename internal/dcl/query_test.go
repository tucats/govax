package dcl

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/vmsdef"
)

// The query layer (query.go) held to what VMS 7.1's CLI$PRESENT and
// CLI$GET_VALUE told the probe's CLIQ about each command its verbs ran
// (testdata/cli142/vax/cli142.log; docs/planning/PHASE-142 - DCL API
// support.md, B.2): the log's cases are replayed here, each command
// parsed by the probe's own table and asked about as CLIQ asks
// (testdata/cli142/cliqsub.mar), line for line.

// cliqCase is one command of the log that CLIQ answered: what it was
// asked (CLIQ_ITEMS, CLIQ_LOCAL) and the lines it wrote.
type cliqCase struct {
	id, line      string
	items, locals string
	want          []string
}

var (
	probeCaseRE  = regexp.MustCompile(`^#### CASE (\S+):`)
	probeItemsRE = regexp.MustCompile(`^\$ CLIQ_(ITEMS|LOCAL) == "(.*)"$`)
	probeQueryRE = regexp.MustCompile(`^(\s*)(PRESENT|LOCAL) (\S+) R0=([0-9A-F]{8})`)
	probeValueRE = regexp.MustCompile(`^  VALUE (\S+) R0=([0-9A-F]{8}) retlen=([0-9A-F]{4}) "(.*)"(?: %[A-Z]+-[A-Z]-.*)?$`)
)

// probeCases reads the log's commands that CLIQ answered.
func cliqCases(t *testing.T) []cliqCase {
	t.Helper()

	f, err := os.Open(filepath.Join("..", "..", "testdata", "cli142", "vax", "cli142.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	var (
		out           []cliqCase
		cur           *cliqCase
		id            string
		items, locals string
	)

	flush := func() {
		if cur != nil && len(cur.want) > 0 {
			out = append(out, *cur)
		}

		cur = nil
	}

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		text := strings.TrimRight(sc.Text(), "\r")

		if m := probeCaseRE.FindStringSubmatch(text); m != nil {
			flush()

			id = m[1]

			continue
		}

		if m := probeItemsRE.FindStringSubmatch(text); m != nil {
			flush()

			if m[1] == "ITEMS" {
				items = m[2]
			} else {
				locals = m[2]
			}

			continue
		}

		if strings.HasPrefix(text, "$ ") {
			flush()

			cur = &cliqCase{id: id, line: text[2:], items: items, locals: locals}

			continue
		}

		if cur == nil {
			continue
		}

		if m := probeQueryRE.FindStringSubmatch(text); m != nil {
			cur.want = append(cur.want, fmt.Sprintf("%s%s %s R0=%s", m[1], m[2], m[3], m[4]))
		} else if m := probeValueRE.FindStringSubmatch(text); m != nil {
			cur.want = append(cur.want, fmt.Sprintf("  VALUE %s R0=%s retlen=%s %q", m[1], m[2], m[3], m[4]))
		}
	}

	flush()

	return out
}

// cliq asks q about items, with locals, as the probe's CLIQ does, and
// returns the lines it writes (less the messages).
func cliq(q *Query, items, locals string) []string {
	var out []string

	present := func(indent, kind, name string) {
		out = append(out, fmt.Sprintf("%s%s %s R0=%08X", indent, kind, name, q.Present(name)))
	}

	value := func(name string) uint32 {
		v, st := q.GetValue(name)
		out = append(out, fmt.Sprintf("  VALUE %s R0=%08X retlen=%04X %q", name, st, len(v), v))

		return st
	}

	localQueries := func() {
		for _, l := range splitItems(locals) {
			present("    ", "LOCAL", l)
		}
	}

	for _, item := range splitItems(items) {
		switch {
		case strings.HasPrefix(item, "@"):
			present("", "PRESENT", item[1:])

		case strings.HasPrefix(item, "#"):
			value(item[1:])
			localQueries()

		default:
			extra := 0
			if strings.HasPrefix(item, "+") {
				item, extra = item[1:], 3
			}

			present("", "PRESENT", item)

			for range 12 {
				st := value(item)
				if st&1 == 0 {
					break
				}

				localQueries()

				if st == StatusNormal {
					if extra == 0 {
						break
					}

					extra--
				}
			}
		}
	}

	return out
}

func splitItems(s string) []string {
	if s == "" {
		return nil
	}

	return strings.Split(s, ",")
}

// probeOptions convert the probe's $DATETIME and $EXPRESSION values as
// VMS's DCL did on the day of the run, 3-DEC-2026 (T07 to T10, T15 to
// T17).
func probeOptions() ParseOptions {
	day := func(h, m int) uint64 { return vmsdef.Time(time.Date(2026, time.December, 3, h, m, 0, 0, time.UTC)) }

	times := map[string]uint64{
		"TODAY":        day(0, 0),
		"YESTERDAY+1-": day(0, 0),
		"10:30":        day(10, 30),
		"1-JAN-2020":   vmsdef.Time(time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)),
	}

	exprs := map[string]string{"1+2": "3", `"A"+"B"`: "AB", "QSYM*2": "10"}

	return ParseOptions{
		ParseTime: func(text string) (uint64, bool) {
			v, ok := times[text]

			return v, ok
		},
		Evaluate: func(text string) (string, error) {
			if v, ok := exprs[text]; ok {
				return v, nil
			}

			return "", fmt.Errorf("no value for %s", text)
		},
	}
}

// queryReplaySkipped are the log's answered commands the replay leaves to
// later subtasks, with why.
var queryReplaySkipped = map[string]string{
	"E05":  "a CLD qualifier matched by its first four letters (subtask 13)",
	"I01":  "RUN's own parse (subtask 7)",
	"I02":  "MCR's parse (subtask 7)",
	"I03":  "a foreign command's parse (subtask 8)",
	"I04":  "a foreign command's parse (subtask 8)",
	"I05":  "LIB$GET_FOREIGN in a verb's image (subtask 8)",
	"C03":  "SET COMMAND's process table (subtask 9)",
	"C04":  "SET COMMAND's process table (subtask 9)",
	"C05":  "SET COMMAND's process table (subtask 9)",
	"C13C": "a subprocess's table (subtask 9)",
	"C13D": "a subprocess's table (subtask 9)",
	"B01":  "a batch job (subtask 9)",
	"B02":  "a batch job (subtask 9)",
	"B03":  "a batch job (subtask 9)",
	"P01":  "CLI$DCL_PARSE (internal/console's TestCLIDCLParseProbe)",
	"P02":  "CLI$DCL_PARSE (internal/console's TestCLIDCLParseProbe)",
}

// TestQueryProbeReplay replays the log's commands that CLIQ answered.
func TestQueryProbeReplay(t *testing.T) {
	t.Parallel()

	var grammars []*Grammar

	for _, name := range []string{
		"cli142a.cld", "cli142c.cld", "cli142k.cld", "cli142r.cld", "cli142s.cld", "cli142v.cld",
		"cli142x.cld", "cli142y.cld", "cli142z.cld", "cli142e12.cld", "cli142e14.cld", "cli142e15.cld",
		"cli142e16.cld", "cli142e18.cld", "cli142e19.cld", "cli142e20.cld", "cli142e21.cld",
		"cli142e22.cld", "cli142e26.cld", "cli142e27.cld", "cli142e28.cld", "cli142e29.cld",
	} {
		grammars = append(grammars, probeGrammar(t, name))
	}

	replayed := 0

	for _, c := range cliqCases(t) {
		if _, skip := queryReplaySkipped[c.id]; skip {
			continue
		}

		verb, _ := readBareToken(upcaseOutsideQuotes(strings.TrimSpace(c.line)))

		var g *Grammar

		for _, cand := range grammars {
			if _, err := cand.matchVerb(verb); err == nil {
				g = cand

				break
			}
		}

		if g == nil {
			t.Errorf("%s: %s: no table has the verb", c.id, c.line)

			continue
		}

		// DCL drops a comment before it parses a command.
		line := c.line
		if i := commentAt(line); i >= 0 {
			line = line[:i]
		}

		r, err := g.ParseWith(line, probeOptions())
		if err != nil {
			t.Errorf("%s: %s: %v", c.id, c.line, err)

			continue
		}

		replayed++

		got := cliq(NewQuery(r), c.items, c.locals)
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: %s\n got:\n%s\nwant:\n%s", c.id, c.line, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}

	if replayed < 80 {
		t.Errorf("only %d commands replayed", replayed)
	}
}

// commentAt is where a "!" comment starts in line, outside quotation
// marks, or -1.
func commentAt(line string) int {
	quoted := false

	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case '!':
			if !quoted {
				return i
			}
		}
	}

	return -1
}

// TestImageEntries: an entry with an image counts as handled; one with a
// handler too is an ImageConflicts entry (Decision 10).
func TestImageEntries(t *testing.T) {
	t.Parallel()

	g, err := ParseGrammar("grammar t\nverb a/image=\"SYS$SYSTEM:A\"\nverb b/image=\"B\"\nverb c\n")
	if err != nil {
		t.Fatal(err)
	}

	g.Bind("B", func(*Result) error { return nil })
	g.Bind("C", func(*Result) error { return nil })

	if u := g.Unhandled(); len(u) != 0 {
		t.Errorf("Unhandled: %v", u)
	}

	if c := g.ImageConflicts(); strings.Join(c, ",") != "B" {
		t.Errorf("ImageConflicts: %v", c)
	}

	if !g.HasHandler("c") || g.HasHandler("A") {
		t.Error("HasHandler")
	}
}

// TestForeignQuery: a foreign command's image is told the last parse's
// entities and $VERB, with the foreign command's own $LINE (VMS 7.1's I03,
// I04); with no parse before it, its $LINE alone.
func TestForeignQuery(t *testing.T) {
	t.Parallel()

	g := probeGrammar(t, "cli142a.cld")

	r, err := g.Parse("QA PREVIOUS/GQ")
	if err != nil {
		t.Fatal(err)
	}

	q := ForeignQuery(NewQuery(r), "CLI142$DIR:CLIQ   next")

	for name, want := range map[string]string{"$VERB": "QA", "$LINE": "CLI142$DIR:CLIQ NEXT", "FIRST": "PREVIOUS"} {
		if v, st := q.GetValue(name); v != want || st != StatusNormal {
			t.Errorf("%s: %q %#x, want %q", name, v, st, want)
		}
	}

	q = ForeignQuery(nil, "X Y")
	if v, _ := q.GetValue("$LINE"); v != "X Y" {
		t.Errorf("no parse: $LINE %q", v)
	}

	if st := q.Present("P1"); st != StatusSyntax {
		t.Errorf("no parse: P1 %#x", st)
	}
}
