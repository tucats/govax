package sema

import (
	"slices"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/picture"
	"github.com/tucats/govax/internal/pli/source"
)

// Structures (PHASE-121's A.7; the 1983 manual's 10.2).
//
// A DECLARE statement's level numbers make a tree: level 1 is a major
// structure, and each later name with a higher level is a member of the
// nearest name before it with a lower one (declareStmt). Levels needn't be
// consecutive: DECLARE 1 S, 5 A, 9 B, 5 C; makes A and C members of S, and B
// a member of A. A name with members is a structure (major or minor); one
// without is a base member, the only kind that has a data type.
//
// Each name of the tree is a Symbol, with a Member saying where it stands.
// The major structure is a name of its block like any variable; its members
// are kept apart (Block.members), since member names need not be unique
// (10.2.3): a reference finds one by its qualified name, S.A.B, or by as
// much of it as makes it unique (Block.Resolve).
//
// LIKE (10.2.2.1) copies a structure's members under another name, once
// every block's declarations are read (expandLikes); then each structure is
// completed member by member (settleStructure), and laid out
// (layoutStructure): every member packed against the one before it, an
// unaligned bit string at the next bit, a union's members all at its start
// (A.8, "The review", question 7). A member's place is counted in bits from
// the start of its major structure (or of the major structure's element,
// for an array of structures); a member inherits the dimensions of the
// structures around it (10.2.4), so its Array has their dimensions first,
// with the strides of those structures' elements, then its own.

// Limits of a structure (10.2.1).
const (
	maxDepth = 15
	maxLevel = 32767
)

// Member is where a name of a structure stands in it: its major structure,
// the structure it is a member of, its own members, and, once laid out, its
// place and size.
type Member struct {
	// Major is the major structure (the symbol itself for the major);
	// Parent the structure the name is a member of, nil for the major.
	Major, Parent *Symbol

	// Members are a structure's members in the order declared, nil for a
	// base member.
	Members []*Symbol

	// Level is the level number written (or given by LIKE), Depth the
	// logical level: 1 for the major structure, one more for each
	// structure around a member.
	Level, Depth int

	// Own is how many of the dimensions in the symbol's Array are its own:
	// the last Own of them. The others are inherited (10.2.4).
	Own int

	// Offset is where one element of the name starts, in bits, from the
	// start of its major structure's element; Bits how many bits one
	// element of it takes (its own dimensions not counted).
	Offset, Bits int64

	// Unaligned is set on an unaligned bit string, and on a structure of
	// nothing else, which starts at the next bit rather than the next byte
	// (8.4.3).
	Unaligned bool

	// Union is set on a structure declared UNION: each of its members
	// starts where it starts (10.2.2.3).
	Union bool

	// Sized is set on a member whose size is found when its block starts
	// (a CHARACTER(n) or AREA(n), n an expression or *, or an array whose
	// bounds are), on each structure around one, the major's too
	// (sized.go). After is the last such member, a base member, before
	// this name, nil if none: the name's place is its Offset past the end
	// of After's storage, or past its major structure's start.
	Sized bool
	After *Symbol
}

// IsStructure reports whether a symbol is a major or minor structure: a
// name of a structure that has members.
func (s *Symbol) IsStructure() bool {
	return s.Member != nil && len(s.Member.Members) > 0
}

// Path is a structure member's qualified name, its major structure's name
// first: ["STATE", "CAPITAL", "NAME"]. Any other symbol's is its name.
func (s *Symbol) Path() []string {
	if s.Member == nil || s.Member.Parent == nil {
		return []string{s.Name}
	}

	return append(s.Member.Parent.Path(), s.Name)
}

// QualifiedName is a symbol's name as messages and dumps show it: a
// member's whole qualified name, STATE.CAPITAL.NAME.
func (s *Symbol) QualifiedName() string {
	return strings.Join(s.Path(), ".")
}

// declareStmt reads a DECLARE statement's items into the block being read,
// a name at a time once its factored lists are expanded, building the tree
// of each structure from the level numbers (10.2.1). open is the structure
// being declared: its major structure and each name down to the last one
// declared. A name without a level, or with level 1, ends it.
func (a *analyzer) declareStmt(s *ast.Declare) {
	var open []*Symbol

	for _, item := range s.Items {
		for _, d := range expand(item, declared{}) {
			open = a.declOne(d, open)
		}
	}
}

