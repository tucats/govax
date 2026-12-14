package vtscreen

import (
	"fmt"
	"strconv"
	"strings"
)

// Picture is the screen drawn as text for people to read (the phase doc's
// Decision 5): a heading with the size, the cursor, and the modes that
// matter to keys and layout, then each row in full between bars, and then
// the renditions as runs of columns. The capture writes it as "#" lines.
// It is not meant to be read back; tests read a Screen through its
// methods.
//
//	SCREEN 80x24, cursor 3,1, keypad numeric, cursor keys normal
//	   1 |The first line of the file                    ...|
//	  24 | Buffer: MAIN                                 ...|
//	     reverse: row 24, columns 1-80
func (s *Screen) Picture() string {
	var sb strings.Builder

	sb.WriteString(s.heading())

	for r := range s.rows {
		fmt.Fprintf(&sb, "\n%4d |%s|", r+1, s.Row(r+1))

		switch s.size[r] {
		case DoubleWidth:
			sb.WriteString(" double width")
		case DoubleHeightTop:
			sb.WriteString(" double height, top half")
		case DoubleHeightBottom:
			sb.WriteString(" double height, bottom half")
		}
	}

	for r := range s.rows {
		for _, a := range []struct {
			attr Attr
			name string
		}{{Bold, "bold"}, {Underline, "underline"}, {Blink, "blink"}, {Reverse, "reverse"}} {
			if runs := s.runs(r, a.attr); runs != "" {
				fmt.Fprintf(&sb, "\n     %s: row %d, columns %s", a.name, r+1, runs)
			}
		}
	}

	return sb.String()
}

// heading is the picture's first line.
func (s *Screen) heading() string {
	row, col := s.Cursor()
	parts := []string{fmt.Sprintf("SCREEN %dx%d, cursor %d,%d", s.cols, s.rows, row, col)}

	if s.modes.KeypadApplication {
		parts = append(parts, "keypad application")
	} else {
		parts = append(parts, "keypad numeric")
	}

	if s.modes.CursorKeys {
		parts = append(parts, "cursor keys application")
	} else {
		parts = append(parts, "cursor keys normal")
	}

	// The rest only when they differ from the power-up state.
	if !s.modes.ANSI {
		parts = append(parts, "VT52 mode")
	}

	if s.top != 0 || s.bottom != s.rows-1 {
		parts = append(parts, fmt.Sprintf("scrolling region %d-%d", s.top+1, s.bottom+1))
	}

	if s.modes.Origin {
		parts = append(parts, "origin mode")
	}

	if !s.modes.Autowrap {
		parts = append(parts, "no autowrap")
	}

	if s.modes.NewLine {
		parts = append(parts, "new line mode")
	}

	if s.modes.ReverseScreen {
		parts = append(parts, "reverse screen")
	}

	return strings.Join(parts, ", ")
}

// runs lists the columns of row r (0-based) whose cells have attr, as
// runs counted from 1: "1-5, 10, 12-14". Empty when there are none.
func (s *Screen) runs(r int, attr Attr) string {
	var parts []string

	cells := s.grid[r][:s.width(r)]

	for c := 0; c < len(cells); {
		if cells[c].Attr&attr == 0 {
			c++

			continue
		}

		start := c
		for c < len(cells) && cells[c].Attr&attr != 0 {
			c++
		}

		if c-start == 1 {
			parts = append(parts, strconv.Itoa(start+1))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", start+1, c))
		}
	}

	return strings.Join(parts, ", ")
}

// State is what Picture leaves out, as lines of text: the pending wrap,
// the rendition and character sets in use, DECSC's saved cursor, every
// mode, the tab stops, the LEDs, and the bells. The web terminal's
// JavaScript core gives the same text (internal/webline's
// static/vt100/picture.js), so that the cross-check between the two
// models (docs/planning/PHASE-181 - web emulator core.md, subtask 8)
// compares everything, not only what shows:
//
//	STATE pending wrap no, rendition none, G0 ASCII, G1 ASCII, using G0
//	saved cursor none
//	modes ANSI DECAWM DECARM
//	tab stops 9 17 25 33 41 49 57 65 73 81 89 97 105 113 121 129
//	LEDs none
//	bells 0
func (s *Screen) State() string {
	var sb strings.Builder

	wrap := "no"
	if s.pendingWrap {
		wrap = "yes"
	}

	fmt.Fprintf(&sb, "STATE pending wrap %s, %s", wrap, cursorDetail(s.cur))

	if s.saved == nil {
		sb.WriteString("\nsaved cursor none")
	} else {
		fmt.Fprintf(&sb, "\nsaved cursor %d,%d, %s", s.saved.row+1, s.saved.col+1, cursorDetail(*s.saved))
	}

	m := s.modes

	var modes []string

	for _, mode := range []struct {
		on   bool
		name string
	}{
		{m.ANSI, "ANSI"}, {m.CursorKeys, "DECCKM"}, {m.KeypadApplication, "DECKPAM"},
		{m.Columns132, "DECCOLM"}, {m.SmoothScroll, "DECSCLM"}, {m.ReverseScreen, "DECSCNM"},
		{m.Origin, "DECOM"}, {m.Autowrap, "DECAWM"}, {m.AutoRepeat, "DECARM"},
		{m.Interlace, "DECINLM"}, {m.NewLine, "LNM"},
	} {
		if mode.on {
			modes = append(modes, mode.name)
		}
	}

	sb.WriteString("\nmodes " + listOrNone(modes))

	var stops []string

	for c, set := range s.tabs {
		if set {
			stops = append(stops, strconv.Itoa(c+1))
		}
	}

	sb.WriteString("\ntab stops " + listOrNone(stops))

	var leds []string

	for i, on := range s.leds {
		if on {
			leds = append(leds, strconv.Itoa(i+1))
		}
	}

	sb.WriteString("\nLEDs " + listOrNone(leds))
	fmt.Fprintf(&sb, "\nbells %d", s.bells)

	return sb.String()
}

// cursorDetail is a cursor state's rendition and character sets, as
// State writes them.
func cursorDetail(c cursorState) string {
	var names []string

	for _, a := range []struct {
		attr Attr
		name string
	}{{Bold, "bold"}, {Underline, "underline"}, {Blink, "blink"}, {Reverse, "reverse"}} {
		if c.attr&a.attr != 0 {
			names = append(names, a.name)
		}
	}

	return fmt.Sprintf("rendition %s, G0 %s, G1 %s, using G%d",
		listOrNone(names), charsetName(c.g[0]), charsetName(c.g[1]), c.shift)
}

// charsetName is a character set's name in State.
func charsetName(cs Charset) string {
	switch cs {
	case UK:
		return "UK"
	case SpecialGraphics:
		return "special graphics"
	}

	return "ASCII"
}

// listOrNone is the words joined by spaces, or "none" when there are
// none.
func listOrNone(words []string) string {
	if len(words) == 0 {
		return "none"
	}

	return strings.Join(words, " ")
}
