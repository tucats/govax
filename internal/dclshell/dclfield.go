package dclshell

import (
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// A symbol's field assigned in place, the two forms the DCL Dictionary
// gives the assignment statements:
//
//	symbol-name[offset,size] :=[=] replacement-string
//	symbol-name[bit-position,size] =[=] replacement-expression
//
// The first overlays size characters of the symbol's string from offset
// (0 the first) with the string, padded with blanks or cut to size; an
// offset past the string's end puts blanks between. The second overlays
// size bits of the symbol's value from bit-position (0 the low bit of an
// integer, or of a string's first character) with the expression's
// integer: an integer symbol stays an integer, a string symbol, or one not
// yet defined (a null string), stays a string, grown with null characters
// as far as the field reaches (govax's choice: the Dictionary says only
// that the overlay is on a null string). A testdata/sel139 round 2
// procedure writes a record of control characters so, "CC[8,8] = 7".

// The Dictionary's limits: a string's offset at most 768, and offset and
// size together at most 769; a bit field in a string within its first
// 6152 bits, in an integer within its 32; a size over 32 bits is 32.
const (
	maxFieldOffset    = 768
	maxStringFieldEnd = 769
	maxStringBits     = 6152
	maxFieldBits      = 32
)

// splitFieldAssignment splits line, if it's an assignment to a symbol's
// field (no blank between the name and its "["), into the symbol's name,
// the text between the brackets, the operator, and the text after it.
func splitFieldAssignment(line string) (name, field, op, value string, ok bool) {
	i := 0
	for i < len(line) && isDCLSymbolChar(line[i]) {
		i++
	}

	name = line[:i]
	if name == "" || !isDCLSymbolStart(name[0]) || i >= len(line) || line[i] != '[' {
		return "", "", "", "", false
	}

	end := strings.IndexByte(line[i:], ']')
	if end < 0 {
		return "", "", "", "", false
	}

	field = line[i+1 : i+end]
	rest := strings.TrimLeft(line[i+end+1:], " \t")

	for _, o := range []string{":==", ":=", "==", "="} {
		if strings.HasPrefix(rest, o) {
			return name, field, o, rest[len(o):], true
		}
	}

	return "", "", "", "", false
}

// assignField assigns the field of the symbol written as name that field
// ("offset,size" or "bit-position,size") names, by operator op, from the
// text after it: in the global table for ":==" or "==", otherwise in the
// current level's local one, as assignIn does.
func (c *Interpreter) assignField(name, field, op, text string) error {
	t := &c.dclSymbols

	full := strings.ToUpper(name)
	if strings.Contains(full, "*") {
		return vmserrors.New(vmserrors.CLI_EXPSYN, name)
	}

	// The offset (or bit position) and size are integer expressions.
	first, second, found := strings.Cut(field, ",")
	if !found {
		return vmserrors.New(vmserrors.CLI_EXPSYN, field)
	}

	pos, err := c.fieldNumber(first)
	if err != nil {
		return err
	}

	size, err := c.fieldNumber(second)
	if err != nil {
		return err
	}

	current, defined := t.lookup(full)

	var value dclValue

	if strings.HasPrefix(op, ":") {
		value, err = overlayString(current.value, pos, size, dclText(text, false))
	} else {
		var v dclValue

		v, err = evaluateDCLExpression(t.substituteAmpersands(upcaseOutsideQuotes(text), false), t, c)
		if err != nil {
			return err
		}

		old := dclString("")
		if defined {
			old = dclString(current.value)
			if current.integer {
				old = dclInteger(dclString(current.value).Int())
			}
		}

		value, err = overlayBits(old, pos, size, v.Int())
	}

	if err != nil {
		return err
	}

	global := strings.HasSuffix(op, "==")

	table := t.local()
	if global {
		table = t.globals()
	}

	minLength := len(full)
	if sym, ok := table[full]; ok {
		minLength = sym.minLength
	}

	table[full] = dclSymbol{name: full, minLength: minLength, value: value.String(), global: global, integer: value.integer}

	return nil
}

// fieldNumber is the value of one of a field's integer expressions.
func (c *Interpreter) fieldNumber(text string) (int, error) {
	t := &c.dclSymbols

	v, err := evaluateDCLExpression(t.substituteAmpersands(upcaseOutsideQuotes(strings.TrimSpace(text)), false), t, c)
	if err != nil {
		return 0, err
	}

	return int(v.Int()), nil
}

// overlayString is s with size characters from offset replaced by repl,
// padded with blanks or cut to size, and blanks between s's end and
// offset.
func overlayString(s string, offset, size int, repl string) (dclValue, error) {
	if offset < 0 || size < 0 || offset > maxFieldOffset || offset+size > maxStringFieldEnd {
		return dclValue{}, vmserrors.New(vmserrors.CLI_INVRANGE)
	}

	if len(s) < offset {
		s += strings.Repeat(" ", offset-len(s))
	}

	if len(repl) < size {
		repl += strings.Repeat(" ", size-len(repl))
	}

	repl = repl[:size]

	tail := ""
	if offset+size < len(s) {
		tail = s[offset+size:]
	}

	return dclString(s[:offset] + repl + tail), nil
}

// overlayBits is old with size bits from pos replaced by n's low bits.
func overlayBits(old dclValue, pos, size int, n int32) (dclValue, error) {
	size = min(size, maxFieldBits)

	if pos < 0 || size < 0 {
		return dclValue{}, vmserrors.New(vmserrors.CLI_INVRANGE)
	}

	if old.integer {
		if pos >= maxFieldBits || pos+size > maxFieldBits {
			return dclValue{}, vmserrors.New(vmserrors.CLI_INVRANGE)
		}

		mask := uint32((uint64(1)<<size)-1) << pos
		v := uint32(old.num)&^mask | uint32(n)<<pos&mask

		return dclInteger(int32(v)), nil
	}

	if pos >= maxStringBits || pos+size > maxStringBits {
		return dclValue{}, vmserrors.New(vmserrors.CLI_INVRANGE)
	}

	// A string's bits run from its first character's low bit, eight to a
	// character, the string grown with nulls as far as the field reaches.
	b := []byte(old.str)
	if need := (pos + size + 7) / 8; len(b) < need {
		b = append(b, make([]byte, need-len(b))...)
	}

	for k := range size {
		bit := pos + k
		if uint32(n)>>k&1 != 0 {
			b[bit/8] |= 1 << (bit % 8)
		} else {
			b[bit/8] &^= 1 << (bit % 8)
		}
	}

	return dclString(string(b)), nil
}
