package jsonrtl_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/vmsdef"
)

// This file is the test bench of the library: a model of what JSONRTL
// should say of a text, written with Go's encoding/json, and a harness
// that asks JSONRTL itself, through the MACRO program testdata/jsondump.mar.
// The program's heading comment describes the lines that both write. The
// model shares no code with the library, so where the two agree, the
// library is right about the text.

// model returns the lines that JSONDUMP must print for the text, as case
// number.
//
// Whether the text is JSON is json.Valid's answer. The position of a
// syntax error is found with a trick: a NUL byte is wrong wherever it
// stands in a JSON text, so the text with a NUL after it always fails, at
// the first character that cannot be there, which is the NUL itself if
// the text only ended too soon. Go counts the bytes it has read up to and
// including that character, which is the character's number from 1.
func model(number int, text []byte) []string {
	if !json.Valid(text) {
		var (
			value any
			bad   *json.SyntaxError
		)

		err := json.Unmarshal(append(append([]byte{}, text...), 0), &value)
		if !errors.As(err, &bad) {
			panic(fmt.Sprintf("%q: %v", text, err))
		}

		return []string{fmt.Sprintf("# %d %08X %d", number, vmsdef.JSONSyntax, bad.Offset)}
	}

	// The tokens of the text, in order: a decoder gives each member of an
	// object as it was written, where decoding into a map would lose the
	// order and all but one of a key's values. UseNumber keeps a number as
	// its characters.
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.UseNumber()

	lines := []string{fmt.Sprintf("# %d %08X 0", number, 1)}
	lines = append(lines, modelValue(decoder)...)

	return append(lines, "E 00000001 00000000")
}

// modelValue returns the lines of the next value of the decoder's text.
func modelValue(decoder *json.Decoder) []string {
	token, err := decoder.Token()
	if err != nil {
		panic(err)
	}

	switch v := token.(type) {
	case nil:
		return []string{"N"}
	case bool:
		if v {
			return []string{"T"}
		}

		return []string{"F"}
	case string:
		return textLines("S", []byte(v))
	case json.Number:
		return modelNumber(string(v))
	case json.Delim:
		if v == '[' {
			var (
				lines []string
				count int
			)

			for decoder.More() {
				lines = append(lines, modelValue(decoder)...)
				count++
			}

			mustToken(decoder) // the "]"

			return append([]string{fmt.Sprintf("A %d", count)}, lines...)
		}

		// An object: each member's key, then whether JSON$MEMBER of that
		// key gives this member (it gives the last one that has the key),
		// then its value.
		type member struct {
			key   string
			value []string
		}

		var members []member

		for decoder.More() {
			key, _ := mustToken(decoder).(string)
			members = append(members, member{key, modelValue(decoder)})
		}

		mustToken(decoder) // the "}"

		lines := []string{fmt.Sprintf("O %d", len(members))}

		for i, m := range members {
			last := 1

			for _, later := range members[i+1:] {
				if later.key == m.key {
					last = 0
				}
			}

			lines = append(lines, textLines("k", []byte(m.key))...)
			lines = append(lines, fmt.Sprintf("m %d", last))
			lines = append(lines, m.value...)
		}

		return lines
	}

	panic(fmt.Sprintf("token %v", token))
}

// mustToken returns the decoder's next token.
func mustToken(decoder *json.Decoder) json.Token {
	token, err := decoder.Token()
	if err != nil {
		panic(err)
	}

	return token
}

// modelNumber returns the lines of a number, from its characters: an
// integer if it has no fraction and no exponent and fits 32 bits, else a
// real; then its text; then its value as D_floating, or the status
// JSON$_NUMRANGE if it is too large.
func modelNumber(text string) []string {
	var lines []string

	if value, err := strconv.ParseInt(text, 10, 32); err == nil && !strings.ContainsAny(text, ".eE") {
		lines = append(lines, fmt.Sprintf("I %d", value))
	} else {
		lines = append(lines, "R")
	}

	lines = append(lines, textLines("t", []byte(text))...)

	first, second, ok := dFloating(text)
	if !ok {
		return append(lines, fmt.Sprintf("D %08X", vmsdef.JSONNumRange))
	}

	return append(lines, fmt.Sprintf("D %08X %08X", first, second))
}