// declOne declares one name of a DECLARE statement, and returns the
// structure being declared after it. A major structure whose name couldn't
// be declared (a clash, already reported) leaves open empty but not nil, so
// its members are passed over without a NOLEVELONE each.
func (a *analyzer) declOne(d declared, open []*Symbol) []*Symbol {
	switch {
	case d.level == 0:
		a.declName(d)

		return nil
	case d.level == 1:
		sym := a.declName(d)
		if sym == nil {
			return []*Symbol{}
		}

		sym.Member = &Member{Major: sym, Level: 1, Depth: 1}

		return []*Symbol{sym}
	case d.level > maxLevel:
		a.report("LEVELBIG", d.name.Pos, d.level, d.name.Name)

		return open
	}

	for len(open) > 0 && open[len(open)-1].Member.Level >= d.level {
		open = open[:len(open)-1]
	}

	if len(open) == 0 {
		if open == nil {
			a.report("NOLEVELONE", d.name.Pos, d.name.Name, d.level)
		}

		return open
	}

	parent := open[len(open)-1]
	sym := a.member(d.name.Name, d.name.Pos, parent, d.level)
	set := a.mergeAttributes(sym.QualifiedName(), d.name.Pos, d.level, d.dims, d.attrs)
	sym.Attributes, sym.Declared = set, set

	return append(open, sym)
}

// member makes a member of a structure, named name, under parent, and
// enters it among its block's members. Two members of one structure of the
// same name could never be told apart: DUPMEMBER (govax's rule; the
// manual allows a name twice in a structure only at different places).
func (a *analyzer) member(name string, pos source.Pos, parent *Symbol, level int) *Symbol {
	sym := &Symbol{Name: name, Class: Variable, Pos: pos, Block: parent.Block}
	sym.Member = &Member{Major: parent.Member.Major, Parent: parent, Level: level, Depth: parent.Member.Depth + 1}

	for _, other := range parent.Member.Members {
		if other.Name == name {
			a.report("DUPMEMBER", pos, name, parent.QualifiedName(), other.Pos.Line.Number)

			sym.broken = true

			break
		}
	}

	parent.Member.Members = append(parent.Member.Members, sym)
	parent.Block.members[name] = append(parent.Block.members[name], sym)

	return sym
}

// likeState is how far a structure name's LIKE attribute has been
// expanded.
type likeState int

// The states.
const (
	likeNone likeState = iota
	likeExpanding
	likeDone
)

// expandLikes expands the LIKE attributes of every structure in a block and
// the blocks in it, each block's after its own declarations and its outer
// blocks' are read, so LIKE may name a structure declared later.
func (a *analyzer) expandLikes(b *Block) {
	for _, sym := range b.Symbols {
		if sym.Member != nil {
			a.likesIn(sym)
		}
	}

	for _, inner := range b.Blocks {
		a.expandLikes(inner)
	}
}

// likesIn expands the LIKE attributes of a structure's names.
func (a *analyzer) likesIn(node *Symbol) {
	if node.Declared != nil && node.Declared.Like != nil && a.likes[node] == likeNone {
		a.expandLike(node)
	}

	for _, m := range node.Member.Members {
		a.likesIn(m)
	}
}

// expandLike copies the members of the structure node's LIKE names into
// node (10.2.2.1): its logical structure and its members' declarations,
// with their dimensions, but not the named structure's own storage class
// or dimensions. A structure that itself has LIKE is expanded first. The
// rules the manual leaves open are govax's (A.7, unconfirmed): node may
// have no members of its own, and no LIKE may lead back to itself.
func (a *analyzer) expandLike(node *Symbol) {
	a.likes[node] = likeExpanding
	defer func() { a.likes[node] = likeDone }()

	like := node.Declared.Like
	target := a.likeTarget(node, like)

	switch {
	case target == nil:
		node.broken = true

		return
	case a.likes[target] == likeExpanding || isAncestor(target, node):
		a.report("LIKECYCLE", like.Position(), node.QualifiedName(), target.QualifiedName(), node.QualifiedName())

		node.broken = true

		return
	}

	if target.Declared != nil && target.Declared.Like != nil && a.likes[target] == likeNone {
		a.expandLike(target)
	}

	switch {
	case len(node.Member.Members) > 0:
		a.report("LIKEMEMBERS", like.Position(), node.QualifiedName(), target.QualifiedName())

		node.broken = true

		return
	case !target.IsStructure():
		node.broken = true // its LIKE was reported

		return
	case hasRefer(target):
		a.report("LIKEREFER", like.Position(), node.QualifiedName(), target.QualifiedName())

		node.broken = true

		return
	}

	a.copyMembers(node, target)
}

