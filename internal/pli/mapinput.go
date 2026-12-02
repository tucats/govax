package pli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/pli/listing"
	"github.com/tucats/govax/internal/pli/sema"
)

// The listing's storage map and cross reference (docs/planning/PHASE-132 -
// PLI compiler usability.md, A.3), made from semantic analysis's blocks:
// each name's storage class, size, line, and attributes, and the
// references sema recorded as it resolved them (sema.Symbol.Mentions).
// The MACRO file's own map, which gives each name's place in the frame or
// a psect, is the code generator's (codegen's writeMap).

// blockTitle names a block in the map and the cross reference, as VAX-11
// PL/I's traceback names it: a procedure by its name, a begin block (an
// ON-unit's too) as BEGIN%n, n the line its BEGIN is on.
func blockTitle(b *sema.Block) string {
	line := blockLine(b)

	switch {
	case b.Kind == sema.FileBlock:
		return "Declarations outside every procedure"
	case b.Kind == sema.BeginBlock && b.OnUnit:
		return fmt.Sprintf("ON-unit BEGIN%%%d, on line %d", line, line)
	case b.Kind == sema.BeginBlock:
		return fmt.Sprintf("Begin block BEGIN%%%d, on line %d", line, line)
	case b.Parent != nil && b.Parent.Kind != sema.FileBlock:
		return fmt.Sprintf("Internal procedure %s, on line %d", b.Name, line)
	}

	return fmt.Sprintf("Procedure %s, on line %d", b.Name, line)
}

// blockLine is the line a block's PROCEDURE or BEGIN statement is on.
func blockLine(b *sema.Block) int {
	if b.Pos.Line == nil {
		return 0
	}

	return b.Pos.Line.Listing
}

// blockName is a block's name in the Procedure Definition Map.
func blockName(b *sema.Block) string {
	if b.Kind == sema.BeginBlock {
		return fmt.Sprintf("BEGIN%%%d", blockLine(b))
	}

	return b.Name
}

// eachBlock calls visit for the file block, if it declares anything of
// its own, then each procedure and the blocks in it, in the order written,
// with each one's depth (0 for an external procedure).
func eachBlock(prog *sema.Program, visit func(b *sema.Block, depth int)) {
	if prog == nil {
		return
	}

	if len(mapRows(prog.File)) > 0 {
		visit(prog.File, 0)
	}

	var walk func(b *sema.Block, depth int)

	walk = func(b *sema.Block, depth int) {
		visit(b, depth)

		for _, inner := range b.Blocks {
			walk(inner, depth+1)
		}
	}

	for _, p := range prog.Procedures {
		walk(p, 0)
	}
}

// storageMaps are the blocks' maps and the Procedure Definition Map.
func storageMaps(prog *sema.Program) ([]listing.Map, []listing.Definition) {
	var (
		maps []listing.Map
		defs []listing.Definition
	)

	eachBlock(prog, func(b *sema.Block, depth int) {
		maps = append(maps, listing.Map{Title: blockTitle(b), Rows: mapRows(b)})

		if b.Kind != sema.FileBlock {
			defs = append(defs, listing.Definition{Line: blockLine(b), Name: blockName(b), Depth: depth})
		}
	})

	return maps, defs
}

// mapped reports whether a name is in the map: a variable, a file, or an
// entry constant, not a label or a built-in, and not a structure's member,
// which its structure lists.
func mapped(sym *sema.Symbol) bool {
	switch {
	case sym.Class == sema.Label, sym.Class == sema.Builtin:
		return false
	case sym.Member != nil && sym.Member.Parent != nil:
		return false
	}

	return true
}

