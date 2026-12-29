package symbiont

import "strings"

// The block font of the flag and trailer pages: each character is drawn
// five columns wide and seven rows tall with the character itself, the
// way VMS 7.1's symbiont drew the user, file, and job names (the probes'
// printer output, testdata/prt161/vax and testdata/prt211b/vax).
// Characters sit in cells seven columns wide, two blanks between them. At
// double size each column and each row is printed twice: a cell twelve
// columns wide, fourteen rows.
//
// The glyphs that VMS printed in the probes are its own: every letter,
// the digits, '.', ';', '_', '-', and '$', which are the characters that
// a file's name can have. The rest (',', ':', '[', ']') are govax's,
// drawn in the same style.

const (
	glyphWidth  = 5
	glyphHeight = 7
	cellGap     = 2
)

// glyphs maps a character to its seven rows, '#' for a printed column.
// A character the font hasn't is drawn blank.
var glyphs = map[byte][glyphHeight]string{
	'A': {" ### ", "#   #", "#   #", "#   #", "#####", "#   #", "#   #"},
	'B': {"#### ", "#   #", "#   #", "#### ", "#   #", "#   #", "#### "},
	'C': {" ####", "#    ", "#    ", "#    ", "#    ", "#    ", " ####"},
	'D': {"#### ", "#   #", "#   #", "#   #", "#   #", "#   #", "#### "},
	'E': {"#####", "#    ", "#    ", "#### ", "#    ", "#    ", "#####"},
	'F': {"#####", "#    ", "#    ", "#### ", "#    ", "#    ", "#    "},
	'G': {" ####", "#    ", "#    ", "#    ", "# ###", "#   #", " ### "},
	'H': {"#   #", "#   #", "#   #", "#####", "#   #", "#   #", "#   #"},
	'I': {" ### ", "  #  ", "  #  ", "  #  ", "  #  ", "  #  ", " ### "},
	'J': {"    #", "    #", "    #", "    #", "#   #", "#   #", " ### "},
	'K': {"#   #", "#   #", "#  # ", "###  ", "#  # ", "#   #", "#   #"},
	'L': {"#    ", "#    ", "#    ", "#    ", "#    ", "#    ", "#####"},
	'M': {"#   #", "## ##", "# # #", "#   #", "#   #", "#   #", "#   #"},
	'N': {"#   #", "#   #", "##  #", "# # #", "#  ##", "#   #", "#   #"},
	'O': {" ### ", "#   #", "#   #", "#   #", "#   #", "#   #", " ### "},
	'P': {"#### ", "#   #", "#   #", "#### ", "#    ", "#    ", "#    "},
	'Q': {" ### ", "#   #", "#   #", "#   #", "# # #", "#  # ", " ## #"},
	'R': {"#### ", "#   #", "#   #", "#### ", "# #  ", "#  # ", "#   #"},
	'S': {" ####", "#    ", "#    ", " ### ", "    #", "    #", "#### "},
	'T': {"#####", "  #  ", "  #  ", "  #  ", "  #  ", "  #  ", "  #  "},
	'U': {"#   #", "#   #", "#   #", "#   #", "#   #", "#   #", "#####"},
	'V': {"#   #", "#   #", "#   #", "#   #", "#   #", " # # ", "  #  "},
	'W': {"#   #", "#   #", "#   #", "#   #", "# # #", "## ##", "#   #"},
	'X': {"#   #", "#   #", " # # ", "  #  ", " # # ", "#   #", "#   #"},
	'Y': {"#   #", "#   #", " # # ", "  #  ", "  #  ", "  #  ", "  #  "},
	'Z': {"#####", "    #", "   # ", "  #  ", " #   ", "#    ", "#####"},
	'0': {" ### ", "#   #", "#  ##", "# # #", "##  #", "#   #", " ### "},
	'1': {"  #  ", " ##  ", "  #  ", "  #  ", "  #  ", "  #  ", " ### "},
	'2': {" ### ", "#   #", "    #", "   # ", "  #  ", " #   ", "#####"},
	'3': {" ### ", "#   #", "    #", "   # ", "    #", "#   #", " ### "},
	'4': {"#  # ", "#  # ", "#  # ", "#####", "   # ", "   # ", "   # "},
	'5': {"#####", "#    ", "###  ", "   # ", "    #", "#   #", " ### "},
	'6': {" ### ", "#    ", "#    ", "#### ", "#   #", "#   #", " ### "},
	'7': {"#### ", "    #", "    #", "   # ", "  #  ", " #   ", "#    "},
	'8': {" ### ", "#   #", "#   #", " ### ", "#   #", "#   #", " ### "},
	'9': {" ### ", "#   #", "#   #", " ####", "    #", "    #", " ### "},
	'.': {"     ", "     ", "     ", "     ", "     ", "  ## ", "  ## "},
	';': {"  ## ", "  ## ", "     ", "  ## ", "  ## ", "   # ", "  #  "},
	',': {"     ", "     ", "     ", "  ## ", "  ## ", "   # ", "  #  "},
	':': {"     ", "  ## ", "  ## ", "     ", "  ## ", "  ## ", "     "},
	'_': {"     ", "     ", "     ", "     ", "     ", "     ", "#####"},
	'-': {"     ", "     ", "     ", "#####", "     ", "     ", "     "},
	'$': {"  #  ", " ####", "# #  ", " ### ", "  # #", "#### ", "  #  "},
	'[': {" ### ", " #   ", " #   ", " #   ", " #   ", " #   ", " ### "},
	']': {" ### ", "   # ", "   # ", "   # ", "   # ", "   # ", " ### "},
}

// blockWidth is the columns text takes in the block font: a cell per
// character less the last cell's gap.
func blockWidth(text string, double bool) int {
	if text == "" {
		return 0
	}

	cell := glyphWidth + cellGap
	if double {
		cell = 2*glyphWidth + cellGap
	}

	return len(text)*cell - cellGap
}

// blockRows draws text in the block font, each row indented by indent
// columns and its trailing blanks cut: seven rows, or fourteen at double
// size. A letter is drawn as its capital, with the capital itself.
func blockRows(text string, double bool, indent int) []string {
	text = strings.ToUpper(text)
	scale := 1

	if double {
		scale = 2
	}

	rows := make([]string, 0, glyphHeight*scale)

	for r := range glyphHeight {
		var b strings.Builder

		b.WriteString(strings.Repeat(" ", indent))

		for i := range len(text) {
			if i > 0 {
				b.WriteString(strings.Repeat(" ", cellGap))
			}

			ch := text[i]
			shape, ok := glyphs[ch]

			for c := range glyphWidth {
				mark := byte(' ')
				if ok && shape[r][c] == '#' {
					mark = ch
				}

				for range scale {
					b.WriteByte(mark)
				}
			}
		}

		row := strings.TrimRight(b.String(), " ")
		for range scale {
			rows = append(rows, row)
		}
	}

	return rows
}
