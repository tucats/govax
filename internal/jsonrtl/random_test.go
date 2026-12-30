package jsonrtl_test

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
)

// randomTexts is how many texts TestJSONRandom213 makes, and randomBatch
// how many it gives the dump program in one run.
const (
	randomTexts = 600
	randomBatch = 150
)

// TestJSONRandom213 parses random texts and holds JSONRTL to the model
// for each: random documents, and documents damaged at random, most of
// which are no longer JSON (docs/planning/PHASE-213 - JSON library.md,
// "Testing").
//
// A text is its number: text s comes from the seed s, so a failure names
// the text that reproduces it. GOVAX_JSON_SEED=s starts at text s, and
// GOVAX_JSON_RANDOM=n makes n texts instead of randomTexts, to look
// further.
//
// A text with an even number is damaged. It is made of ASCII alone, and
// so is the damage, because a damaged text must still have a model: Go's
// decoder would replace a byte that is not UTF-8 (TestRawBytes).
func TestJSONRandom213(t *testing.T) {
	t.Parallel()

	count, first := randomTexts, 1

	if n, err := strconv.Atoi(os.Getenv("GOVAX_JSON_RANDOM")); err == nil {
		count = n
	}

	if n, err := strconv.Atoi(os.Getenv("GOVAX_JSON_SEED")); err == nil {
		first = n
	}

	d := newDumper(t)
	valid, lines := 0, 0

	// How much the run covered, for a reader of "go test -v": a random
	// test that passes says little unless its texts were worth parsing.
	defer func() {
		t.Logf("%d texts from %d: %d were JSON, with %d lines of items compared", count, first, valid, lines)
	}()

	for start := first; start < first+count; start += randomBatch {
		var list [][]byte

		for seed := start; seed < min(start+randomBatch, first+count); seed++ {
			list = append(list, randomText(seed))
		}

		got := d.run(list)
		if len(got) != len(list) {
			t.Fatalf("texts %d to %d: JSONDUMP printed %d cases for %d texts; the last:\n%s",
				start, start+len(list)-1, len(got), len(list), strings.Join(got[len(got)-1], "\n"))
		}

		for i, text := range list {
			want := model(i+1, text)
			if len(want) > 1 {
				valid++
				lines += len(want) - 2
			}

			if strings.Join(got[i], "\n") == strings.Join(want, "\n") {
				continue
			}

			line := 0
			for line < len(got[i]) && line < len(want) && got[i][line] == want[line] {
				line++
			}

			t.Errorf("text %d, %q, at line %d:\n got %s\nwant %s",
				start+i, text, line+1, lineOf(got[i], line), lineOf(want, line))
		}
	}
}

// randomText returns the text of a seed.
func randomText(seed int) []byte {
	g := &generator{r: rand.New(rand.NewSource(int64(seed))), ascii: seed%2 == 0}

	text := []byte(g.space() + g.value(0) + g.space())

	if !g.ascii {
		return text
	}

	for n := 1 + g.r.Intn(3); n > 0; n-- {
		text = g.damage(text)
	}

	return text
}

// generator makes random JSON.
type generator struct {
	r     *rand.Rand
	ascii bool // no character outside ASCII written as itself
}

// space returns white space, usually none.
func (g *generator) space() string {
	if g.r.Intn(4) > 0 {
		return ""
	}

	var b strings.Builder
	for n := 1 + g.r.Intn(2); n > 0; n-- {
		b.WriteByte(" \t\n\r"[g.r.Intn(4)])
	}

	return b.String()
}

// value returns a value. Below depth 4 it may be an array or an object.
func (g *generator) value(depth int) string {
	kinds := 9
	if depth >= 4 {
		kinds = 6
	}

	switch g.r.Intn(kinds) {
	case 0:
		return "true"
	case 1:
		return "false"
	case 2:
		return "null"
	case 3:
		return g.text()
	case 4, 5:
		return g.number()
	case 6, 7:
		var b strings.Builder

		b.WriteString("[" + g.space())

		for i, n := 0, g.r.Intn(5); i < n; i++ {
			if i > 0 {
				b.WriteString(g.space() + "," + g.space())
			}

			b.WriteString(g.value(depth + 1))
		}

		return b.String() + g.space() + "]"
	}

	var b strings.Builder

	b.WriteString("{" + g.space())

	for i, n := 0, g.r.Intn(5); i < n; i++ {
		if i > 0 {
			b.WriteString(g.space() + "," + g.space())
		}

		// A key is often one of a few short ones, so that an object
		// often has a key twice.
		key := g.text()
		if g.r.Intn(3) > 0 {
			key = `"` + string("abc"[g.r.Intn(3)]) + `"`
		}

		b.WriteString(key + g.space() + ":" + g.space() + g.value(depth+1))
	}

	return b.String() + g.space() + "}"
}

