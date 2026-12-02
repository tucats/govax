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
	"github.com/tucats/govax/internal/pli/picture"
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

	// regFP, for a place in a register, is the frame whose registers
	// hold it: an outer block's, or a routine's at an outer call level,
	// has its registers saved by the calls made since.
	regFP uint32

	// bases are the members of a structure whose members' sizes are
	// found at its block's entry that are counted from bases of their
	// own (a table's M line's last field), found when the structure was.
	bases map[*dbgtable.PLIVar]pliPlace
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

	at, err := d.pliStorage(top, scope, based)
	if err != nil {
		return nil, true, err
	}

	// An array whose bounds are known only when the program runs: the
	// table doesn't know its bounds, but its descriptor does.
	if at.described {
		if v, err = d.pliDescribed(top, v, at.desc); err != nil {
			return nil, true, err
		}

		if major != nil {
			if major, err = d.pliDescribed(top, major, at.desc); err != nil {
				return nil, true, err
			}
		}
	}

	place := pliPlace{name: strings.ToUpper(path) + strings.Join(names, "."), v: v}

	if major != nil {
		place.major, place.offset = major, v.Offset
	} else if v.Type == "S" {
		place.major = v
	}

	total := at.bit + place.offset
	place.addr, place.reg, place.regFP, place.length = at.addr+uint32(total/8), at.reg, scope.frame.fp, at.length
	place.bit = total % 8

	if major == nil && v.Size > 0 && place.length == 0 {
		place.length = v.Size
	}

	// A structure whose members' sizes are found at its block's entry:
	// each member that has a base of its own is found from it.
	if place.major != nil && based == nil {
		if place.bases, err = d.pliMemberBases(place.major, scope); err != nil {
			return nil, true, err
		}

		if b, ok := place.bases[v]; ok {
			b.name = place.name
			place = b

			v = b.v
		}
	}

	if len(subs) == 0 && len(v.Bounds) == 0 {
		return []pliPlace{place}, true, nil
	}

	return d.pliElements(place, v, subs)
}

