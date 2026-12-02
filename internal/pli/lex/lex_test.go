package lex

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// update rewrites the golden files from what the lexer produces:
// go test ./internal/pli/lex -update. Review the diff before committing.
var update = flag.Bool("update", false, "rewrite the golden .tokens files")

// lexLines lexes a file of the lines given, through the source pass, and
// returns the tokens (without the EOF) and the messages.
func lexLines(lines ...string) ([]Token, []diag.Message) {
	var messages diag.List

	text := source.Read(&source.File{Spec: "T.PLI", Lines: lines}, &messages)
	tokens := Lex(text, &messages)

	return tokens[:len(tokens)-1], messages.Messages()
}

// idents is the messages' identifiers, for comparing.
func idents(messages []diag.Message) string {
	var list []string
	for _, m := range messages {
		list = append(list, m.Ident)
	}

	return strings.Join(list, ",")
}

// kinds is the tokens' kinds, blank separated.
func kinds(tokens []Token) string {
	var list []string
	for _, t := range tokens {
		list = append(list, t.Kind.String())
	}

	return strings.Join(list, " ")
}

// TestOperators checks every operator and separator, both spellings of OR
// and concatenation, and that the longest operator is taken.
func TestOperators(t *testing.T) {
	t.Parallel()

	tokens, messages := lexLines("+ - * / ** > < = ^> ^< ^= >= <= ^ & | ! || !! ( ) , ; . : -> %", "***", "* *", "^ =", "--> <=>")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	want := "+ - * / ** > < = ^> ^< ^= >= <= ^ & | | || || ( ) , ; . : -> %" +
		" ** *" + // *** is ** then *
		" * *" + // two-character operators can't have blanks inside
		" ^ =" +
		" - -> <= >"

	if got := kinds(tokens); got != want {
		t.Errorf("kinds\n%s\nwant\n%s", got, want)
	}

	if tokens[16].Text != "!" || tokens[18].Text != "!!" {
		t.Errorf("the second spellings' texts are %q and %q", tokens[16].Text, tokens[18].Text)
	}
}

// TestIdentifiers checks names: their characters, their capitals, the
// 31-character limit, and keywords as plain identifiers.
func TestIdentifiers(t *testing.T) {
	t.Parallel()

	tokens, messages := lexLines("abc Abc $X _Y ss$_unwind ROUND1 IF")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	var values []string
	for _, tok := range tokens {
		if tok.Kind != Ident {
			t.Errorf("%s is a %s", tok.Text, tok.Kind)
		}

		values = append(values, tok.Value)
	}

	if got := strings.Join(values, " "); got != "ABC ABC $X _Y SS$_UNWIND ROUND1 IF" {
		t.Errorf("values %s", got)
	}

	if !tokens[6].Is("IF") || tokens[6].Is("if") || !tokens[0].IsAny("X", "ABC") {
		t.Error("Is and IsAny")
	}

	long := strings.Repeat("A", MaxName)

	_, messages = lexLines(long)
	if len(messages) != 0 {
		t.Errorf("a %d-character name: %v", MaxName, messages)
	}

	tokens, messages = lexLines(long + "B")
	if idents(messages) != "NAMELONG" || len(tokens) != 1 {
		t.Errorf("a longer name: %d tokens, %v", len(tokens), messages)
	}
}

// TestNumbers checks every numeric form, its precision and scale, and
// numbers run into names.
func TestNumbers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		text      string
		kind      Kind
		value     string
		precision int
		scale     int
	}{
		{"5", Number, "5", 1, 0},
		{"007", Number, "007", 3, 0},
		{"3.14", Number, "3.14", 3, 2},
		{".0004", Number, ".0004", 4, 4},
		{"12345.54", Number, "12345.54", 7, 2},
		{"7.", Number, "7.", 1, 0},
		{"2E10", Float, "2E10", 1, 0},
		{"32e-8", Float, "32E-8", 2, 0},
		{"1.5E+3", Float, "1.5E+3", 2, 0},
		{".5E1", Float, ".5E1", 1, 0},
		{"101B", BinaryNumber, "101B", 3, 0},
		{"1.1b", BinaryNumber, "1.1B", 2, 1},
	}

	for _, c := range cases {
		tokens, messages := lexLines(c.text)
		if len(messages) != 0 || len(tokens) != 1 {
			t.Errorf("%s: %d tokens, %v", c.text, len(tokens), messages)

			continue
		}

		tok := tokens[0]
		if tok.Kind != c.kind || tok.Value != c.value || tok.Precision != c.precision || tok.Scale != c.scale {
			t.Errorf("%s: %s %s p=%d q=%d, want %s %s p=%d q=%d", c.text, tok.Kind, tok.Value, tok.Precision,
				tok.Scale, c.kind, c.value, c.precision, c.scale)
		}
	}

	// A sign is an operator, and a lone point is a period.
	if tokens, _ := lexLines("-5 A.B"); kinds(tokens) != "- number identifier . identifier" {
		t.Errorf("-5 A.B: %s", kinds(tokens))
	}

	// A number run into a name is one Bad token, reported once.
	for _, text := range []string{"1TO", "1ELSE", "2E", "10BY", "3.X", "1B2"} {
		tokens, messages := lexLines(text + " ;")
		if kinds(tokens) != "bad ;" || idents(messages) != "BADNUMBER" || tokens[0].Text != text {
			t.Errorf("%s: %s, %v", text, kinds(tokens), messages)
		}
	}

	// An E with no exponent after it is a number run into a name, the
	// rest left as it is.
	if tokens, messages := lexLines("2E+X"); kinds(tokens) != "bad + identifier" || idents(messages) != "BADNUMBER" {
		t.Errorf("2E+X: %s, %v", kinds(tokens), messages)
	}
}

