package lex

import (
	"slices"

	"github.com/tucats/govax/internal/pli/source"
)

// Kind is what sort of token a Token is.
type Kind int

// The kinds of token. The operators and punctuation are Table 7-1's (the
// 1983 manual's 7.2.2); where the table gives two spellings of one
// operator (| and ! for OR, || and !! for concatenation) both are the one
// Kind, and the Token's Text says which was written.
const (
	// EOF ends every token list: the parser can always look at the next
	// token without checking for the end.
	EOF Kind = iota

	// Ident is an identifier, and so also a keyword: PL/I reserves no
	// words, and which identifiers are keywords depends on where they
	// stand (PHASE-119's Decision 6), which is the parser's to decide.
	Ident

	// Number is a fixed-point decimal constant: digits with at most one
	// decimal point (8.2.2.1). An integer constant is one too: VAX-11
	// PL/I has no fixed binary constants (8.2.1).
	Number

	// Float is a floating-point constant: a Number's form followed by E
	// and a signed exponent (8.2.3.1).
	Float

	// BinaryNumber is digits followed by the letter B, as 101B. That is
	// some other PL/I's fixed binary constant, and no part of VAX-11
	// PL/I (8.2.1: "There is no representation in VAX-11 PL/I for a
	// fixed-point binary constant"). It is a token of its own so that
	// sema can say so by name.
	BinaryNumber

	// HexNumber is IBM's 'hex'XN, a signed FIXED BINARY(31) constant
	// written in hexadecimal (a govax extension): Value is its value in
	// decimal, the hex digits taken as a longword's 32 bits.
	HexNumber

	// String is a character-string constant (8.3.1), perhaps with a
	// replication factor before it (8.4.5).
	String

	// BitString is a bit-string constant: a string followed by B, B1, B2,
	// B3, or B4 (8.4.1), perhaps with a replication factor.
	BitString

	// Bad is text that is no token: a number run into the name after it,
	// say. The lexer has reported it; the parser takes it where an operand
	// may stand, and nothing reports it again.
	Bad

	// The arithmetic operators.
	Plus  // +
	Minus // -
	Star  // *
	Slash // /
	Power // **

	// The comparison operators.
	Gt    // >
	Lt    // <
	Eq    // = (also assignment)
	NotGt // ^>
	NotLt // ^<
	Ne    // ^=
	Ge    // >=
	Le    // <=

	// The logical and string operators.
	Not    // ^
	And    // &
	Or     // | or !
	Concat // || or !!

	// The separators.
	LParen // (
	RParen // )
	Comma  // ,
	Semi   // ;
	Period // .
	Colon  // :
	Arrow  // -> (pointer qualification)

	// Percent begins a preprocessor statement, which internal/pli/prep
	// obeys and takes out of the tokens the parser reads.
	Percent // %
)

// kindNames are the kinds' names, for dumps and messages: an operator's
// is its (first) spelling.
var kindNames = map[Kind]string{
	EOF: "end of text", Ident: "identifier", Number: "number", Float: "float",
	BinaryNumber: "binary number", HexNumber: "hexadecimal number", String: "string", BitString: "bit string", Bad: "bad",
	Plus: "+", Minus: "-", Star: "*", Slash: "/", Power: "**",
	Gt: ">", Lt: "<", Eq: "=", NotGt: "^>", NotLt: "^<", Ne: "^=", Ge: ">=", Le: "<=",
	Not: "^", And: "&", Or: "|", Concat: "||",
	LParen: "(", RParen: ")", Comma: ",", Semi: ";", Period: ".", Colon: ":", Arrow: "->",
	Percent: "%",
}

// String is the kind's name.
func (k Kind) String() string {
	if name, ok := kindNames[k]; ok {
		return name
	}

	return "kind?"
}