// textLines returns a length line, "letter length", and the bytes in
// hexadecimal, 32 to a line.
func textLines(letter string, data []byte) []string {
	lines := []string{fmt.Sprintf("%s %d", letter, len(data))}

	for len(data) > 0 {
		n := min(len(data), 32)
		lines = append(lines, "= "+hex.EncodeToString(data[:n]))
		data = data[n:]
	}

	return lines
}

// dFloating returns the two longwords of the VAX D_floating number
// nearest to the decimal number text, as they lie in memory, and true; or
// false if the number is too large for the format.
//
// A D_floating number is a sign, an exponent of 8 bits, and a fraction of
// 56 bits whose first bit, always 1, is not stored: the value is
// 0.1fff... (binary) times 2 to the power of the exponent less 128. In
// memory it is four words. The first holds the sign (bit 15), the
// exponent (bits 14 to 7), and the fraction's first 7 stored bits; the
// other three hold the rest of the fraction, most significant word
// first. An exponent of 0 with a clear sign is the number 0, and that is
// also what a number too small for the format becomes.
//
// The arithmetic is exact (big.Rat), with one rounding, to the nearest
// fraction, a tie away from zero.
func dFloating(text string) (first, second uint32, ok bool) {
	// An exponent beyond anything that the digits could offset settles
	// the matter by itself, and big.Rat would refuse it or take all day:
	// a text has at most 65,535 characters, so its digits move the value
	// by less than 10**65535 either way.
	if digits, exponent, found := strings.Cut(strings.ToLower(text), "e"); found {
		if magnitude := strings.TrimLeft(exponent, "+-0"); len(magnitude) > 6 {
			switch {
			case strings.Trim(digits, "-0.") == "": // zero times anything
				return 0, 0, true
			case strings.HasPrefix(exponent, "-"):
				return 0, 0, true
			default:
				return 0, 0, false
			}
		}
	}

	value, valid := new(big.Rat).SetString(text)
	if !valid {
		panic("not a number: " + text)
	}

	if value.Sign() == 0 {
		return 0, 0, true
	}

	negative := value.Sign() < 0
	value.Abs(value)

	// The exponent e that puts value / 2**e in [1/2, 1): start from the
	// bit lengths, which are right to within one, and adjust.
	e := value.Num().BitLen() - value.Denom().BitLen()
	scaled := func(e int) *big.Rat {
		if e >= 0 {
			return new(big.Rat).Quo(value, new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(e))))
		}

		return new(big.Rat).Mul(value, new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(-e))))
	}

	half, one := big.NewRat(1, 2), big.NewRat(1, 1)
	for scaled(e).Cmp(one) >= 0 {
		e++
	}

	for scaled(e).Cmp(half) < 0 {
		e--
	}

	// The fraction as an integer of 56 bits, rounded.
	f := new(big.Rat).Mul(scaled(e), new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), 56)))
	f.Add(f, half)
	fraction := new(big.Int).Quo(f.Num(), f.Denom())

	if fraction.BitLen() > 56 { // rounded up to 1.0: that is 0.1 times 2
		fraction.Rsh(fraction, 1)
		e++
	}

	switch {
	case e > 127:
		return 0, 0, false
	case e < -127:
		return 0, 0, true
	}

	bits := fraction.Uint64() &^ (1 << 55) // without the first bit
	words := [4]uint16{
		uint16(e+128)<<7 | uint16(bits>>48), uint16(bits >> 32), uint16(bits >> 16), uint16(bits),
	}

	if negative {
		words[0] |= 0x8000
	}

	return uint32(words[0]) | uint32(words[1])<<16, uint32(words[2]) | uint32(words[3])<<16, true
}