// TestStrings checks character strings: doubled apostrophes, a string over
// two lines, and the empty string.
func TestStrings(t *testing.T) {
	t.Parallel()

	tokens, messages := lexLines("'Hello' 'IT''S' '' ''''", "A = 'TWO", "  LINES';")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	want := []string{"Hello", "IT'S", "", "'"}
	for i, w := range want {
		if tokens[i].Kind != String || tokens[i].Value != w || tokens[i].Repeat != 1 || tokens[i].Replicated {
			t.Errorf("token %d: %s %q, want the string %q", i, tokens[i].Kind, tokens[i].Value, w)
		}
	}

	if tokens[1].Text != "'IT''S'" {
		t.Errorf("text %q", tokens[1].Text)
	}

	// The source pass drops the line end inside a string, keeping the
	// next line's blanks.
	if tokens[6].Value != "TWO  LINES" || tokens[6].Pos.Line.Number != 2 || tokens[6].Pos.Column != 5 {
		t.Errorf("the string over two lines: %q at %d:%d", tokens[6].Value, tokens[6].Pos.Line.Number, tokens[6].Pos.Column)
	}
}

// TestBitStrings checks each base, a B followed by more of a name, and bad
// digits.
func TestBitStrings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		text string
		base int
		bits string
	}{
		{"'0101'B", 1, "0101"},
		{"'1'b1", 1, "1"},
		{"'223'B2", 2, "101011"},
		{"'117'B3", 3, "001001111"},
		{"'EF8'B4", 4, "111011111000"},
		{"'ef8'b4", 4, "111011111000"},
		{"''B", 1, ""},
	}

	for _, c := range cases {
		tokens, messages := lexLines(c.text)
		if len(messages) != 0 || len(tokens) != 1 {
			t.Errorf("%s: %d tokens, %v", c.text, len(tokens), messages)

			continue
		}

		if tok := tokens[0]; tok.Kind != BitString || tok.Base != c.base || tok.Value != c.bits {
			t.Errorf("%s: %s B%d %s, want B%d %s", c.text, tok.Kind, tok.Base, tok.Value, c.base, c.bits)
		}
	}

	// A longer name after the apostrophe is a name of its own.
	if tokens, _ := lexLines("'A'BY 'A'B5 'A'B4X"); kinds(tokens) != "string identifier string identifier string identifier" {
		t.Errorf("'A'BY 'A'B5 'A'B4X: %s", kinds(tokens))
	}

	// A bad digit is reported at its column.
	tokens, messages := lexLines("X = '1021'B;")
	if idents(messages) != "BITDIGIT" || messages[0].Pos.Column != 8 || tokens[2].Value != "1001" {
		t.Errorf("'1021'B: %v, %q", messages, tokens[2].Value)
	}

	if _, messages := lexLines("'9G'B4"); idents(messages) != "BITDIGIT" || messages[0].Pos.Column != 3 {
		t.Errorf("'9G'B4: %v", messages)
	}

	if _, messages := lexLines("'" + strings.Repeat("1", MaxBitText) + "'B"); len(messages) != 0 {
		t.Errorf("%d bits: %v", MaxBitText, messages)
	}

	if _, messages := lexLines("'" + strings.Repeat("1", MaxBitText+1) + "'B"); idents(messages) != "BITLONG" {
		t.Errorf("%d bits: %v", MaxBitText+1, messages)
	}
}