// likeTarget is the structure a LIKE attribute names, found from the
// node's block outward as any reference is (10.2.2.1: "a major or minor
// structure that is known in the current block"); nil if it was reported.
func (a *analyzer) likeTarget(node *Symbol, like ast.Expr) *Symbol {
	parts, ok := flatten(like)

	for _, p := range parts {
		if len(p.args) > 0 {
			ok = false
		}
	}

	if !ok {
		a.report("LIKEREF", like.Position(), node.QualifiedName())

		return nil
	}

	path := partNames(parts)

	target, ambiguous := node.Block.Resolve(path)

	switch {
	case ambiguous != nil:
		a.report("AMBIGUOUS", like.Position(), strings.Join(path, "."),
			ambiguous[0].QualifiedName(), ambiguous[1].QualifiedName())

		return nil
	case target == nil:
		a.report("LIKEUNDECL", like.Position(), strings.Join(path, "."), node.QualifiedName())

		return nil
	case target.Member == nil || (!target.IsStructure() && target.Declared.Like == nil):
		a.report("LIKENOTSTRUCT", like.Position(), strings.Join(path, "."), node.QualifiedName(), target.describe())

		return nil
	}

	return target
}

// isAncestor reports whether s is node or a structure around it.
func isAncestor(s, node *Symbol) bool {
	for n := node; n != nil; n = n.Member.Parent {
		if n == s {
			return true
		}
	}

	return false
}

// hasRefer reports whether a structure has a member whose extent or bounds
// use REFER (10.2.2.2: such a structure "may not be the target of a LIKE
// reference").
func hasRefer(node *Symbol) bool {
	found := false

	for _, m := range node.Member.Members {
		if m.Declared != nil {
			for _, e := range []ast.Expr{m.Declared.Extent} {
				walkExpr(e, func(x ast.Expr) {
					if _, ok := x.(*ast.Refer); ok {
						found = true
					}
				})
			}

			for _, b := range m.Declared.Dims {
				for _, e := range []ast.Expr{b.Lower, b.Upper} {
					walkExpr(e, func(x ast.Expr) {
						if _, ok := x.(*ast.Refer); ok {
							found = true
						}
					})
				}
			}
		}

		found = found || hasRefer(m)
	}

	return found
}

// copyMembers gives into a copy of each of from's members, and of theirs:
// the same names and declarations, at levels relative to into's.
func (a *analyzer) copyMembers(into, from *Symbol) {
	for _, m := range from.Member.Members {
		level := into.Member.Level + m.Member.Level - from.Member.Level
		c := a.member(m.Name, m.Pos, into, level)
		a.likes[c] = likeDone

		if m.Declared != nil {
			d := *m.Declared
			c.Declared, c.Attributes = &d, &d
		}

		a.copyMembers(c, m)
	}
}

// structureWords are the attributes a structure's name may have (10.2.1):
// a major structure its storage class and scope, any structure the member
// attributes LIKE and UNION (10.2.2). Its dimensions aren't words.
var structureWords = map[string]bool{
	"AUTOMATIC": true, "STATIC": true, "BASED": true, "CONTROLLED": true, "DEFINED": true,
	"INTERNAL": true, "EXTERNAL": true, "LIKE": true, "UNION": true,

	// IBM's UNALIGNED on a structure, inherited by its members, is a
	// govax extension: VAX-11 PL/I's members are unaligned already.
	"UNALIGNED": true,
}

// majorOnly are those of structureWords only a major structure may have.
var majorOnly = map[string]bool{
	"AUTOMATIC": true, "STATIC": true, "BASED": true, "CONTROLLED": true, "DEFINED": true,
	"INTERNAL": true, "EXTERNAL": true,
}

