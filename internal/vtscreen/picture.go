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
