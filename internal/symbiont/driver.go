package symbiont

// Driver is what the printer's driver does to the text the symbiont
// sends it (A.4's "The printer"): it folds letters to capitals unless the
// printer prints lower case, expands tabs to blanks (stops every eight
// columns), drops an escape and a NUL, and cuts a line at the printer's width. A
// carriage return, line feed, or form feed passes, and starts a new line.
type Driver struct {
	Lowercase bool
	Width     int
}

// Apply is the text as the driver sends it to the paper.
func (d Driver) Apply(text []byte) []byte {
	out := make([]byte, 0, len(text))
	col := 0

	put := func(b byte) {
		if d.Width > 0 && col >= d.Width {
			return
		}

		out = append(out, b)
		col++
	}

	for _, b := range text {
		switch {
		case b == '\r' || b == '\n' || b == '\f':
			out = append(out, b)
			col = 0
		case b == '\t':
			for {
				put(' ')

				if col%8 == 0 || (d.Width > 0 && col >= d.Width) {
					break
				}
			}
		case b == 0x1B, b == 0:
			// An escape, and a NUL, the printer is never sent.
		case b >= 'a' && b <= 'z' && !d.Lowercase:
			put(b - 'a' + 'A')
		default:
			put(b)
		}
	}

	return out
}
