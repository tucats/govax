package debugger

import (
	"encoding/binary"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vaxfloat"
	"github.com/tucats/govax/internal/vmserrors"
)

// A PL/I program's variables, in a program compiled /DEBUG
// (docs/planning/PHASE-132 - PLI compiler usability.md, subtask 10).
//
// As with FORTRAN (fortran.go), the session's language stays the module's,
// MACRO, and the compiler's table in the MACRO file (dbgtable's
// plitable.go) says what MACRO's records can't: a bare name X means the X
// of the block the program is in, or of the block around that, by PL/I's
// scope (11.2), reached through each block's static link; ROUTINE\X is X
// of the block named (a procedure's name, or BEGIN%n); POINT.X, partly
// qualified as PL/I allows, a structure's member; A(2,3) or A(2).B an
// element, the subscripts in any position (10.2.4), each one an
// expression or a range (A(1:3)); P->X a based variable at the address P
// holds; and X based on its declared pointer through that pointer. Each is
// shown as its PL/I type: FIXED DECIMAL with its point, a string in
// quotation marks (a VARYING one its current length), a bit string as
// '1010'B, a PICTURE in quotation marks, a structure member by member
// (the VMS Debugger Manual's E.10). SET LANGUAGE PLI makes the radix
// decimal and a period in a name a member's, as E.10 says PL/I's are.

// pliPlace is one thing to show or change: a variable, a member, or one
// element.
type pliPlace struct {
	name string // as the debugger shows it: SHAPES\POINT.X, NAMES(2)

	// addr is where it starts, and bit how many bits on from there a bit
	// string does; reg says addr is a register's number, the value in it.
	addr uint32
	bit  int
	reg  bool

	// v is the variable or member, whose Type says how to show it, and
	// length a string's length (or maximum) when the program sets it.
	v      *dbgtable.PLIVar
	length int

	// major is the structure a member is in, whose members a structure
	// place is shown by, and offset the place's bit offset in it.
	major  *dbgtable.PLIVar
	offset int
}

// pliTable is a module's PL/I table, read once.
func (d *Debugger) pliTable(mod *dbgsym.Module) *dbgtable.PLITable {
	if t, seen := d.pliTables[mod]; seen {
		return t
	}

	if d.pliTables == nil {
		d.pliTables = map[*dbgsym.Module]*dbgtable.PLITable{}
	}

	t := dbgtable.ParsePLI(d.Machine.ModuleSource(mod))
	d.pliTables[mod] = t

	return t
}

// pliScope is a block where names are looked for: its table entry, and the
// frame of the activation whose variables they are (zero if none is
// active, when only a STATIC variable can be found).
type pliScope struct {
	block  *dbgtable.PLIBlock
	table  *dbgtable.PLITable
	frame  fortranFrame
	active bool
	mod    *dbgsym.Module
	prog   *dbgsym.Program
}

// pliFrameScope is the scope of a frame's routine, if it is a PL/I
// program's with a table.
func (d *Debugger) pliFrameScope(f fortranFrame) (pliScope, bool) {
	prog := d.Machine.DebugProgramAt(f.pc)
	if prog == nil {
		return pliScope{}, false
	}

	routine, mod, ok := prog.RoutineAt(f.pc)
	if !ok {
		return pliScope{}, false
	}

	table := d.pliTable(mod)
	if table == nil {
		return pliScope{}, false
	}

	block := table.Routines[routine.Name]
	if block == nil {
		return pliScope{}, false
	}

	return pliScope{block: block, table: table, frame: f, active: true, mod: mod, prog: prog}, true
}

// pliFramesFromScope are the active frames, innermost first, from the call
// level SET SCOPE chose.
func (d *Debugger) pliFramesFromScope() []fortranFrame {
	frames := d.fortranFrames()
	if level, _, ok := d.registerPlace(d.callLevels()); ok && level < len(frames) {
		frames = frames[level:]
	}

	return frames
}

// pliParent is the scope of the block around s's: its frame through s's
// static link when s has one, else its nearest activation on the stack.
func (d *Debugger) pliParent(s pliScope) (pliScope, bool) {
	parent := s.table.Routines[s.block.Parent]
	if parent == nil {
		return pliScope{}, false
	}

	up := pliScope{block: parent, table: s.table, mod: s.mod, prog: s.prog}

	if s.active && s.block.HasLink {
		if fp, err := d.long(s.frame.fp + uint32(int32(s.block.Link))); err == nil && fp != 0 {
			up.frame, up.active = d.frameAtFP(fp), true

			return up, true
		}
	}

	return d.pliActivation(up), true
}

// frameAtFP is the frame whose FP is fp, its AP read from the frame.
func (d *Debugger) frameAtFP(fp uint32) fortranFrame {
	for _, f := range d.fortranFrames() {
		if f.fp == fp {
			return f
		}
	}

	ap, _ := d.long(fp + 8)

	return fortranFrame{ap: ap, fp: fp}
}