// dumper runs JSONDUMP over sets of texts in one system.
type dumper struct {
	t      *testing.T
	system *consoletest.System
	built  bool
}

// newDumper returns a dumper in a system of its own.
func newDumper(t *testing.T) *dumper {
	t.Helper()

	return &dumper{t: t, system: newSystem(t)}
}

// run returns what JSONDUMP prints for the texts: the lines of each
// case, the first "# number status position". The texts are assembled
// into a module, CASES, as bytes, so that a text may hold any byte at
// all, and the program is linked again with it.
func (d *dumper) run(texts [][]byte) [][]string {
	d.t.Helper()

	if !d.built {
		source, err := os.ReadFile("testdata/jsondump.mar")
		if err != nil {
			d.t.Fatal(err)
		}

		d.system.WriteText("[TEST]JSONDUMP.MAR", strings.Split(strings.TrimSuffix(string(source), "\n"), "\n")...)
		d.quiet("MACRO JSONDUMP")

		d.built = true
	}

	writeCases(d.t, d.system, texts)
	d.quiet("LINK JSONDUMP,CASES")

	var cases [][]string

	for _, line := range strings.Split(strings.TrimSuffix(d.system.Run("RUN JSONDUMP"), "\n"), "\n") {
		if strings.HasPrefix(line, "# ") || len(cases) == 0 {
			cases = append(cases, nil)
		}

		cases[len(cases)-1] = append(cases[len(cases)-1], line)
	}

	// The system's volume is small: make room for the next set.
	d.quiet("DELETE CASES.*;*,JSONDUMP.EXE;*")

	return cases
}

// writeCases writes the texts as a MACRO module, CASES, in the system's
// default directory and assembles it: the global CASES is a longword of
// the count and then a string descriptor (8 bytes) for each text. The
// texts are written as bytes, so that a text may hold any byte at all
// and be as long as a descriptor describes, 65,535 bytes.
func writeCases(t *testing.T, s *consoletest.System, texts [][]byte) {
	t.Helper()

	var data, list strings.Builder

	fmt.Fprintf(&list, "CASES::\t.LONG\t%d\n", len(texts))

	for i, text := range texts {
		if len(text) > 65535 {
			t.Fatalf("case %d is %d bytes, more than a descriptor describes", i+1, len(text))
		}

		fmt.Fprintf(&data, "T%d:\n", i+1)

		for len(text) > 0 {
			n := min(len(text), 16)

			numbers := make([]string, n)
			for j, b := range text[:n] {
				numbers[j] = strconv.Itoa(int(b))
			}

			fmt.Fprintf(&data, "\t.BYTE\t%s\n", strings.Join(numbers, ","))
			text = text[n:]
		}

		// The descriptor: the length, the type (text), the class (a
		// fixed-length string), and the address.
		fmt.Fprintf(&list, "\t.WORD\t%d\n\t.BYTE\t14,1\n\t.ADDRESS T%d\n", len(texts[i]), i+1)
	}

	source := "\t.TITLE\tCASES\n\t.PSECT\tCASEDATA,NOEXE,NOWRT,LONG\n" + data.String() +
		"\t.PSECT\tCASELIST,NOEXE,NOWRT,LONG\n" + list.String() + "\t.END"

	s.WriteText("[TEST]CASES.MAR", strings.Split(source, "\n")...)

	if out := s.Run("MACRO CASES"); out != "" {
		t.Fatalf("MACRO CASES printed:\n%s", out)
	}
}

// quiet runs commands that must print nothing.
func (d *dumper) quiet(commands ...string) {
	d.t.Helper()

	for _, command := range commands {
		if out := d.system.Run(command); out != "" {
			d.t.Fatalf("%s printed:\n%s", command, out)
		}
	}
}