// mapRows are a block's names in the map, each structure's members after
// it.
func mapRows(b *sema.Block) []listing.MapRow {
	var rows []listing.MapRow

	var member func(sym *sema.Symbol, depth int)

	member = func(sym *sema.Symbol, depth int) {
		rows = append(rows, mapRow(sym, depth))

		if sym.Member != nil {
			for _, m := range sym.Member.Members {
				member(m, depth+1)
			}
		}
	}

	for _, sym := range b.Symbols {
		if !mapped(sym) {
			continue
		}

		// The file block holds every external procedure's entry constant
		// and the files used without a declaration, which aren't
		// declarations outside the procedures.
		if b.Kind == sema.FileBlock && (sym.Proc != nil || sym.Contextual) {
			continue
		}

		member(sym, 0)
	}

	return rows
}

// mapRow is one name's row.
func mapRow(sym *sema.Symbol, depth int) listing.MapRow {
	row := listing.MapRow{Name: sym.Name, Depth: depth, Storage: storageClass(sym), Size: size(sym)}

	if sym.Pos.Line != nil {
		row.Line = sym.Pos.Line.Listing
	}

	row.Attributes = attributes(sym)

	return row
}

// storageNames are the storage classes as the map shows them.
var storageNames = map[sema.Storage]string{
	sema.AutomaticStorage:  "automatic",
	sema.StaticStorage:     "static",
	sema.BasedStorage:      "based",
	sema.ControlledStorage: "controlled",
	sema.DefinedStorage:    "defined",
	sema.ParameterStorage:  "parameter",
	sema.ConstantStorage:   "constant",
}

// storageClass is a name's storage class: a member's is its structure's,
// shown on the structure's row alone.
func storageClass(sym *sema.Symbol) string {
	switch {
	case sym.Member != nil && sym.Member.Parent != nil:
		return ""
	case sym.Parameter:
		return "parameter"
	case sym.Class == sema.Entry, sym.Class == sema.File:
		return "constant"
	case sym.Attributes != nil && sym.Attributes.Storage != sema.NoStorage:
		return storageNames[sym.Attributes.Storage]
	case sym.External:
		return "static"
	}

	return "automatic"
}

// size is a variable's size in bytes ("4 by"), an unaligned bit string's
// in bits ("3 bi"), or "" when it is known only when the program runs, or
// the name has no storage of its own.
func size(sym *sema.Symbol) string {
	if sym.Class != sema.Variable || sym.Type.Kind == sema.Invalid || sym.Parameter {
		return ""
	}

	if a := sym.Attributes; a != nil && (a.StarExtent || a.RunTimeExtent || a.RunTimeBounds) {
		return ""
	}

	if sym.Array != nil && sym.Array.Star {
		return ""
	}

	// A structure with a sized member in it (sema's sized.go).
	if m := sym.Member; m != nil && m.Sized && sym.IsStructure() {
		return ""
	}

	if m := sym.Member; m != nil && m.Parent != nil {
		count := int64(1)
		if sym.Array != nil && m.Own > 0 {
			for _, b := range sym.Array.Bounds[len(sym.Array.Bounds)-m.Own:] {
				count *= b.Upper - b.Lower + 1
			}
		}

		if m.Unaligned && sym.Type.Kind == sema.Bit {
			return fmt.Sprintf("%d bi", m.Bits*count)
		}

		return fmt.Sprintf("%d by", (m.Bits+7)/8*count)
	}

	return fmt.Sprintf("%d by", sym.Size())
}

// attributes are a name's other attributes, in lower case, as Figure A-2
// writes them: a member's offset first, then its dimensions, its type, and
// what else it is.
func attributes(sym *sema.Symbol) string {
	var parts []string

	if m := sym.Member; m != nil && m.Parent != nil {
		// A name after a member whose size is found when its block
		// starts is counted from that member's end, where it is.
		offset, after := m.Offset, ""
		if m.After != nil {
			offset -= m.After.Member.Offset
			after = " after " + m.After.Name
		}

		if offset%8 == 0 {
			parts = append(parts, fmt.Sprintf("offset %d by%s", offset/8, after))
		} else {
			parts = append(parts, fmt.Sprintf("offset %d bi%s", offset, after))
		}
	}

	if sym.Array != nil {
		parts = append(parts, "dimension("+bounds(sym)+")")
	}

	switch sym.Class {
	case sema.Entry:
		parts = append(parts, "entry")
	case sema.File:
		parts = append(parts, "file")
	default:
		parts = append(parts, typeText(sym))
	}

	if sym.External {
		parts = append(parts, "external")
	}

	if sym.Initial != nil {
		parts = append(parts, "initial")
	}

	if sym.Implicit {
		parts = append(parts, "implicit")
	}

	return strings.Join(parts, ", ")
}

