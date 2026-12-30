package message

// expression reads and evaluates an expression:
//
//	expression = term { ("+" | "-") term }
//	term       = shift { ("*" | "/") shift }
//	shift      = unary { "@" unary }
//	unary      = ("+" | "-") unary | primary
//	primary    = number | symbol | "(" expression ")"
//
// A number is decimal unless a radix operator precedes it (^X, ^O, ^D). A
// symbol is any symbol that the sources have defined by then. The shift
// operator @ moves its left operand left by its right operand, or right when
// the right operand is negative. Arithmetic is that of a VAX longword: 32
// bits, and a result that does not fit wraps round.
//
// VMS's answers show that multiplication binds tighter than addition (2+3*4
// is 14) and that parentheses group. Where the shift operator stands among
// the others is unconfirmed.
//
// qualifiers lists the qualifiers that may follow the expression in its
// statement. A slash before one of them ends the expression and is not a
// division: in ".FACILITY MSGA,1001 /PREFIX=MSGA_" the number is 1001. A
// statement with no qualifiers passes nil.
//
// The result is false if the expression is in error, which has then been
// reported.
func (p *parser) expression(qualifiers []string) (int32, bool) {
	v, ok := p.term(qualifiers)

	for ok {
		t := p.peek()

		switch {
		case t.is('+'):
			p.next()

			var r int32
			if r, ok = p.term(qualifiers); ok {
				v += r
			}

		case t.is('-'):
			p.next()

			var r int32
			if r, ok = p.term(qualifiers); ok {
				v -= r
			}

		default:
			return v, true
		}
	}

	return 0, false
}

// term reads the operands of multiplications and divisions.
func (p *parser) term(qualifiers []string) (int32, bool) {
	v, ok := p.shift()

	for ok {
		t := p.peek()

		switch {
		case t.is('*'):
			p.next()

			var r int32
			if r, ok = p.shift(); ok {
				v *= r
			}

		case t.is('/') && !p.qualifierFollows(qualifiers):
			p.next()

			var r int32
			if r, ok = p.shift(); ok {
				if r == 0 {
					// Unconfirmed: VMS was not asked to divide by 0.
					p.fail(StatusBadValue, "", nil)

					return 0, false
				}

				// Go wraps the one division that overflows, the
				// most negative longword by -1, as the VAX does.
				v /= r
			}

		default:
			return v, true
		}
	}

	return 0, false
}

// qualifierFollows reports whether the slash that is the next token starts
// one of the statement's qualifiers. It looks at the word after the slash
// without taking either.
func (p *parser) qualifierFollows(qualifiers []string) bool {
	if len(qualifiers) == 0 {
		return false
	}

	// Looking two tokens ahead: remember the scanner's place, read the
	// slash and the word, and put the place back.
	saved := p.scanner

	p.next()

	word := p.next()

	p.scanner = saved

	if word.kind != tokenSymbol {
		return false
	}

	_, ok := keyword(word.upper, qualifiers)

	return ok
}

// shift reads the operands of shifts.
func (p *parser) shift() (int32, bool) {
	v, ok := p.unary()

	for ok && p.peek().is('@') {
		p.next()

		var count int32
		if count, ok = p.unary(); ok {
			v = shiftLongword(v, count)
		}
	}

	return v, ok
}

// shiftLongword shifts v left by count bits, or right by -count bits when
// count is negative. A right shift keeps the sign, as the VAX instruction
// ASHL does.
func shiftLongword(v, count int32) int32 {
	switch {
	case count >= 32:
		return 0
	case count >= 0:
		return v << uint(count)
	case count <= -32:
		return v >> 31
	}

	return v >> uint(-count)
}

// unary reads an operand with any signs before it.
func (p *parser) unary() (int32, bool) {
	t := p.peek()

	switch {
	case t.is('+'):
		p.next()

		return p.unary()

	case t.is('-'):
		p.next()

		v, ok := p.unary()

		return -v, ok
	}

	return p.primary()
}

// primary reads a number, a symbol, or an expression in parentheses.
func (p *parser) primary() (int32, bool) {
	t := p.next()

	switch {
	case t.kind == tokenNumber:
		return t.value, true

	case t.kind == tokenSymbol:
		v, ok := p.symbols[t.upper]
		if !ok {
			p.syntax(t)

			return 0, false
		}

		return int32(v), true

	case t.is('('):
		// Inside parentheses a slash is always a division.
		v, ok := p.expression(nil)
		if !ok {
			return 0, false
		}

		if closing := p.next(); !closing.is(')') {
			p.syntax(closing)

			return 0, false
		}

		return v, true
	}

	p.syntax(t)

	return 0, false
}