// compare runs the texts and holds each case to want(i, text), reporting
// the first line that differs.
func (d *dumper) compare(texts [][]byte, want func(number int, text []byte) []string) {
	d.t.Helper()

	got := d.run(texts)
	if len(got) != len(texts) {
		d.t.Fatalf("JSONDUMP printed %d cases for %d texts; the last:\n%s", len(got), len(texts),
			strings.Join(got[len(got)-1], "\n"))
	}

	for i, text := range texts {
		wanted := want(i+1, text)

		if strings.Join(got[i], "\n") == strings.Join(wanted, "\n") {
			continue
		}

		line := 0
		for line < len(got[i]) && line < len(wanted) && got[i][line] == wanted[line] {
			line++
		}

		d.t.Errorf("%q, at line %d:\n got %s\nwant %s", text, line+1, lineOf(got[i], line), lineOf(wanted, line))
	}
}

// lineOf returns line i of lines and the two after it, or "(no line)".
func lineOf(lines []string, i int) string {
	if i >= len(lines) {
		return "(no line)"
	}

	return strings.Join(lines[i:min(i+3, len(lines))], " / ")
}

// TestModel checks the model itself on texts whose lines are worked by
// hand, so that the model is not only held to its own reading.
func TestModel(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		text string
		want []string
	}{
		{`7`, []string{"# 1 00000001 0", "I 7", "t 1", "= 37", "D 000041E0 00000000", "E 00000001 00000000"}},
		{`[true,null]`, []string{"# 1 00000001 0", "A 2", "T", "N", "E 00000001 00000000"}},
		{`{"a":"b","a":false}`, []string{
			"# 1 00000001 0", "O 2", "k 1", "= 61", "m 0", "S 1", "= 62", "k 1", "= 61", "m 1", "F",
			"E 00000001 00000000",
		}},
		{`-0.5`, []string{"# 1 00000001 0", "R", "t 4", "= 2d302e35", "D 0000C000 00000000", "E 00000001 00000000"}},
		{`1E39`, []string{"# 1 00000001 0", "R", "t 4", "= 31453339", "D 0FF98032", "E 00000001 00000000"}},
		{`[1,]`, []string{"# 1 0FF9800A 4"}},
		{`[1,`, []string{"# 1 0FF9800A 4"}},
		{``, []string{"# 1 0FF9800A 1"}},
	} {
		if got := model(1, []byte(tc.text)); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%q:\n got %q\nwant %q", tc.text, got, tc.want)
		}
	}
}

// texts makes a list of texts from strings.
func texts(list ...string) [][]byte {
	out := make([][]byte, len(list))
	for i, s := range list {
		out[i] = []byte(s)
	}

	return out
}

// TestScalars parses texts that are one scalar, and a few that are not
// JSON, and holds JSONRTL to the model.
func TestScalars(t *testing.T) {
	t.Parallel()

	newDumper(t).compare(texts(
		`0`, `7`, `-1`, `-0`, `2147483647`, `-2147483648`, `2147483648`, `-2147483649`, `4294967295`,
		`4294967296`, `9999999999`, `12345678901234567890`, `1.5`, `-0.5`, `1e3`, `1E+3`, `2.5e-3`, `0.0`,
		`1E38`, `1E39`, `-1E400`, `1e-39`, `1e-400`, `0.1`, `3.141592653589793`, `123456789012345678`,
		`true`, `false`, `null`, ` true `, "\t\r\n null\n",
		`""`, `"a"`, `"hello, world"`, `"a\"b\\c\/d"`, `"\b\f\n\r\t"`, `"\u0041\u00e9\u20AC"`,
		`"\ud83d\ude00"`, `"\ud800"`, `"\udc00x"`, `"\ud800\u0041"`, `"\ud800\ud800\udc00"`, `"\u0000"`,
		`"caf\u00e9 \u00fc"`, "\"caf\u00c3\u00a9\"",
		``, ` `, `-`, `+1`, `01`, `1.`, `.5`, `1e`, `1e+`, `1.5.2`, `tru`, `trux`, `nul`, `nullx`, `falsy`,
		`"abc`, "\"a\nb\"", `"a\qb"`, `"\u12G4"`, `"\u12`, `"\`, `'a'`, `1 2`, `true false`, "\x80", "1\x00",
	), model)
}