// memberBarred are the attributes a member can't have (10.2.1's list; and
// INTERNAL, govax's, since a member's scope is its major structure's).
var memberBarred = map[string]bool{
	"AUTOMATIC": true, "BASED": true, "CONTROLLED": true, "DEFINED": true, "EXTERNAL": true,
	"GLOBALDEF": true, "GLOBALREF": true, "READONLY": true, "STATIC": true, "VALUE": true,
	"INTERNAL": true,
}

// structureRules checks a structure name's words against 10.2.1's rules:
// a structure (major or minor) has no data type, INITIAL, or other word of
// a base member, and a minor structure no storage class or scope; a member
// none of memberBarred; UNION only on a structure (10.2.2.3). It reports
// whether the words were right.
func (a *analyzer) structureRules(sym *Symbol) bool {
	set := sym.Declared
	who := sym.QualifiedName()
	ok := true

	for _, attr := range set.given {
		name := canonical(attr.Name)

		switch {
		case sym.IsStructure() && (!structureWords[name] || (sym.Member.Parent != nil && majorOnly[name])):
			a.report("STRUCTATTR", attr.Pos, who, name)

			ok = false
		case !sym.IsStructure() && name == "UNION":
			a.report("UNIONSCALAR", attr.Pos, who)

			ok = false
		case !sym.IsStructure() && sym.Member.Parent != nil && memberBarred[name]:
			a.report("MEMBERATTR", attr.Pos, who, name)

			ok = false
		}
	}

	return ok
}

// settleStructure completes a major structure's names and lays it out. A
// level-1 name with no members (and no LIKE) is a plain variable, as IBM's
// PL/I has it (govax's reading; the 1983 manual doesn't say).
func (a *analyzer) settleStructure(major *Symbol) {
	if !major.IsStructure() && major.Declared.Like == nil {
		major.Member = nil
		a.settle(major)

		return
	}

	where := inBlock

	switch {
	case major.Parameter:
		where = asParameter
	case major.Block.Kind == FileBlock:
		where = outsideProcedures
	}

	a.settleNode(major, nil, where)

	// A structure parameter is laid out as any structure, its storage its
	// argument's (Phase 125's A.7). An array of structures with * bounds
	// takes its argument's bounds from a class A descriptor, as an array
	// of scalars does (starArray). A member of a * extent, or a member
	// with * bounds, is sized (sized.go): its extent or bounds come with
	// the argument, in a dope vector (the User's Guide's CMPLXDOPE names
	// one), and the places after it are found at entry. Both at once,
	// NOTIMPL.
	if major.Parameter && !major.broken {
		starBounds := func(s *Symbol) bool {
			return s.Attributes != nil && slices.ContainsFunc(s.Attributes.Bounds, func(b Bound) bool { return b.Star })
		}

		inner := false

		eachBase(major, func(m *Symbol) {
			inner = inner || m.Type.Star || m.Attributes != nil && m.Attributes.StarExtent

			for n := m; n != nil && n != major && n.Member != nil; n = n.Member.Parent {
				inner = inner || starBounds(n)
			}
		})

		if inner && starBounds(major) {
			a.notImpl(major.Pos, "an array of structures parameter with a * extent or * bounds in a member")
			a.breakAll(major)

			return
		}

		eachNode(major, func(m *Symbol) {
			m.sizedArray = starBounds(m)
		})

		major.starArray = starBounds(major)
		a.layoutStructure(major)

		if !major.broken && !a.sizedLayout(major) {
			a.breakAll(major)
		}

		return
	}

	if major.broken {
		a.breakAll(major)

		return
	}

	if major.Block.Kind == FileBlock && !a.outsideVariable(major, major.Attributes) {
		a.breakAll(major)

		return
	}

	a.layoutStructure(major)

	// An array of structures whose bounds are computed at its block's
	// entry: no INITIAL on its members yet (NOTIMPL).
	if major.dynamic && !major.broken {
		eachBase(major, func(m *Symbol) {
			if w := m.Attributes.word(fieldInitial); w != nil && !major.broken {
				a.notImpl(w.Pos, "INITIAL in an array of structures whose bounds aren't constants")
				a.breakAll(major)
			}
		})
	}

	a.checkStorage(major)

	if hasRefer(major) && !major.broken && !a.referLayout(major) {
		a.breakAll(major)
	}

	if !major.broken && !a.sizedLayout(major) {
		a.breakAll(major)
	}
}