// text returns a string, quotes and all: plain characters, every escape,
// \u escapes with surrogates among them, and (unless ascii) characters
// of two, three, and four bytes written as themselves.
func (g *generator) text() string {
	var b strings.Builder

	b.WriteByte('"')

	for n := g.r.Intn(12); n > 0; n-- {
		switch g.r.Intn(10) {
		case 0:
			b.WriteString([]string{`\"`, `\\`, `\/`, `\b`, `\f`, `\n`, `\r`, `\t`}[g.r.Intn(8)])
		case 1:
			// Any code at all, in digits of either case.
			format := []string{`\u%04x`, `\u%04X`}[g.r.Intn(2)]
			fmt.Fprintf(&b, format, g.r.Intn(0x10000))
		case 2:
			// A surrogate, which the next piece may or may not pair.
			fmt.Fprintf(&b, `\u%04x`, 0xD800+g.r.Intn(0x800))
		case 3:
			// A whole pair.
			fmt.Fprintf(&b, `\u%04x\u%04x`, 0xD800+g.r.Intn(0x400), 0xDC00+g.r.Intn(0x400))
		case 4:
			if !g.ascii {
				b.WriteString([]string{"\u00e9", "\u00fc", "\u20ac", "\u4e2d", "\U0001F600"}[g.r.Intn(5)])
			}
		default:
			c := byte(0x20 + g.r.Intn(0x5F))
			if c != '"' && c != '\\' {
				b.WriteByte(c)
			}
		}
	}

	b.WriteByte('"')

	return b.String()
}

// number returns a number: integers near the edges of 32 bits among
// them, fractions, and exponents that reach past both ends of
// D_floating.
func (g *generator) number() string {
	var b strings.Builder

	if g.r.Intn(3) == 0 {
		b.WriteByte('-')
	}

	switch g.r.Intn(6) {
	case 0:
		b.WriteByte('0')
	case 1:
		b.WriteString(strconv.Itoa(1 + g.r.Intn(1000)))
	case 2:
		// Within a few of 2**31, either side.
		b.WriteString(strconv.FormatInt(1<<31-3+int64(g.r.Intn(6)), 10))
	case 3:
		// Within a few of 2**32.
		b.WriteString(strconv.FormatInt(1<<32-3+int64(g.r.Intn(6)), 10))
	default:
		b.WriteByte("123456789"[g.r.Intn(9)])

		for n := g.r.Intn(22); n > 0; n-- {
			b.WriteByte("0123456789"[g.r.Intn(10)])
		}
	}

	if g.r.Intn(3) == 0 {
		b.WriteByte('.')

		for n := 1 + g.r.Intn(20); n > 0; n-- {
			b.WriteByte("0123456789"[g.r.Intn(10)])
		}
	}

	if g.r.Intn(3) == 0 {
		b.WriteByte("eE"[g.r.Intn(2)])
		b.WriteString([]string{"", "+", "-"}[g.r.Intn(3)])
		b.WriteString(strconv.Itoa(g.r.Intn(60)))
	}

	return b.String()
}

// damage returns the text with one change: a byte taken out, put in, or
// replaced, the text cut short, or two bytes exchanged.
func (g *generator) damage(text []byte) []byte {
	const alphabet = "{}[],:\"\\ \t\n\r\x00\x1f-+.eE0123456789truefalsn/uxAbf"

	random := func() byte { return alphabet[g.r.Intn(len(alphabet))] }
	out := append([]byte{}, text...)

	if len(out) == 0 {
		return []byte{random()}
	}

	i := g.r.Intn(len(out))

	switch g.r.Intn(5) {
	case 0:
		return append(out[:i], out[i+1:]...)
	case 1:
		return append(out[:i], append([]byte{random()}, out[i:]...)...)
	case 2:
		out[i] = random()
	case 3:
		return out[:i]
	default:
		j := g.r.Intn(len(out))
		out[i], out[j] = out[j], out[i]
	}

	return out
}