// TestReplication checks replication factors: on character and bit
// strings, with blanks, and parentheses that aren't one.
func TestReplication(t *testing.T) {
	t.Parallel()

	tokens, messages := lexLines("(4)'season ' ( 400 ) '2'B2 (0)'X'")
	if len(messages) != 0 || len(tokens) != 3 {
		t.Fatalf("%d tokens, %v", len(tokens), messages)
	}

	if tok := tokens[0]; tok.Kind != String || tok.Value != "season " || tok.Repeat != 4 || !tok.Replicated ||
		tok.Text != "(4)'season '" || tok.Pos.Column != 1 {
		t.Errorf("(4)'season ': %+v", tok)
	}

	if tok := tokens[1]; tok.Kind != BitString || tok.Value != "10" || tok.Repeat != 400 || tok.Text != "( 400 ) '2'B2" {
		t.Errorf("(400)'2'B2: %+v", tok)
	}

	if tok := tokens[2]; tok.Repeat != 0 || !tok.Replicated {
		t.Errorf("(0)'X': %+v", tok)
	}

	// INITIAL's iteration factor needs parentheses of its own (8.4.5).
	tokens, _ = lexLines("((10)((2)'ABC')) (N)'X' (3) X (3)")
	if got := kinds(tokens); got != "( ( number ) ( string ) ) ( identifier ) string ( number ) identifier ( number )" {
		t.Errorf("kinds %s", got)
	}

	if _, messages := lexLines("(32768)'X'"); idents(messages) != "REPEATBIG" {
		t.Errorf("a factor too large: %v", messages)
	}
}

// TestBadCharacters checks a character that begins no token: reported,
// skipped, and lexing goes on.
func TestBadCharacters(t *testing.T) {
	t.Parallel()

	tokens, messages := lexLines("A = B # C;\x1b")
	if kinds(tokens) != "identifier = identifier identifier ;" || idents(messages) != "BADCHAR,BADCHAR" {
		t.Fatalf("%s, %v", kinds(tokens), messages)
	}

	if !strings.Contains(messages[0].Text, "'#'") || messages[0].Pos.Column != 7 || !strings.Contains(messages[1].Text, "%X1B") {
		t.Errorf("messages %v", messages)
	}
}

// TestEOF checks that the token list ends with EOF, even for an empty
// text, and that comments are blanks.
func TestEOF(t *testing.T) {
	t.Parallel()

	var messages diag.List

	empty := Lex(&source.Text{}, &messages)
	if len(empty) != 1 || empty[0].Kind != EOF {
		t.Errorf("empty text: %v", empty)
	}

	tokens, _ := lexLines("DECLARE/*COUNTER*/A;")
	if kinds(tokens) != "identifier identifier ;" {
		t.Errorf("a comment between names: %s", kinds(tokens))
	}
}

// TestGolden lexes each testdata/*.pli file and compares the dump, with the
// messages after it, to the .tokens file beside it.
func TestGolden(t *testing.T) {
	t.Parallel()

	sources, err := filepath.Glob("testdata/*.pli")
	if err != nil || len(sources) == 0 {
		t.Fatalf("no golden sources: %v", err)
	}

	for _, path := range sources {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		tokens, messages := lexLines(lines...)

		var b strings.Builder

		b.WriteString(Dump(append(tokens, Token{Kind: EOF})))

		for _, m := range messages {
			b.WriteString(m.String() + "\n")
		}

		golden := strings.TrimSuffix(path, ".pli") + ".tokens"

		if *update {
			if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
				t.Fatal(err)
			}

			continue
		}

		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatalf("%v (run with -update to make it)", err)
		}

		if b.String() != string(want) {
			t.Errorf("%s differs from %s:\n%s", path, golden, b.String())
		}
	}
}

// TestImaginary checks IBM's imaginary constants (a govax extension): a
// number with an I after it, either case, its Value the number alone.
func TestImaginary(t *testing.T) {
	t.Parallel()

	cases := []struct {
		text  string
		kind  Kind
		value string
	}{
		{"27I", Number, "27"},
		{"2.5i", Number, "2.5"},
		{"3.968E10I", Float, "3.968E10"},
		{"1011BI", BinaryNumber, "1011B"},
	}

	for _, c := range cases {
		tokens, messages := lexLines(c.text)
		if len(messages) != 0 || len(tokens) != 1 {
			t.Errorf("%s: %d tokens, %v", c.text, len(tokens), messages)

			continue
		}

		if tok := tokens[0]; tok.Kind != c.kind || tok.Value != c.value || !tok.Imaginary || tok.Text != c.text {
			t.Errorf("%s: %s %q imaginary %v, want %s %q", c.text, tok.Kind, tok.Value, tok.Imaginary, c.kind, c.value)
		}
	}

	// An I running into a name is a number run into a name, as before.
	for _, text := range []string{"2IN", "3IF"} {
		if tokens, messages := lexLines(text + " ;"); kinds(tokens) != "bad ;" || idents(messages) != "BADNUMBER" {
			t.Errorf("%s: %s, %v", text, kinds(tokens), messages)
		}
	}
}