// settleNode completes one name of a structure and each of its members.
// The major structure's set is completed as any declaration's; a member's
// with its major structure's storage class and scope (so a STATIC
// structure's members must have constant extents, 10.2.1), which are then
// taken out again: a member has none of its own. A base member's ENTRY,
// FILE, or LABEL data is VARIABLE (IBM's rule: "VARIABLE is implied for a
// member of a structure"). A base member is given the subset's type as any
// variable is.
func (a *analyzer) settleNode(sym *Symbol, major *Attributes, where place) {
	if !a.structureRules(sym) {
		sym.broken = true
	}

	if sym.Member.Depth > maxDepth && !sym.broken {
		a.report("DEEPSTRUCT", sym.Pos, sym.QualifiedName(), sym.Member.Depth, maxDepth)

		sym.broken = true
	}

	in := *sym.Declared
	in.Structure = sym.IsStructure() || in.Like != nil

	if major != nil {
		in.Storage, in.Scope = major.Storage, major.Scope

		if in.Data == EntryData || in.Data == FileData {
			in.Variable = true
		}
	}

	set := sym.Declared

	if !sym.broken {
		set = a.complete(sym.QualifiedName(), &in, where)
	}

	sym.Attributes = set
	sym.Member.Union = set.Union

	if set.Broken {
		sym.broken = true
	}

	if major == nil {
		if set.Completed {
			sym.External = set.Scope == ExternalScope
		}

		a.external(sym)
	}

	if set.Defaulted && !sym.broken {
		a.report("DEFAULTED", sym.Pos, sym.QualifiedName())

		sym.Defaulted = true
	}

	if set.RunTimeBounds && !sym.broken && !sym.Parameter {
		a.boundsLocal(sym)

		// An AUTOMATIC array of structures gets its bounds when its block
		// starts, as an array of scalars does (dynamicArray), and a BASED
		// one at ALLOCATE and each reference. A member's own computed
		// bounds would make its structure's size the program's: NOTIMPL,
		// but for a BASED structure's member array whose upper bounds are
		// REFER'd (referArray; refer.go).
		switch {
		case set.Broken || where == asParameter:
			sym.broken = true
		case (set.Storage == AutomaticStorage || set.Storage == DefinedStorage || set.Storage == ControlledStorage) && major == nil:
			sym.dynamic = true
		case set.Storage == BasedStorage && major == nil:
			if a.referFree(sym, set) {
				sym.dynamic = true
			} else {
				sym.broken = true
			}
		case set.Storage == AutomaticStorage:
			// Its bounds, and so its size and the places of the members
			// after it, are computed when its block starts (sized.go).
			sym.sizedArray = true
		case set.Storage == BasedStorage:
			if a.referBounds(sym, set) {
				sym.referArray = true
			} else {
				sym.broken = true
			}
		case set.Storage == ControlledStorage:
			a.notImpl(sym.Pos, "a member array whose bounds aren't constants in a CONTROLLED structure")

			sym.broken = true
		default:
			a.notImpl(sym.Pos, "a member array whose bounds aren't constants in a DEFINED structure")

			sym.broken = true
		}
	}

	// A member's storage class and scope are its major structure's: its
	// completed set shows none.
	if major != nil && set.Completed {
		set.Storage, set.Scope = NoStorage, NoScope
	}

	if !sym.IsStructure() && in.Like == nil {
		if !sym.broken && !sym.Parameter {
			a.attributes(sym, set)
		}
	} else if !sym.broken && major == nil && !sym.Parameter {
		a.structureWordsImplemented(sym, set)
	}

	// Every member, at any depth, has the major structure's storage class
	// and scope: a minor structure passes on its major's set, not its own,
	// whose storage class was taken out above.
	completed := major
	if major == nil {
		completed = sym.Attributes
	}

	for _, m := range sym.Member.Members {
		a.settleNode(m, completed, where)
	}
}

// structureWordsImplemented reports NOTIMPL for a major structure's words
// not compiled.
func (a *analyzer) structureWordsImplemented(sym *Symbol, set *Attributes) {
	for _, attr := range set.given {
		switch name := canonical(attr.Name); name {
		case "AUTOMATIC", "LIKE", "UNION", "STATIC", "INTERNAL", "EXTERNAL", "BASED", "CONTROLLED", "DEFINED", "UNALIGNED":
		default:
			a.notImpl(attr.Pos, "the "+name+" attribute")

			sym.broken = true
		}
	}
}

