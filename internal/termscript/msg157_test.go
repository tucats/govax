package termscript

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vtscreen"
)

// Phase 157's probe rewritten (docs/planning/PHASE-178 - running
// probes.md, Decision 7): testdata/msg157/messages.script is the probe's
// cases in the script language, written with procedures and FOR from
// cases.py's tables, where msg157.script, the ttprobe script VMS was
// typed, was generated. The new script isn't run on VMS; it is held to
// the old one by the keys it types, as TestEDT172NewStyle holds edt172's.

// TestMSG157NewStyle: the same cases in the same order, each typing the
// same keys in the same order, a WAITOR's (typed only when its wait
// times out) as such. The old script is read through ConvertTTProbe, so
// both are compared as this package expands them.
func TestMSG157NewStyle(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "testdata", "msg157")

	read := func(name string) string {
		t.Helper()

		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}

		return string(src)
	}

	converted, err := ConvertTTProbe(read("msg157.script"), ConvertOptions{Source: "msg157.script"})
	if err != nil {
		t.Fatal(err)
	}

	old, err := Parse("msg157.script", converted)
	if err != nil {
		t.Fatal(err)
	}

	newer, err := Parse("messages.script", read("messages.script"))
	if err != nil {
		t.Fatal(err)
	}

	if w := newer.Warnings(); len(w) > 0 {
		t.Errorf("messages.script's warnings: %+v", w)
	}

	oldOrder, oldKeys := caseKeys(t, old)
	newOrder, newKeys := caseKeys(t, newer)

	if !slices.Equal(oldOrder, newOrder) {
		t.Fatalf("the cases differ:\n old %v\n new %v", oldOrder, newOrder)
	}

	typed := 0

	for _, id := range oldOrder {
		o, n := oldKeys[id], newKeys[id]
		typed += len(o)

		if !slices.Equal(o, n) {
			i := 0
			for i < min(len(o), len(n)) && o[i] == n[i] {
				i++
			}

			at := func(keys []string) string {
				if i < len(keys) {
					return EncodeString([]byte(keys[i]))
				}

				return "nothing"
			}

			t.Errorf("%s parts at its keys %d of %d and %d: old %q, new %q", id, i+1, len(o), len(n), at(o), at(n))
		}
	}

	t.Logf("%d cases, %d runs of keys", len(oldOrder), typed)
}

// caseKeys are each case's runs of keys, by id, and the ids in order:
// each statement that types keys, as the keys it types; one in a WAIT
// FIRST's WHEN TIMEOUT arm is marked with a leading "?".
func caseKeys(t *testing.T, sc *Script) ([]string, map[string][]string) {
	t.Helper()

	var (
		order       []string
		cur         string
		conditional bool
	)

	keys := map[string][]string{}
	screen := vtscreen.New(80, 24)

	for _, st := range sc.Statements {
		word, rest, _ := strings.Cut(st.Text, " ")

		var k string

		switch {
		case word == "CASE":
			cur, _, _ = strings.Cut(rest, " ")
			order = append(order, cur)

			continue
		case st.Text == "WHEN TIMEOUT":
			conditional = true

			continue
		case st.Text == "END WAIT":
			conditional = false

			continue
		case strings.HasPrefix(st.Text, "END CASE"):
			cur = ""

			continue
		case word == "KEY":
			b, err := screen.Key(rest)
			if err != nil {
				t.Fatalf("%s: %v", st.Text, err)
			}

			k = string(b)
		case word == "TYPE" || word == "SEND":
			if k = statementKeys(st.Text); k == "" {
				t.Fatalf("%s types no keys", st.Text)
			}
		default:
			continue
		}

		if cur == "" {
			t.Fatalf("%s %s types keys outside every case", st.Label, st.Text)
		}

		if conditional {
			k = "?" + k
		}

		keys[cur] = append(keys[cur], k)
	}

	return order, keys
}