// pliDescribed is v, a variable or a member of top, with the bounds and
// strides of the dimensions its table line leaves unknown (?:?) taken from
// top's class A descriptor, at desc: each dimension's bounds after the
// multipliers, and its stride in bytes made from the multipliers from
// top's element size, by rows, or by columns when the descriptor's
// FL_COLUMN says so (a FORTRAN array given to a * bounds parameter). A
// member's own dimensions follow, as the table has them. Strings whose
// length the table doesn't know (C*) take DSC$W_LENGTH for it.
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
	if stride == 0 {
		stride = int(binary.LittleEndian.Uint16(head[0:])) // DSC$W_LENGTH
		out.Size = stride
	}

	const flColumn = 0x20 // DSC$V_FL_COLUMN in DSC$B_AFLAGS

	order := make([]int, n)
	for k := range n {
		order[k] = n - 1 - k // the last dimension's stride the element's size
	}

	if head[10]&flColumn != 0 {
		for k := range n {
			order[k] = k // the first dimension's
		}
	}

	for _, k := range order {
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

// pliWhere is where pliStorage found a variable (or a major structure).
type pliWhere struct {
	// addr is its address, or a register's number if reg; bit how many
	// bits on from addr it starts (a DEFINED bit string's).
	addr uint32
	bit  int
	reg  bool

	// length is a string of * or computed length's length (a VARYING
	// one's maximum), from the frame's copy of its descriptor or its
	// generation's header.
	length int

	// desc is its class A descriptor's address, when described: an
	// array whose bounds are known only when the program runs.
	desc      uint32
	described bool
}

// pliStorage is where a variable (or a major structure) is, from its
// place.
func (d *Debugger) pliStorage(v *dbgtable.PLIVar, s pliScope, based *uint32) (pliWhere, error) {
	if based != nil {
		return pliWhere{addr: *based}, nil
	}

	if !v.Reachable {
		return pliWhere{}, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Name)
	}

	frameNeeded := func() error {
		if !s.active {
			return vmserrors.New(vmserrors.DBG_NOTACTIVE, s.block.PLIName+`\`+v.Name)
		}

		return nil
	}

	// described is the place of an array whose descriptor is at desc:
	// its elements where its DSC$A_POINTER says.
	described := func(desc uint32) (pliWhere, error) {
		addr, err := d.long(desc + 4)

		return pliWhere{addr: addr, desc: desc, described: true}, err
	}

	switch v.Place.Kind {
	case dbgtable.Static:
		if sym, ok := s.prog.Lookup(s.mod.Name + `\` + v.Place.Symbol); ok {
			return pliWhere{addr: sym.Value}, nil
		}

		return pliWhere{}, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Place.Symbol)

	case dbgtable.Frame:
		if err := frameNeeded(); err != nil {
			return pliWhere{}, err
		}

		return pliWhere{addr: s.frame.fp + uint32(int32(v.Place.N))}, nil

	case dbgtable.DescribedFrame:
		if err := frameNeeded(); err != nil {
			return pliWhere{}, err
		}

		return described(s.frame.fp + uint32(int32(v.Place.N)))

	case dbgtable.DescribedArgument:
		if err := frameNeeded(); err != nil {
			return pliWhere{}, err
		}

		desc, err := d.long(s.frame.ap + 4*uint32(v.Place.N))
		if err != nil {
			return pliWhere{}, err
		}

		return described(desc)

	case dbgtable.ThroughFrame:
		if err := frameNeeded(); err != nil {
			return pliWhere{}, err
		}

		return d.pliThrough(s.frame.fp+uint32(int32(v.Place.N)), v.Type)

	case dbgtable.Argument:
		if err := frameNeeded(); err != nil {
			return pliWhere{}, err
		}

		addr, err := d.long(s.frame.ap + 4*uint32(v.Place.N))

		return pliWhere{addr: addr}, err

	case dbgtable.InRegister, dbgtable.ThroughRegister:
		if err := frameNeeded(); err != nil {
			return pliWhere{}, err
		}

		if v.Place.Kind == dbgtable.InRegister {
			return pliWhere{addr: uint32(v.Place.N), reg: true}, nil
		}

		addr, err := d.pliRegister(s.frame.fp, v.Place.N)

		return pliWhere{addr: addr}, err

	case dbgtable.Based:
		ptrs, ok, err := d.pliReference(s.mod.Name+`\`+s.block.Name+`\`+v.Place.Symbol, nil)
		if !ok || err != nil || len(ptrs) != 1 {
			if err == nil {
				err = vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Place.Symbol)
			}

			return pliWhere{}, err
		}

		data, err := d.pliBytes(ptrs[0])
		if err != nil {
			return pliWhere{}, err
		}

		return pliWhere{addr: binary.LittleEndian.Uint32(data)}, nil

	case dbgtable.Controlled:
		return d.pliControlled(v, s)

	case dbgtable.Defined:
		return d.pliDefined(v, s)
	}

	return pliWhere{}, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Name)
}

// pliThrough is the place at the address in the longword at cell; for a
// string of * or computed length, its length is in the longword after.
func (d *Debugger) pliThrough(cell uint32, typ string) (pliWhere, error) {
	addr, err := d.long(cell)
	if err != nil {
		return pliWhere{}, err
	}

	w := pliWhere{addr: addr}

	if strings.HasSuffix(typ, "*") {
		n, err := d.long(cell + 4)
		if err != nil {
			return pliWhere{}, err
		}

		w.length = int(n)
	}

	return w, nil
}

// pliRegister is register n's value in the frame at fp's routine: the
// CPU's for the routine running now, the value saved by the call it made
// for an outer one (the routine around a nested block, or one at an
// outer call level).
func (d *Debugger) pliRegister(fp uint32, n int) (uint32, error) {
	view, err := d.frameRegisters(fp)
	if err != nil {
		return 0, err
	}

	reg := registers.Reg(n)

	return view.get(reg, registerName(reg))
}

// frameRegisters is the registers of the call level whose frame is at fp,
// or the scope's when no level has it.
func (d *Debugger) frameRegisters(fp uint32) (regView, error) {
	levels := d.callLevels()

	for k, l := range levels {
		if l.FP != fp {
			continue
		}

		regs, err := d.Machine.RegistersAt(levels, k)
		if err != nil {
			return regView{}, err
		}

		return regView{level: k, regs: regs, scope: levelNames(levels)[k]}, nil
	}

	return d.registerView()
}

// pliControlled is a CONTROLLED variable's place: its newest generation's
// (lowerctlarray.go's layout), after the generation's 16-byte header, an
// array of computed bounds its descriptor there; a CHARACTER(N)'s length
// is the header's third longword. With no generation it is NOTALLOC.
func (d *Debugger) pliControlled(v *dbgtable.PLIVar, s pliScope) (pliWhere, error) {
	sym, ok := s.prog.Lookup(s.mod.Name + `\` + v.Place.Symbol)
	if !ok {
		return pliWhere{}, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Place.Symbol)
	}

	header, err := d.long(sym.Value)
	if err != nil {
		return pliWhere{}, err
	}

	if header == 0 {
		return pliWhere{}, vmserrors.New(vmserrors.DBG_NOTALLOC, v.Name)
	}

	const headerBytes, extentAt = 16, 8

	if pliDescribedBounds(v) {
		addr, err := d.long(header + headerBytes + 4)

		return pliWhere{addr: addr, desc: header + headerBytes, described: true}, err
	}

	w := pliWhere{addr: header + headerBytes}

	if strings.HasSuffix(v.Type, "*") {
		n, err := d.long(header + extentAt)
		if err != nil {
			return pliWhere{}, err
		}

		w.length = int(n)
	}

	return w, nil
}

// pliDescribedBounds reports whether a variable's dimensions are ones its
// descriptor has (?:? in the table).
func pliDescribedBounds(v *dbgtable.PLIVar) bool {
	for _, b := range v.Bounds {
		if !b.Known {
			return true
		}
	}

	return false
}

// pliDefined is a DEFINED variable's place (9.7): its base's, found as a
// name in the variable's block, and the bits its POSITION puts it on; an
// array whose bounds are computed has its bounds from the descriptor its
// block made, its elements from the base's start.
func (d *Debugger) pliDefined(v *dbgtable.PLIVar, s pliScope) (pliWhere, error) {
	bases, ok, err := d.pliReference(s.mod.Name+`\`+s.block.Name+`\`+v.Place.Symbol, nil)
	if err == nil && (!ok || len(bases) == 0) {
		err = vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Place.Symbol)
	}

	if err != nil {
		return pliWhere{}, err
	}

	base := bases[0]
	if base.reg {
		return pliWhere{}, vmserrors.New(vmserrors.DBG_NOSYMBOL, v.Name)
	}

	total := base.bit + v.Place.N
	w := pliWhere{addr: base.addr + uint32(total/8), bit: total % 8, length: base.length}

	if v.Place.HasDesc {
		if !s.active {
			return pliWhere{}, vmserrors.New(vmserrors.DBG_NOTACTIVE, s.block.PLIName+`\`+v.Name)
		}

		w.desc, w.described = s.frame.fp+uint32(int32(v.Place.Desc)), true
	}

	return w, nil
}

// pliMemberBases are the places of a structure's members that are counted
// from bases of their own (a structure whose members' sizes are found at
// its block's entry), by member: nil when it has none.
func (d *Debugger) pliMemberBases(major *dbgtable.PLIVar, s pliScope) (map[*dbgtable.PLIVar]pliPlace, error) {
	var bases map[*dbgtable.PLIVar]pliPlace

	for _, member := range major.Members {
		if !member.HasBase {
			continue
		}

		m := member

		if !s.active {
			return nil, vmserrors.New(vmserrors.DBG_NOTACTIVE, s.block.PLIName+`\`+major.Name)
		}

		var (
			at  pliWhere
			err error
		)

		switch m.Base.Kind {
		case dbgtable.DescribedFrame:
			desc := s.frame.fp + uint32(int32(m.Base.N))

			if at.addr, err = d.long(desc + 4); err == nil {
				m, err = d.pliDescribed(m, m, desc)
			}
		case dbgtable.ThroughFrame:
			at, err = d.pliThrough(s.frame.fp+uint32(int32(m.Base.N)), m.Type)
		case dbgtable.ThroughRegister:
			at.addr, err = d.pliRegister(s.frame.fp, m.Base.N)
		default:
			err = vmserrors.New(vmserrors.DBG_NOSYMBOL, m.Path)
		}

		if err != nil {
			return nil, err
		}

		if bases == nil {
			bases = map[*dbgtable.PLIVar]pliPlace{}
		}

		p := pliPlace{v: m, addr: at.addr + uint32(m.Offset/8), bit: m.Offset % 8, length: at.length}
		if p.length == 0 {
			p.length = m.Size
		}

		bases[member] = p
	}

	return bases, nil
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
		view, err := d.frameRegisters(p.regFP)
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
	case strings.HasPrefix(typ, "X"):
		return "X", 0 // COMPLEX: its part's type follows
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
	case "X":
		return d.pliComplexText(p, data, radix)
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

			if b, ok := p.bases[m]; ok {
				// Counted from a base of its own: its storage, its
				// bounds from its descriptor.
				name := leaf.name
				leaf = b
				leaf.name, m = name, b.v

				if len(m.Bounds) > 0 {
					all = append(all, everyElement(leaf, m)...)

					continue
				}
			}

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

		view, err := d.frameRegisters(p.regFP)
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
	case "PIC":
		data, err := pliPictureValue(p.v.Type, value)

		return data, p.addr, err
	case "X":
		return d.pliComplexValue(p, value)
	}

	return nil, 0, vmserrors.New(vmserrors.DBG_OPTNOTALLOW, "DEPOSIT")
}

// COMPLEX values (IBM's, a govax extension: docs/planning/PHASE-136 - PLI
// COMPLEX.md, A.11's decision 7). A complex variable's type word is X and
// its part's (XFLG, XFD7,2, XFB2), its storage the two parts side by side,
// the real part first. EXAMINE shows PL/I's form of a complex value, the
// real part as the part's type shows it, then the imaginary part always
// signed, then I: 1.500000000000000+2.000000000000000I. DEPOSIT reads
// that form, an imaginary part alone (2I), or a real part alone (1.5).

// pliPart is the place of a complex value's part: the same variable read
// as its part's type, at the real part's address or the imaginary part's.
func pliPart(p pliPlace, imag bool) pliPlace {
	part := *p.v
	part.Type = strings.TrimPrefix(p.v.Type, "X")
	part.Size = p.v.Size / 2

	q := p
	q.v = &part

	if imag {
		q.addr += uint32(part.Size)
	}

	return q
}

// pliComplexText is a complex value as text.
func (d *Debugger) pliComplexText(p pliPlace, data []byte, radix int) (string, error) {
	half := len(data) / 2

	re, err := d.pliText(pliPart(p, false), data[:half], radix)
	if err != nil {
		return "", err
	}

	im, err := d.pliText(pliPart(p, true), data[half:], radix)
	if err != nil {
		return "", err
	}

	if !strings.HasPrefix(im, "-") {
		im = "+" + im
	}

	return re + im + "I", nil
}

// pliComplexValue is the bytes a complex value makes: each part's, the real
// then the imaginary, read by the part's type.
func (d *Debugger) pliComplexValue(p pliPlace, value string) ([]byte, uint32, error) {
	reText, imText := splitComplex(value)

	var data []byte

	for i, text := range []string{reText, imText} {
		if text == "" {
			text = "0"
		}

		b, _, err := d.pliValue(pliPart(p, i == 1), text)
		if err != nil {
			return nil, 0, err
		}

		data = append(data, b...)
	}

	return data, p.addr, nil
}

// splitComplex splits a value written as a complex one into its real and
// imaginary parts' texts, the compiler's rule (sema's SplitComplex): the
// part after the central sign, a + or - neither first nor just after an
// E, and before a final I is the imaginary part; a value with no I is all
// real part.
func splitComplex(text string) (re, im string) {
	s := strings.TrimSpace(text)
	if s == "" || (s[len(s)-1] != 'I' && s[len(s)-1] != 'i') {
		return s, ""
	}

	s = s[:len(s)-1]

	for i := 1; i < len(s); i++ {
		if (s[i] == '+' || s[i] == '-') && s[i-1] != 'E' && s[i-1] != 'e' {
			return s[:i], s[i:]
		}
	}

	return "", s
}

// pliPictureValue is a PICTURE variable's characters for a value: the
// value read as the FIXED DECIMAL(p,q) the picture holds (its extra
// digits cut, as PL/I's conversion does) and edited by the picture, as
// an assignment to it edits (8.2.4); a value the picture can't show
// (too many digits, or a sign it has no place for) is IVALOUTBNDS. A
// value in quotation marks is the characters themselves, as EXAMINE
// shows them, when the picture could have made them.
func pliPictureValue(typ, value string) ([]byte, error) {
	pic, perr := picture.Parse(strings.TrimPrefix(typ, "PIC:"))
	if perr != nil {
		return nil, vmserrors.New(vmserrors.DBG_OPTNOTALLOW, "DEPOSIT")
	}

	if text := strings.TrimSpace(value); strings.HasPrefix(text, "'") {
		chars := unquote(text)
		if _, ok := pic.Extract(chars); !ok {
			return nil, vmserrors.New(vmserrors.DBG_IVALOUTBNDS, value)
		}

		return []byte(chars), nil
	}

	v, err := scaledDecimal(value, pic.Scale)
	if err != nil {
		return nil, err
	}

	text, err := pic.Edit(big.NewInt(v))
	if err != nil {
		return nil, vmserrors.New(vmserrors.DBG_IVALOUTBNDS, value)
	}

	return []byte(text), nil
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

				// The file's declarations are the module's: MODULE\NAME.
				block := b.PLIName + `\`
				if b.IsFile() {
					block = ""
				}

				target := v.Name
				if strings.Contains(pattern, `\`) {
					target = block + shown
				}

				if !lnm.Match(pattern, target) {
					continue
				}

				matched++

				d.Machine.Printf("data %s\\%s%s\n", m.Name, block, shown)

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
	case dbgtable.DescribedArgument:
		return fmt.Sprintf("described by the class A descriptor at the address in argument %d", p.N)
	case dbgtable.Controlled:
		return "controlled, its newest generation at the address in " + p.Symbol
	case dbgtable.Defined:
		text := "defined on " + p.Symbol
		if p.N != 0 {
			text += fmt.Sprintf(", %d bits on", p.N)
		}

		return text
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