// pliActivation is s with the frame of its block's nearest activation on
// the stack, from SET SCOPE's level, if one is active.
func (d *Debugger) pliActivation(s pliScope) pliScope {
	for _, f := range d.pliFramesFromScope() {
		if here, ok := d.pliFrameScope(f); ok && here.mod == s.mod && here.block == s.block {
			s.frame, s.active = f, true

			return s
		}
	}

	return s
}

// pliStartScope is where a name is first looked for: the block a path
// names (MODULE\ROUTINE\ or ROUTINE\, by its PL/I or MACRO name), or the
// block of the nearest PL/I routine on the stack from SET SCOPE's level.
func (d *Debugger) pliStartScope(path string) (pliScope, bool) {
	parts := strings.Split(strings.TrimSuffix(path, `\`), `\`)
	if path == "" {
		for _, f := range d.pliFramesFromScope() {
			if s, ok := d.pliFrameScope(f); ok {
				return s, true
			}
		}

		return pliScope{}, false
	}

	module, routine := "", parts[len(parts)-1]
	if len(parts) > 1 {
		module = parts[0]
	}

	for _, prog := range d.Machine.DebugPrograms() {
		for _, mod := range prog.Modules {
			if module != "" && !strings.EqualFold(mod.Name, module) {
				continue
			}

			table := d.pliTable(mod)
			if table == nil {
				continue
			}

			for _, b := range table.Routines {
				if strings.EqualFold(b.PLIName, routine) || strings.EqualFold(b.Name, routine) {
					return d.pliActivation(pliScope{block: b, table: table, mod: mod, prog: prog}), true
				}
			}
		}
	}

	return pliScope{}, false
}

// pliFind finds what a reference's names mean: the variable (or member)
// in the first block from s outward that has one, and that block's scope.
// A member is found by its own name, or by names along its path in order,
// as long as the reference means one member (10.2.3).
func (d *Debugger) pliFind(s pliScope, names []string) (*dbgtable.PLIVar, *dbgtable.PLIVar, pliScope, bool) {
	for {
		if v, major, ok := pliLookup(s.block, names); ok {
			return v, major, s, true
		}

		up, ok := d.pliParent(s)
		if !ok {
			return nil, nil, pliScope{}, false
		}

		s = up
	}
}

// pliLookup finds names in one block: a variable, or a member and its
// major structure.
func pliLookup(b *dbgtable.PLIBlock, names []string) (*dbgtable.PLIVar, *dbgtable.PLIVar, bool) {
	if len(names) == 1 {
		if v := b.Vars[names[0]]; v != nil {
			return v, nil, true
		}
	}

	var (
		found, foundMajor *dbgtable.PLIVar
		count             int
	)

	last := names[len(names)-1]

	for _, major := range b.Order {
		if len(names) > 1 && major.Name == last {
			continue // a major structure is named alone
		}

		for _, m := range major.Members {
			if m.Name == last && pathHas(m.Path, names) {
				found, foundMajor = m, major
				count++
			}
		}
	}

	return found, foundMajor, count == 1
}

// pathHas reports whether names are among a member's path's names, in
// order, the last of them the path's last.
func pathHas(path string, names []string) bool {
	parts := strings.Split(path, ".")
	i := 0

	for _, p := range parts {
		if i < len(names) && p == names[i] {
			i++
		}
	}

	return i == len(names) && parts[len(parts)-1] == names[len(names)-1]
}

// pliPlaces says what a location means if it's a PL/I variable: ok is false
// if it isn't one, and the location is anyone else's to read. A whole array
// is each of its elements, in row-major order (10.1.5), as the program
// stores it; a structure is one place, shown member by member.
func (d *Debugger) pliPlaces(item string) (places []pliPlace, ok bool, err error) {
	item = strings.TrimSpace(item)

	// P->X: X at the address the pointer P holds. P may itself be one
	// reached through a pointer, P->N.NEXT->N.KID: the last arrow, outside
	// any parentheses, divides the reference, so the left part, resolved
	// first, is the pointer.
	if left, right, pointer := lastArrow(item); pointer {
		ptrs, ok, err := d.pliPlaces(left)
		if !ok || err != nil {
			return nil, ok, err
		}

		if len(ptrs) != 1 || ptrs[0].v.Type != "P" {
			return nil, true, vmserrors.New(vmserrors.DBG_SYNTAX, item)
		}

		data, err := d.pliBytes(ptrs[0])
		if err != nil {
			return nil, true, err
		}

		at := binary.LittleEndian.Uint32(data)

		return d.pliReference(strings.TrimSpace(right), &at)
	}

	return d.pliReference(item, nil)
}

// lastArrow divides item at its last ->, outside parentheses: the
// pointer's reference and the based variable's.
func lastArrow(item string) (left, right string, found bool) {
	depth := 0

	for i := len(item) - 1; i > 0; i-- {
		switch item[i] {
		case ')':
			depth++
		case '(':
			depth--
		case '>':
			if depth == 0 && item[i-1] == '-' {
				return item[:i-1], item[i+1:], true
			}
		}
	}

	return item, "", false
}

// pliReference is a reference's places; based, when it isn't nil, is the
// address a based variable is at (P->X), its own pointer's otherwise.
func (d *Debugger) pliReference(item string, based *uint32) ([]pliPlace, bool, error) {
	path := fortranPath.FindString(item)

	parts, ok := scanItem(item[len(path):])
	if !ok {
		return nil, false, nil
	}

	var (
		names []string
		subs  []string
	)

	for _, p := range parts {
		switch p.kind {
		case 'n':
			names = append(names, p.text)
		case '(':
			subs = append(subs, splitTopLevel(p.text[1:len(p.text)-1])...)
		case '%':
			return nil, false, nil
		}
	}

	start, ok := d.pliStartScope(path)
	if !ok {
		return nil, false, nil
	}

	v, major, scope, ok := d.pliFind(start, names)
	if !ok {
		return nil, false, nil
	}

	top := v
	if major != nil {
		top = major
	}

	addr, reg, length, err := d.pliStorage(top, scope, based)
	if err != nil {
		return nil, true, err
	}

	// An array whose bounds are computed at its block's entry: the table
	// doesn't know its bounds, but its descriptor does.
	if top.Place.Kind == dbgtable.DescribedFrame && based == nil {
		if v, err = d.pliDescribed(top, v, addr); err != nil {
			return nil, true, err
		}

		if major != nil {
			if major, err = d.pliDescribed(top, major, addr); err != nil {
				return nil, true, err
			}
		}

		if addr, err = d.long(addr + 4); err != nil { // DSC$A_POINTER
			return nil, true, err
		}
	}

	place := pliPlace{name: strings.ToUpper(path) + strings.Join(names, "."), v: v}

	if major != nil {
		place.major, place.offset = major, v.Offset
	} else if v.Type == "S" {
		place.major = v
	}

	place.addr, place.reg, place.length = addr+uint32(place.offset/8), reg, length
	place.bit = place.offset % 8

	if major == nil && v.Size > 0 && length == 0 {
		place.length = v.Size
	}

	if len(subs) == 0 && len(v.Bounds) == 0 {
		return []pliPlace{place}, true, nil
	}

	return d.pliElements(place, v, subs)
}

// pliDescribed is v, a variable or a member of top, with the bounds and
// strides of the dimensions its table line leaves unknown (?:?) taken from
// top's class A descriptor, at desc: each dimension's bounds after the
// multipliers, and its stride in bytes made from the multipliers by rows
// from top's element size. A member's own dimensions follow, as the table
// has them.
func (d *Debugger) pliDescribed(top, v *dbgtable.PLIVar, desc uint32) (*dbgtable.PLIVar, error) {
	head, err := d.Machine.ReadBytes(desc, 20)
	if err != nil {
		return nil, err
	}

	n := int(head[11]) // DSC$B_DIMCT
	if n > len(v.Bounds) {
		return v, nil
	}

	extents := make([]int, n)
	out := *v
	out.Bounds = append([]dbgtable.Bound(nil), v.Bounds...)
	out.Strides = append([]int(nil), v.Strides...)

	for k := range n {
		m, err := d.long(desc + 20 + 4*uint32(k))
		if err != nil {
			return nil, err
		}

		lo, err := d.long(desc + 20 + 4*uint32(n) + 8*uint32(k))
		if err != nil {
			return nil, err
		}

		hi, err := d.long(desc + 20 + 4*uint32(n) + 8*uint32(k) + 4)
		if err != nil {
			return nil, err
		}

		extents[k] = int(int32(m))
		out.Bounds[k] = dbgtable.Bound{Lower: int(int32(lo)), Upper: int(int32(hi)), Known: true}
	}

	stride := top.Size

	for k := n - 1; k >= 0; k-- {
		if k < len(out.Strides) {
			out.Strides[k] = stride
		}

		stride *= extents[k]
	}

	return &out, nil
}

// splitTopLevel splits a subscript list at its commas outside parentheses.
func splitTopLevel(text string) []string {
	var (
		out   []string
		depth int
		from  int
	)

	for i, c := range text {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, text[from:i])
				from = i + 1
			}
		}
	}

	return append(out, text[from:])
}

// pliStorage is where a variable (or a major structure) is, from its
// place: its address (a register's number if reg), and for a string
// parameter of * length, its length (or a VARYING one's maximum) from the
// frame's copy of its descriptor.
func (d *Debugger) pliStorage(v *dbgtable.PLIVar, s pliScope, based *uint32) (addr uint32, reg bool, length int, err error) {
	if based != nil {
		return *based, false, 0, nil
	}

	if !v.Reachable {
		return 0, false, 0, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Name)
	}

	frameNeeded := func() error {
		if !s.active {
			return vmserrors.New(vmserrors.DBG_NOTACTIVE, s.block.PLIName+`\`+v.Name)
		}

		return nil
	}

	switch v.Place.Kind {
	case dbgtable.Static:
		if sym, ok := s.prog.Lookup(s.mod.Name + `\` + v.Place.Symbol); ok {
			return sym.Value, false, 0, nil
		}

		return 0, false, 0, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Place.Symbol)

	case dbgtable.Frame, dbgtable.DescribedFrame:
		// A DescribedFrame's is its descriptor's: pliReference reads it.
		if err := frameNeeded(); err != nil {
			return 0, false, 0, err
		}

		return s.frame.fp + uint32(int32(v.Place.N)), false, 0, nil

	case dbgtable.ThroughFrame:
		if err := frameNeeded(); err != nil {
			return 0, false, 0, err
		}

		cell := s.frame.fp + uint32(int32(v.Place.N))

		addr, err := d.long(cell)
		if err != nil {
			return 0, false, 0, err
		}

		if strings.HasSuffix(v.Type, "*") {
			n, err := d.long(cell + 4)
			if err != nil {
				return 0, false, 0, err
			}

			length = int(n)
		}

		return addr, false, length, nil

	case dbgtable.Argument:
		if err := frameNeeded(); err != nil {
			return 0, false, 0, err
		}

		addr, err := d.long(s.frame.ap + 4*uint32(v.Place.N))

		return addr, false, 0, err

	case dbgtable.InRegister, dbgtable.ThroughRegister:
		if err := frameNeeded(); err != nil {
			return 0, false, 0, err
		}

		if v.Place.Kind == dbgtable.InRegister {
			return uint32(v.Place.N), true, 0, nil
		}

		view, err := d.registerView()
		if err != nil {
			return 0, false, 0, err
		}

		reg := registers.Reg(v.Place.N)
		addr, err := view.get(reg, registerName(reg))

		return addr, false, 0, err

	case dbgtable.Based:
		ptrs, ok, err := d.pliReference(s.block.PLIName+`\`+v.Place.Symbol, nil)
		if !ok || err != nil || len(ptrs) != 1 {
			if err == nil {
				err = vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Place.Symbol)
			}

			return 0, false, 0, err
		}

		data, err := d.pliBytes(ptrs[0])
		if err != nil {
			return 0, false, 0, err
		}

		return binary.LittleEndian.Uint32(data), false, 0, nil
	}

	return 0, false, 0, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Name)
}

// pliElements is the elements subscripts name: each subscript a value or
// a range, every element of a dimension with no subscripts given at all
// (EXAMINE A); row-major order, the last subscript varying fastest.
func (d *Debugger) pliElements(place pliPlace, v *dbgtable.PLIVar, subs []string) ([]pliPlace, bool, error) {
	if len(subs) != 0 && len(subs) != len(v.Bounds) {
		return nil, true, vmserrors.New(vmserrors.DBG_SYNTAX, place.name+"("+strings.Join(subs, ",")+")")
	}

	lists := make([][]int, len(v.Bounds))

	for i, b := range v.Bounds {
		word := strings.TrimSpace(strconv.Itoa(b.Lower) + ":" + strconv.Itoa(b.Upper))
		if len(subs) > 0 {
			word = strings.TrimSpace(subs[i])
		}

		// A name in a subscript is its value (A(I)), as under EVALUATE.
		d.subscripting = true
		list, err := d.subscriptList(word, i, b)
		d.subscripting = false

		if err != nil {
			return nil, true, err
		}

		lists[i] = list
	}

	bits := strings.HasPrefix(v.Type, "BP")

	var places []pliPlace

	var walk func(dim int, offset int, shown []string)

	walk = func(dim int, offset int, shown []string) {
		if dim == len(lists) {
			p := place
			p.name = place.name + "(" + strings.Join(shown, ",") + ")"

			if bits {
				total := place.bit + offset
				p.addr, p.bit = place.addr+uint32(total/8), total%8
			} else {
				p.addr = place.addr + uint32(offset)
			}

			places = append(places, p)

			return
		}

		for _, n := range lists[dim] {
			walk(dim+1, offset+(n-v.Bounds[dim].Lower)*v.Strides[dim], append(append([]string(nil), shown...), strconv.Itoa(n)))
		}
	}

	walk(0, 0, nil)

	return places, true, nil
}

// pliBytes reads a place's bytes: a string's current value, a bit
// string's bytes from its first, anything else its size.
func (d *Debugger) pliBytes(p pliPlace) ([]byte, error) {
	if p.reg {
		view, err := d.registerView()
		if err != nil {
			return nil, err
		}

		reg := registers.Reg(p.addr)

		value, err := view.get(reg, registerName(reg))
		if err != nil {
			return nil, err
		}

		data := make([]byte, 4)
		binary.LittleEndian.PutUint32(data, value)

		return data, nil
	}

	kind, n := pliKind(p.v.Type)

	switch kind {
	case "CV":
		word, err := d.Machine.ReadBytes(p.addr, 2)
		if err != nil {
			return nil, err
		}

		length := int(binary.LittleEndian.Uint16(word))
		if max := p.maxLength(n); length > max {
			length = max
		}

		return d.Machine.ReadBytes(p.addr+2, uint32(length))
	case "C":
		return d.Machine.ReadBytes(p.addr, uint32(p.maxLength(n)))
	case "B", "BA", "BP":
		return d.Machine.ReadBytes(p.addr, uint32((p.bit+n+7)/8))
	}

	size := p.v.Size
	if size == 0 {
		size = 4
	}

	return d.Machine.ReadBytes(p.addr, uint32(size))
}

// maxLength is a string's length (a VARYING one's maximum): its type's n,
// or for * the length the place found.
func (p pliPlace) maxLength(n int) int {
	if n < 0 {
		return p.length
	}

	return n
}

// pliKind splits a type word into its kind and its number: CV10 is CV and
// 10, C* is C and -1, FB4 is FB and 4, FLD is FL, PIC:999 is PIC and 0.
func pliKind(typ string) (string, int) {
	switch {
	case strings.HasPrefix(typ, "PIC:"):
		return "PIC", 0
	case strings.HasPrefix(typ, "FL"):
		return "FL", 0
	}

	i := 0
	for i < len(typ) && (typ[i] < '0' || typ[i] > '9') && typ[i] != '*' {
		i++
	}

	if i < len(typ) && typ[i] == '*' {
		return typ[:i], -1
	}

	n, _ := strconv.Atoi(strings.SplitN(typ[i:], ",", 2)[0])

	return typ[:i], n
}

// pliDecimal is FIXED DECIMAL(p,q)'s p and q.
func pliDecimal(typ string) (int, int) {
	p, q, _ := strings.Cut(strings.TrimPrefix(typ, "FD"), ",")
	digits, _ := strconv.Atoi(p)
	scale, _ := strconv.Atoi(q)

	return digits, scale
}

// pliFloat is a FLOAT type's format.
func pliFloat(typ string) vaxfloat.Format {
	switch typ {
	case "FLD":
		return vaxfloat.D
	case "FLG":
		return vaxfloat.G
	case "FLH":
		return vaxfloat.H
	}

	return vaxfloat.F
}

// pliText is a value as text, by its PL/I type (E.10's forms).
func (d *Debugger) pliText(p pliPlace, data []byte, radix int) (string, error) {
	kind, n := pliKind(p.v.Type)

	switch kind {
	case "FB":
		// In decimal, FIXED BINARY is signed, as PL/I writes it.
		if radix == 10 && len(data) <= 4 {
			var v uint32
			for i := len(data) - 1; i >= 0; i-- {
				v = v<<8 | uint32(data[i])
			}

			shift := 32 - 8*len(data)

			return strconv.Itoa(int(int32(v<<shift) >> shift)), nil
		}

		text, _ := d.fixedText(dataType{kind: typeInteger, size: uint32(len(data))}, data, radix)

		return text, nil
	case "FD":
		digits, scale := pliDecimal(p.v.Type)

		return withPoint(formatPacked(data, uint32(digits)), scale), nil
	case "FL":
		return formatFloat(pliFloat(p.v.Type), data), nil
	case "C", "CV", "PIC":
		return "'" + printable(data) + "'", nil
	case "B", "BA", "BP":
		var b strings.Builder

		// A bit string's first bit is its first byte's lowest (VAX bit
		// numbering, as EXTZV reads it).
		for i := range n {
			bit := p.bit + i
			if data[bit/8]&(1<<(bit%8)) != 0 {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}

		return "'" + b.String() + "'B", nil
	case "P", "O":
		return fmt.Sprintf("%08X", binary.LittleEndian.Uint32(data)), nil
	}

	return "", vmserrors.New(vmserrors.DBG_OPTNOTALLOW, "EXAMINE of a "+pliTypeName(p.v.Type))
}

// pliTypeName names a type that has no value to show.
func pliTypeName(typ string) string {
	switch kind, _ := pliKind(typ); kind {
	case "L":
		return "LABEL"
	case "E":
		return "ENTRY"
	case "F":
		return "FILE"
	case "A":
		return "AREA"
	}

	return "structure"
}

// withPoint puts a FIXED DECIMAL value's point q digits from its right.
func withPoint(digits string, scale int) string {
	if scale <= 0 {
		return digits
	}

	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}

	for len(digits) <= scale {
		digits = "0" + digits
	}

	return sign + digits[:len(digits)-scale] + "." + digits[len(digits)-scale:]
}

// pliLeaves is each place a structure's members (each one that isn't a
// structure itself, with its path), anything else itself.
func pliLeaves(places []pliPlace) []pliPlace {
	var all []pliPlace

	for _, p := range places {
		if p.v.Type != "S" || p.major == nil {
			all = append(all, p)

			continue
		}

		prefix := p.v.Path
		if prefix == "" {
			prefix = p.v.Name
		}

		// A member's name is the place's, subscripts and all (T(2)), then
		// the rest of its path (.ID).
		for _, m := range p.major.Members {
			if m.Type == "S" || !strings.HasPrefix(m.Path, prefix+".") {
				continue
			}

			leaf := p
			leaf.v, leaf.name, leaf.length = m, p.name+strings.TrimPrefix(m.Path, prefix), m.Size
			total := p.bit + (m.Offset - p.offset)
			leaf.addr, leaf.bit = p.addr+uint32(total/8), total%8

			if len(m.Bounds) > len(p.v.Bounds) {
				// A member's own dimensions: its every element.
				own := *m
				own.Bounds, own.Strides = m.Bounds[len(p.v.Bounds):], m.Strides[len(p.v.Bounds):]

				all = append(all, everyElement(leaf, &own)...)

				continue
			}

			all = append(all, leaf)
		}
	}

	return all
}

// everyElement is every element of a place's own dimensions, v's, in
// row-major order.
func everyElement(place pliPlace, v *dbgtable.PLIVar) []pliPlace {
	lists := make([][]int, len(v.Bounds))

	for i, b := range v.Bounds {
		for n := b.Lower; n <= b.Upper; n++ {
			lists[i] = append(lists[i], n)
		}
	}

	var places []pliPlace

	var walk func(dim, offset int, shown []string)

	walk = func(dim, offset int, shown []string) {
		if dim == len(lists) {
			p := place
			p.name = place.name + "(" + strings.Join(shown, ",") + ")"
			p.addr = place.addr + uint32(offset)
			places = append(places, p)

			return
		}

		for _, n := range lists[dim] {
			walk(dim+1, offset+(n-v.Bounds[dim].Lower)*v.Strides[dim], append(append([]string(nil), shown...), strconv.Itoa(n)))
		}
	}

	walk(0, 0, nil)

	return places
}

// examinePLI shows each place by its PL/I type, a structure member by
// member, or by the type a command's qualifier gives.
func (d *Debugger) examinePLI(r *dcl.Result, places []pliPlace) error {
	radix := d.examineRadix(r)

	t, typed, err := d.commandType(r)
	if err != nil {
		return err
	}

	if !typed {
		places = pliLeaves(places)
	}

	for _, p := range places {
		if typed && !p.reg {
			d.namedPlace = p.name
			err := d.examineTyped(p.addr, t, nil, radix)
			d.namedPlace = ""

			if err != nil {
				return err
			}

			continue
		}

		data, err := d.pliBytes(p)
		if err != nil {
			return err
		}

		text, err := d.pliText(p, data, radix)
		if err != nil {
			return err
		}

		if !p.reg {
			d.examined = examineState{addr: p.addr, size: uint32(max(len(data), 1)), set: true}
			d.Machine.DepositAddr = p.addr + uint32(len(data))
		}

		d.setCurrentValue(data)
		d.Machine.Printf("%s%s\n", tabPad(p.name+":"), text)
	}

	return nil
}

// evaluatePLI is EVALUATE of a PL/I variable: what EXAMINE shows, without
// the name.
func (d *Debugger) evaluatePLI(places []pliPlace, radix int) error {
	for _, p := range pliLeaves(places) {
		data, err := d.pliBytes(p)
		if err != nil {
			return err
		}

		text, err := d.pliText(p, data, radix)
		if err != nil {
			return err
		}

		d.setCurrentValue(data)
		d.Machine.Printf("%s\n", text)
	}

	return nil
}

// depositPLI changes one place, reading the value as its PL/I type, or as
// the type a command's qualifier gives. A whole array or structure, a
// LABEL, ENTRY, FILE, or AREA can't be deposited into (E.10).
func (d *Debugger) depositPLI(places []pliPlace, t dataType, typed bool, value string) error {
	if len(places) != 1 || places[0].v.Type == "S" {
		return vmserrors.New(vmserrors.DBG_OPTNOTALLOW, "DEPOSIT")
	}

	p := places[0]

	if typed {
		data, err := d.depositBytes(p.addr, t, value)
		if err != nil {
			return err
		}

		return d.Machine.WriteBytes(p.addr, data)
	}

	data, at, err := d.pliValue(p, value)
	if err != nil {
		return err
	}

	d.setCurrentValue(data)

	if p.reg {
		if len(data) != 4 {
			return vmserrors.New(vmserrors.DBG_OPTNOTALLOW, "DEPOSIT")
		}

		view, err := d.registerView()
		if err != nil {
			return err
		}

		reg := registers.Reg(p.addr)

		return d.put(view, reg, registerName(reg), binary.LittleEndian.Uint32(data))
	}

	d.examined = examineState{addr: at, size: uint32(max(len(data), 1)), set: true}

	return d.Machine.WriteBytes(at, data)
}

// pliValue is the bytes a value makes for a place, and where they go.
func (d *Debugger) pliValue(p pliPlace, value string) ([]byte, uint32, error) {
	kind, n := pliKind(p.v.Type)

	switch kind {
	case "FB":
		data, err := d.depositBytes(p.addr, dataType{kind: typeInteger, size: uint32(p.v.Size)}, value)

		return data, p.addr, err
	case "FD":
		digits, scale := pliDecimal(p.v.Type)

		v, err := scaledDecimal(value, scale)
		if err != nil {
			return nil, 0, err
		}

		data, err := packDecimal(v, uint32(digits), value)

		return data, p.addr, err
	case "FL":
		data, err := d.parseFloatValue(pliFloat(p.v.Type), value)

		return data, p.addr, err
	case "C":
		return fitText(unquote(value), uint32(p.maxLength(n))), p.addr, nil
	case "CV":
		text := unquote(value)
		if max := p.maxLength(n); len(text) > max {
			text = text[:max]
		}

		data := make([]byte, 2, 2+len(text))
		binary.LittleEndian.PutUint16(data, uint16(len(text)))

		return append(data, text...), p.addr, nil
	case "B", "BA", "BP":
		return d.pliBitsValue(p, n, value)
	case "P", "O":
		data, err := d.depositBytes(p.addr, dataType{kind: typeInteger, size: 4}, value)

		return data, p.addr, err
	}

	return nil, 0, vmserrors.New(vmserrors.DBG_OPTNOTALLOW, "DEPOSIT")
}

// pliBitsValue is a bit string's bytes with a new value ('1010'B, or the
// bits alone) stored at the place's bit, padded with zeros or cut on the
// right (8.4.2).
func (d *Debugger) pliBitsValue(p pliPlace, n int, value string) ([]byte, uint32, error) {
	text := strings.TrimSpace(value)
	text = strings.TrimSuffix(strings.TrimSuffix(text, "B"), "b")
	text = unquote(text)

	data, err := d.Machine.ReadBytes(p.addr, uint32((p.bit+n+7)/8))
	if err != nil {
		return nil, 0, err
	}

	for i := range n {
		bit := p.bit + i
		mask := byte(1 << (bit % 8))

		switch {
		case i < len(text) && text[i] == '1':
			data[bit/8] |= mask
		case i < len(text) && text[i] != '0':
			return nil, 0, vmserrors.New(vmserrors.DBG_SYNTAX, value)
		default:
			data[bit/8] &^= mask
		}
	}

	return data, p.addr, nil
}

// scaledDecimal is a decimal value as an integer of scale digits after the
// point: "12.5" with scale 2 is 1250. Extra digits are cut, as PL/I's
// conversion truncates (12.1).
func scaledDecimal(text string, scale int) (int64, error) {
	text = strings.TrimSpace(text)

	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return 0, vmserrors.New(vmserrors.DBG_SYNTAX, text)
	}

	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)))

	return new(big.Int).Quo(r.Num(), r.Denom()).Int64(), nil
}

// pliName is the evaluator's way to a PL/I variable inside an expression,
// as fortranName is to a FORTRAN one: under EVALUATE (and in a subscript)
// what it holds, otherwise its address.
func (d *Debugger) pliName(name string) (uint32, bool) {
	places, ok, err := d.pliPlaces(name)
	if !ok || err != nil || len(places) != 1 || places[0].v.Type == "S" {
		return 0, false
	}

	p := places[0]
	kind, _ := pliKind(p.v.Type)

	if (d.evaluating || d.subscripting) && (kind == "FB" || kind == "P" || kind == "O") {
		data, err := d.pliBytes(p)
		if err != nil {
			return 0, false
		}

		var value uint32

		for i := len(data) - 1; i >= 0; i-- {
			value = value<<8 | uint32(data[i])
		}

		if len(data) < 4 && data[len(data)-1]&0x80 != 0 {
			value |= ^uint32(0) << (8 * len(data)) // a FIXED BINARY's sign
		}

		return value, true
	}

	if p.reg {
		return 0, false
	}

	return p.addr, true
}

// compilerName is the evaluator's name hook: a PL/I variable, or a FORTRAN
// one.
func (d *Debugger) compilerName(name string) (uint32, bool) {
	if v, ok := d.pliName(name); ok {
		return v, true
	}

	return d.fortranName(name)
}

// showPLISymbols is SHOW SYMBOL's part for PL/I names, under SET LANGUAGE
// PLI: each variable and member of the modules' tables whose name (or,
// with a \ in the pattern, BLOCK\NAME) matches, as "data
// MODULE\BLOCK\NAME", the block named as PL/I names it; /ADDRESS says where
// it is kept and /TYPE its attributes. It returns how many it listed.
func (d *Debugger) showPLISymbols(pattern string, modules []*dbgsym.Module, address, typed bool) int {
	matched := 0
	pattern = strings.ToUpper(pattern)

	for _, m := range modules {
		table := d.pliTable(m)
		if table == nil {
			continue
		}

		names := make([]string, 0, len(table.Routines))
		for name := range table.Routines {
			names = append(names, name)
		}

		slices.Sort(names)

		for _, name := range names {
			b := table.Routines[name]

			var vars []*dbgtable.PLIVar

			for _, v := range b.Order {
				vars = append(vars, v)
				vars = append(vars, v.Members...)
			}

			for _, v := range vars {
				shown := v.Name
				if v.Path != "" {
					shown = v.Path
				}

				target := v.Name
				if strings.Contains(pattern, `\`) {
					target = b.PLIName + `\` + shown
				}

				if !lnm.Match(pattern, target) {
					continue
				}

				matched++

				d.Machine.Printf("data %s\\%s\\%s\n", m.Name, b.PLIName, shown)

				if address {
					d.Machine.Printf("    place: %s\n", pliPlaceText(v))
				}

				if typed {
					d.Machine.Printf("    type: %s\n", pliTypeText(v))
				}
			}
		}
	}

	return matched
}

// pliPlaceText says where a variable is kept, for SHOW SYMBOL.
func pliPlaceText(v *dbgtable.PLIVar) string {
	if v.Path != "" {
		return fmt.Sprintf("offset %d bits in its structure", v.Offset)
	}

	if !v.Reachable {
		return "not known to the debugger"
	}

	p := v.Place

	switch p.Kind {
	case dbgtable.Static:
		return "static, at " + p.Symbol
	case dbgtable.Frame:
		return fmt.Sprintf("in the frame, at %d(FP)", p.N)
	case dbgtable.ThroughFrame:
		return fmt.Sprintf("at the address at %d(FP)", p.N)
	case dbgtable.Argument:
		return fmt.Sprintf("at the address in argument %d", p.N)
	case dbgtable.InRegister:
		return fmt.Sprintf("in R%d", p.N)
	case dbgtable.ThroughRegister:
		return fmt.Sprintf("at the address in R%d", p.N)
	case dbgtable.Based:
		return "based, at the address in " + p.Symbol
	case dbgtable.DescribedFrame:
		return fmt.Sprintf("described by the class A descriptor at %d(FP)", p.N)
	}

	return p.String()
}

// pliTypeText is a variable's attributes as PL/I writes them, for SHOW
// SYMBOL/TYPE.
func pliTypeText(v *dbgtable.PLIVar) string {
	kind, n := pliKind(v.Type)
	text := ""

	switch kind {
	case "FB":
		text = fmt.Sprintf("FIXED BINARY (%d bytes)", n)
	case "FD":
		p, q := pliDecimal(v.Type)
		text = fmt.Sprintf("FIXED DECIMAL(%d,%d)", p, q)
	case "FL":
		text = "FLOAT (" + strings.TrimPrefix(v.Type, "FL") + "_floating)"
	case "C", "CV":
		length := strconv.Itoa(n)
		if n < 0 {
			length = "*"
		}

		text = "CHARACTER(" + length + ")"
		if kind == "CV" {
			text += " VARYING"
		}
	case "B", "BA", "BP":
		text = fmt.Sprintf("BIT(%d)", n)
		if kind == "BA" {
			text += " ALIGNED"
		}
	case "PIC":
		text = "PICTURE '" + strings.TrimPrefix(v.Type, "PIC:") + "'"
	case "P":
		text = "POINTER"
	case "O":
		text = "OFFSET"
	case "A":
		text = fmt.Sprintf("AREA(%d)", n)
	case "L":
		text = "LABEL"
	case "E":
		text = "ENTRY"
	case "F":
		text = "FILE"
	case "S":
		text = "structure"
	default:
		text = v.Type
	}

	if len(v.Bounds) > 0 {
		text = "DIMENSION(" + dbgtable.BoundsText(v.Bounds) + ") " + text
	}

	return text
}