// breakAll marks a structure's every name broken: its uses report nothing
// more.
func (a *analyzer) breakAll(sym *Symbol) {
	sym.broken = true
	sym.Type = invalid

	for _, m := range sym.Member.Members {
		a.breakAll(m)
	}
}

// layoutStructure places a major structure's members and gives each name
// its type and array layout. A member whose size isn't known when
// compiling (a run-time extent, or a set reported wrong) leaves the whole
// structure without a layout, quietly: what made it so was reported.
func (a *analyzer) layoutStructure(major *Symbol) {
	if !a.sizeNode(major) {
		// A size that can't be known when compiling, with nothing in the
		// structure reported already, mustn't make its uses vanish
		// unsaid.
		reported := major.broken

		eachNode(major, func(m *Symbol) { reported = reported || m.broken })

		if !reported {
			a.notImpl(major.Pos, "a structure whose size isn't known when compiling")
		}

		a.breakAll(major)

		return
	}

	a.placeNode(major, 0)

	if !a.arrayNode(major, nil, nil) {
		a.breakAll(major)

		return
	}

	if !major.dynamic {
		a.memberInitials(major)
	}
}

// sizeNode computes how many bits one element of each name takes, and
// where each member starts within its structure (in Offset, for now
// relative to the structure; placeNode makes it absolute). Members are
// packed (A.8): each starts at the next free byte, or bit for an unaligned
// bit string; a union's each at its start. A structure that isn't all
// unaligned bits takes whole bytes.
func (a *analyzer) sizeNode(sym *Symbol) bool {
	m := sym.Member

	if !sym.IsStructure() {
		// A REFER'd member's size is its object's when the program runs,
		// and a sized string's is found when its block starts: none, laid
		// out (refer.go, sized.go).
		if sym.Refer != nil || sizedString(sym) {
			m.Bits, m.Unaligned = 0, false

			return true
		}

		// A REFER'd array's element, or a sized array's, is sized as any
		// member's: its bounds don't change it.
		set := sym.Attributes
		if sym.referArray || sym.sizedArray {
			elem := *set
			elem.RunTimeBounds = false
			set = &elem
		}

		bits, unaligned, ok := storageBits(set)
		m.Bits, m.Unaligned = bits, unaligned

		return ok
	}

	cursor, size := int64(0), int64(0)
	allBits := true

	for _, member := range m.Members {
		if !a.sizeNode(member) {
			return false
		}

		// A REFER'd array's size is its objects' when the program runs,
		// a sized array's is found when its block starts: none, laid out
		// (refer.go, sized.go); its element's size is in its Bits.
		total := member.Member.Bits * ownCount(member)
		if member.referArray || member.sizedArray {
			total = 0
		}

		if !member.Member.Unaligned {
			allBits = false

			if !m.Union {
				cursor = roundUp(cursor, 8)
			}
		}

		if m.Union {
			member.Member.Offset = 0
			size = max(size, total)

			continue
		}

		member.Member.Offset = cursor
		cursor += total
		size = cursor
	}

	m.Unaligned = allBits

	if !allBits {
		size = roundUp(size, 8)
	}

	m.Bits = size

	return true
}

// placeNode makes each member's Offset count from its major structure's
// start (or its element's), from the offset of the structure around it.
func (a *analyzer) placeNode(sym *Symbol, at int64) {
	sym.Member.Offset += at

	for _, member := range sym.Member.Members {
		a.placeNode(member, sym.Member.Offset)
	}
}

// inheritedDim is a dimension a member has from a structure around it, or
// its own: its bounds and the stride between its elements, in bits.
type inheritedDim struct {
	bound  Bound
	stride int64
}