// typeText is a variable's type in lower case: a structure as such.
func typeText(sym *sema.Symbol) string {
	switch {
	case sym.Type.Kind == sema.Structure && sym.Member != nil && sym.Member.Union:
		return "union"
	case sym.Type.Kind == sema.Structure:
		return "structure"
	case sym.Type.Kind == sema.Invalid:
		return "(in error)"
	}

	text := strings.ToLower(sym.Type.String())

	if sym.Member != nil && sym.Member.Unaligned && sym.Type.Kind == sema.Bit {
		text += " unaligned"
	}

	return text
}

// bounds are an array's bounds, lower:upper or *, separated by commas.
func bounds(sym *sema.Symbol) string {
	if sym.Array.Star {
		return "*"
	}

	parts := make([]string, len(sym.Array.Bounds))

	for i, b := range sym.Array.Bounds {
		switch {
		case b.Star:
			parts[i] = "*"
		case b.LowerExpr != nil || b.UpperExpr != nil:
			parts[i] = "variable"
		default:
			parts[i] = fmt.Sprintf("%d:%d", b.Lower, b.Upper)
		}
	}

	return strings.Join(parts, ",")
}

// crossRefs are the blocks' cross references: each block's names, its
// labels too, by name, a structure's members after it, with each line they
// are mentioned on.
func crossRefs(prog *sema.Program) []listing.CrossRef {
	var refs []listing.CrossRef

	eachBlock(prog, func(b *sema.Block, _ int) {
		x := listing.CrossRef{Title: blockTitle(b)}

		var add func(sym *sema.Symbol)

		add = func(sym *sema.Symbol) {
			x.Rows = append(x.Rows, crossRow(sym))

			if sym.Member != nil {
				for _, m := range sym.Member.Members {
					add(m)
				}
			}
		}

		syms := make([]*sema.Symbol, 0, len(b.Symbols))

		for _, sym := range b.Symbols {
			if sym.Class == sema.Builtin || (sym.Member != nil && sym.Member.Parent != nil) {
				continue
			}

			if b.Kind == sema.FileBlock && (sym.Proc != nil || sym.Contextual) && len(sym.Mentions) == 0 {
				continue
			}

			syms = append(syms, sym)
		}

		sort.SliceStable(syms, func(i, j int) bool { return syms[i].Name < syms[j].Name })

		for _, sym := range syms {
			add(sym)
		}

		if len(x.Rows) > 0 {
			refs = append(refs, x)
		}
	})

	return refs
}

// whatNames say what each class of name is.
var whatNames = map[sema.Class]string{
	sema.Variable: "variable",
	sema.Label:    "label",
	sema.Entry:    "entry",
	sema.File:     "file",
}

// crossRow is a name's row: its declaration (D), then each mention, A if
// it assigns the name. A name mentioned twice on a line is shown twice.
func crossRow(sym *sema.Symbol) listing.CrossRow {
	row := listing.CrossRow{Name: sym.Name, What: whatNames[sym.Class]}

	if m := sym.Member; m != nil && m.Parent != nil {
		row.What = "member of " + m.Parent.Name
	}

	if !sym.Implicit && !sym.Contextual && sym.Pos.Line != nil {
		row.Refs = append(row.Refs, fmt.Sprintf("%dD", sym.Pos.Line.Listing))
	}

	for _, m := range sym.Mentions {
		ref := fmt.Sprint(m.Pos.Line.Listing)
		if m.Kind == sema.RefAssigned {
			ref += "A"
		}

		row.Refs = append(row.Refs, ref)
	}

	return row
}