// Token is one token of the program.
type Token struct {
	Kind Kind

	// Text is the token as written: an identifier in its own case, a
	// string with its apostrophes, doubled apostrophes, B suffix, and
	// replication factor.
	Text string

	// Value is what the token means, by kind:
	//   - Ident: the identifier in capitals, as PL/I compares names
	//     (7.2.3.1: "PL/I converts all lowercase letters to uppercase").
	//   - Number, Float, BinaryNumber: the text, in capitals (so a Float's
	//     exponent letter is E).
	//   - String: the characters of one copy of the string, doubled
	//     apostrophes made one; Repeat says how many copies.
	//   - BitString: one copy's bits as 0s and 1s, whatever the base
	//     written ('EF8'B4 is "111011111000").
	//   - anything else: the text.
	Value string

	// Precision and Scale are a number's: for a Number or BinaryNumber
	// the count of digits (leading zeros too: 007 is precision 3) and of
	// those after the point (8.2.2.1); for a Float the mantissa's digits,
	// and Scale 0.
	Precision, Scale int

	// Imaginary is set on a number written with IBM's I after it, 27I (a
	// govax extension): Text has the I, Value doesn't.
	Imaginary bool

	// Repeat is a String's or BitString's replication factor, and
	// Replicated whether it had one: (3)'AB' is Repeat 3. Without one,
	// Repeat is 1.
	Repeat     int
	Replicated bool

	// Base is a BitString's bits per character: 1 for B or B1, up to 4
	// for B4.
	Base int

	// Source is the Text the token was lexed from (one file's), and Start
	// and End its place there: Source.Chars[Start:End].
	Source     *source.Text
	Start, End int

	// Pos is where the token's first character came from, for messages.
	Pos source.Pos

	// Origin is set on a token the preprocessor made (internal/pli/prep):
	// what made it, and where. Such a token keeps the Source, Start, End,
	// and Pos of the use it replaced, so a message about it points at the
	// text the programmer wrote. A token of the source itself has none.
	Origin *Origin
}

// Maker is what made a token that isn't the source's own.
type Maker int

// The makers of tokens.
const (
	// Replace is %REPLACE: the token is its constant.
	Replace Maker = iota + 1

	// Variable is an active preprocessor variable: the token is part of
	// its value, lexed as program text.
	Variable

	// Procedure is an active preprocessor procedure invoked from program
	// text: the token is part of the value it returned, lexed as program
	// text.
	Procedure
)

// makerNames are the makers' names, for dumps.
var makerNames = map[Maker]string{Replace: "%REPLACE", Variable: "variable", Procedure: "procedure"}

// String is the maker's name.
func (m Maker) String() string {
	if name, ok := makerNames[m]; ok {
		return name
	}

	return "maker?"
}

// Origin is how the preprocessor made a token: by what (a %REPLACE, a
// variable's value, or a procedure's), from which name, where. A
// value may be rescanned and its names replaced in turn, so an origin
// names the origin of the use it replaced, Outer: a chain from the token
// back to the name the programmer wrote, which a listing walks to show each
// step of the replacement (PHASE-122's A.2 and A.10).
type Origin struct {
	Maker Maker

	// Name is the name replaced, in capitals.
	Name string

	// At is where the maker stands: a %REPLACE statement's %, where a
	// variable was declared (by %DECLARE, or by the %ACTIVATE that declared
	// it), or a procedure's label.
	At source.Pos

	// Use is where the name replaced was: the outermost use's position, as
	// every token of the chain has it.
	Use source.Pos

	// Outer is the origin of the name replaced, if the preprocessor made
	// that too; nil if it was the source's own.
	Outer *Origin
}

// Is reports whether the token is the identifier word, which must be given
// in capitals: tok.Is("DO"). Keywords are identifiers, so this is how the
// parser asks whether it has a keyword.
func (t Token) Is(word string) bool {
	return t.Kind == Ident && t.Value == word
}

// IsAny reports whether the token is one of the identifiers words.
func (t Token) IsAny(words ...string) bool {
	return slices.ContainsFunc(words, t.Is)
}