// arrayNode gives each name with dimensions (its own or inherited) its
// Array, and each structure its type, a structure of its element's bytes
// (rounded up, for a structure of nothing but unaligned bit strings). A
// name whose places aren't whole bytes is an unaligned bit string, or a
// structure of them: its Array counts bits. It reports false for a
// structure too large.
func (a *analyzer) arrayNode(sym *Symbol, dims []inheritedDim, owner *Symbol) bool {
	m := sym.Member
	set := sym.Attributes

	own := set.Bounds
	stride := m.Bits

	// An array of structures whose bounds are computed when the program
	// runs (an AUTOMATIC or BASED major structure's, Dynamic), or a BASED
	// structure's member array with REFER'd bounds, owns them: its own
	// dimensions' strides are found then, none here, and every name in it
	// inherits them.
	owns := sym == m.Major && (m.Major.dynamic || m.Major.starArray) || sym.referArray || sym.sizedArray
	if owns {
		if owner != nil || len(dims) > 0 {
			what := map[bool]string{true: "a REFER'd array", false: "an array whose bounds aren't constants"}[sym.referArray]
			a.notImpl(sym.Pos, what+" inside an array")

			return false
		}

		owner = sym
	}

	ownDims := make([]inheritedDim, len(own))

	for i := len(own) - 1; i >= 0; i-- {
		ownDims[i] = inheritedDim{own[i], stride}

		if owns {
			ownDims[i].stride = 0
		} else {
			stride *= own[i].Upper - own[i].Lower + 1
		}
	}

	all := append(append([]inheritedDim(nil), dims...), ownDims...)
	m.Own = len(own)

	if len(all) > MaxDimensions && !sym.broken {
		a.report("TOOMANYDIMS", sym.Pos, sym.QualifiedName(), len(all))

		return false
	}

	bytes := m.Bits%8 == 0 && m.Offset%8 == 0

	for _, d := range all {
		bytes = bytes && d.stride%8 == 0
	}

	if sym == m.Major && owner == nil {
		total := (m.Bits*ownCount(sym) + 7) / 8
		if total > maxVariable {
			a.report("ARRAYBIG", sym.Pos, sym.Name, fmt.Sprint(total))

			return false
		}
	}

	if owner != nil && !bytes {
		a.notImpl(sym.Pos, "an unaligned bit string in an array whose bounds aren't constants")

		return false
	}

	if len(all) > 0 {
		sym.Array = memberArray(all, !bytes)

		if owner != nil {
			arr := sym.Array
			arr.Computed, arr.Count, arr.Owner = len(owner.Attributes.Bounds), 0, owner

			if owner.starArray {
				arr.Star = true
			} else {
				arr.Dynamic = true
				arr.AtReference = m.Major.Attributes.Storage == BasedStorage
			}
		}
	}

	if sym.IsStructure() && !sym.broken {
		sym.Type = Type{Kind: Structure, Length: int((m.Bits + 7) / 8)}
	}

	for _, member := range m.Members {
		if !a.arrayNode(member, all, owner) {
			return false
		}
	}

	return true
}

// memberArray is the Array of a name with the dimensions given, inherited
// and its own, strides in bits made bytes, or kept in bits for a name
// whose places aren't whole bytes: the virtual origin counts from the
// name's first element, as an array's does.
func memberArray(dims []inheritedDim, bits bool) *Array {
	arr := &Array{Count: 1, Bits: bits}

	for _, d := range dims {
		stride := d.stride / 8
		if bits {
			stride = d.stride
		}

		arr.Bounds = append(arr.Bounds, d.bound)
		arr.Strides = append(arr.Strides, stride)
		arr.Origin -= d.bound.Lower * stride
		arr.Count *= d.bound.Upper - d.bound.Lower + 1
	}

	return arr
}

// ownCount is how many elements a name's own dimensions give it: 1 for a
// scalar.
func ownCount(sym *Symbol) int64 {
	n := int64(1)

	if sym.Attributes != nil {
		for _, b := range sym.Attributes.Bounds {
			n *= b.Upper - b.Lower + 1
		}
	}

	return n
}

// roundUp is n rounded up to a multiple of k.
func roundUp(n, k int64) int64 {
	return (n + k - 1) / k * k
}

// storageBits is how many bits a base member of a completed set takes (A.8's
// table), and whether it is an unaligned bit string, placed at the next bit
// rather than the next byte. ok is false when the size isn't known when
// compiling: a run-time extent, *, a broken set, ANY, or an AREA without a
// size.
func storageBits(c *Attributes) (bits int64, unaligned, ok bool) {
	if c == nil || !c.Completed || c.Broken || c.RunTimeExtent || c.StarExtent || c.RunTimeBounds {
		return 0, false, false
	}

	switch c.Data {
	case ArithmeticData:
		if c.Complex {
			return 2 * arithmeticBits(c), false, true // two parts
		}

		return arithmeticBits(c), false, true
	case CharacterData:
		bits = int64(c.Length) * 8
		if c.Varying {
			bits += 16
		}

		return bits, false, true
	case BitData:
		if c.Aligned {
			return roundUp(int64(c.Length), 8), false, true
		}

		return int64(c.Length), true, true
	case PictureData:
		return int64(pictureLength(c.Picture)) * 8, false, true
	case PointerData, OffsetData, FileData:
		return 32, false, true
	case LabelData, EntryData:
		return 64, false, true
	case AreaData:
		n, known := integerConstant(c.Extent)
		if !known || n < 0 {
			return 0, false, false
		}

		return n * 8, false, true
	}

	return 0, false, false
}

