package listing

import (
	"fmt"
	"strings"
)

// /MACHINE_CODE: the generated code in the listing, each instruction with
// its offset in its psect and the bytes it assembled to, then its MACRO
// text, as the User's Guide's Figure A-4 shows a statement's code (in the
// MACRO file's upper case, govax's choice):
//
//	   10   2            POINT.X = I;
//	             0000002C  3C AD D6 56              CVTWL   SHAPES.I(FP),R6
//	             00000030  D0 56 EF 00 00 00 00     MOVL    R6,SHAPES.POINT
//
// INTERSPERSED (the default) puts a line's code under it, wherever the
// code is in the MACRO file: a begin block's under its own lines, though
// the block is a routine of its own. BEFORE and AFTER put all of it, in
// the MACRO file's order, before or after the source, each run of a line's
// code under that line's number. %NOLIST_MACHINE leaves out the code of
// the lines after it until %LIST_MACHINE.

// Machine placements: where /MACHINE_CODE puts the code.
const (
	MachineInterspersed = "INTERSPERSED"
	MachineBefore       = "BEFORE"
	MachineAfter        = "AFTER"
)

// MachineGroup is a run of one PL/I line's code, in the MACRO file's
// order.
type MachineGroup struct {
	// Line is the PL/I line's number in the compilation.
	Line int

	// Code are its instructions (and labels).
	Code []MachineLine
}

// MachineLine is one line of code: its MACRO text, and, when the
// assembly is known, its offset and bytes.
type MachineLine struct {
	Text   string
	Known  bool
	Offset uint32
	Bytes  []byte
}

// bytesShown is how many bytes a machine code line shows before its text;
// an instruction with more goes on on the next line.
const bytesShown = 8

// machineLines are a group's lines as the listing shows them.
func machineLines(code []MachineLine) []string {
	var out []string

	pad := strings.Repeat(" ", 13)

	for _, c := range code {
		if !c.Known {
			out = append(out, strings.TrimRight(fmt.Sprintf("%s%-8s  %-*s  %s", pad, "", bytesShown*3-1, "", expand(c.Text)), " "))

			continue
		}

		bytes := c.Bytes
		first := true

		for first || len(bytes) > 0 {
			n := min(len(bytes), bytesShown)
			hex := make([]string, n)

			for i, b := range bytes[:n] {
				hex[i] = fmt.Sprintf("%02X", b)
			}

			offset, text := "", ""
			if first {
				offset, text = fmt.Sprintf("%08X", c.Offset), expand(c.Text)
			}

			out = append(out, strings.TrimRight(fmt.Sprintf("%s%-8s  %-*s  %s", pad, offset, bytesShown*3-1, strings.Join(hex, " "), text), " "))
			bytes = bytes[n:]
			first = false
		}
	}

	return out
}

// machineByLine is each PL/I line's code, its groups joined in order.
func machineByLine(groups []MachineGroup) map[int][]MachineLine {
	by := map[int][]MachineLine{}

	for _, g := range groups {
		by[g.Line] = append(by[g.Line], g.Code...)
	}

	return by
}

// machineSection writes the code BEFORE or AFTER puts apart from the
// source: each group under its line's number, in the MACRO file's order,
// but the groups of lines %NOLIST_MACHINE hides.
func (p *pager) machineSection(hidden map[int]bool) {
	if len(p.in.Machine) == 0 {
		return
	}

	p.needPage = true
	p.keep([]string{"MACHINE CODE", ""})

	for _, g := range p.in.Machine {
		if hidden[g.Line] {
			continue
		}

		p.keep(append([]string{fmt.Sprintf("%5d", g.Line)}, machineLines(g.Code)...))
	}
}