// arithmeticBits is an arithmetic type's storage in bits (8.2, Table 8-3):
// FIXED BINARY a byte, word, or longword; FIXED DECIMAL ⌊p/2⌋+1 bytes,
// packed; FLOAT an F, a D or G, or an H value by its precision. (A FLOAT
// precision past D_floating's is left only under /G_FLOAT, so asking as if
// under it gives every size right.)
func arithmeticBits(c *Attributes) int64 {
	p := c.Digits

	switch {
	case c.Scale == FixedScale && c.Base == BinaryBase:
		return int64(Binary(p).Size()) * 8
	case c.Scale == FixedScale:
		return int64(Decimal(p).Size()) * 8
	case c.Base == BinaryBase:
		return int64(Float(FloatBinary, p, true).Size()) * 8
	}

	return int64(Float(FloatDecimal, p, true).Size()) * 8
}

// pictureLength is how many characters a picture's value takes (package
// picture reads it; a bad picture, reported where it is declared, is 0).
func pictureLength(s string) int {
	p, err := picture.Parse(s)
	if err != nil {
		return 0
	}

	return p.Length
}

// eachBase calls visit on each base member of a structure name, in order.
func eachBase(sym *Symbol, visit func(*Symbol)) {
	if !sym.IsStructure() {
		visit(sym)

		return
	}

	for _, m := range sym.Member.Members {
		eachBase(m, visit)
	}
}

// inherits reports whether a name inherits dimensions from a structure
// around it: as a whole, it is then an unconnected array (10.2.4.2).
func inherits(sym *Symbol) bool {
	return sym.Member != nil && sym.Array != nil && len(sym.Array.Bounds) > sym.Member.Own
}

// shapeKey is what two structures must share to be assigned one to the
// other (10.2.3: "identical in size and structure, and all corresponding
// members have the same data types"): each member's own dimensions and
// type, or its members', in order; a union marked. Names don't matter.
func shapeKey(sym *Symbol) string {
	if !sym.IsStructure() {
		return typeKey(sym.Attributes)
	}

	parts := make([]string, len(sym.Member.Members))

	for i, m := range sym.Member.Members {
		parts[i] = shapeKey(m)
		if b := m.Attributes.Bounds; b != nil {
			parts[i] = boundsText(b) + " " + parts[i]
		}
	}

	open := "{"
	if sym.Member.Union {
		open = "UNION{"
	}

	return open + strings.Join(parts, ", ") + "}"
}

// typeKey is a base member's data type, as dataKey writes it, without its
// dimensions.
func typeKey(c *Attributes) string {
	parts := c.dataText()

	if c.Varying {
		parts = append(parts, "VARYING")
	}

	if c.Aligned {
		parts = append(parts, "ALIGNED")
	}

	return strings.Join(parts, " ")
}

// symbolKey is what every declaration of an EXTERNAL name must agree on: a
// structure's dimensions and members as well as dataKey's.
func symbolKey(sym *Symbol) string {
	key := dataKey(sym.Attributes)

	if sym.IsStructure() {
		key += " " + shapeKey(sym)
	}

	return key
}

// memberInitials reads the INITIAL attributes of a structure's base
// members once it is laid out (10.2.1: "A structure can be initialized by
// giving the INITIAL attribute to its members"), later, as any variable's
// are: a member that is an array, by its own dimensions or a structure's
// around it, as any array's (10.2.4).
func (a *analyzer) memberInitials(sym *Symbol) {
	eachBase(sym, func(m *Symbol) {
		initial := m.Attributes.word(fieldInitial)

		if initial != nil && !m.broken {
			a.initials = append(a.initials, pendingInitial{m, initial})
		}
	})
}
