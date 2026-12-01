package sema

import "fmt"

// Storage of every class (PHASE-121's A.8; the User's Guide's Table 18-2
// and chapter 15).
//
// A variable's completed attribute set says where its storage is, its
// home. An AUTOMATIC variable is in its block's frame, at a displacement
// from FP that layout gives it. Every STATIC variable is in a program
// section the compiler writes into the object module, and exists for the
// whole run (9.2):
//
//   - INTERNAL STATIC in $DATA, writable and not shared;
//   - INTERNAL STATIC READONLY in $PDATA, beside the compiler's constants
//     (the User's Guide puts it in $CODE; no other module can see it, so
//     govax keeps its code section for instructions);
//   - EXTERNAL STATIC in a section named for the variable, overlaid and
//     global, so every module declaring it shares it, as a FORTRAN COMMON
//     block of the name does (18.1.3); READONLY makes it NOWRT;
//   - GLOBALDEF in $DATA (or $PDATA if READONLY), or in the section it
//     names, with a global symbol of its name;
//   - GLOBALREF in another module's storage, reached by the global symbol;
//   - VALUE (with GLOBALREF or GLOBALDEF) in none at all: the symbol's
//     value is the variable's value, a constant only the linker knows
//     (15.2.2: SS$_NORMAL is such a symbol), so the variable is read as an
//     immediate operand and is never assigned. GLOBALDEF VALUE defines the
//     symbol, its INITIAL value the symbol's.
//
// A member's home is its major structure's.

// Home is where a variable's storage is.
type Home int

// The homes.
const (
	// FrameHome is the block's frame: an AUTOMATIC variable (and, until
	// Phase 125, a parameter's place, which has none of its own).
	FrameHome Home = iota

	// StaticHome is INTERNAL STATIC, in $DATA.
	StaticHome

	// ReadOnlyHome is INTERNAL STATIC READONLY, in $PDATA.
	ReadOnlyHome

	// ExternalHome is EXTERNAL STATIC, in a program section of its name.
	ExternalHome

	// GlobalDefHome is GLOBALDEF: $DATA, $PDATA, or the section named.
	GlobalDefHome

	// GlobalRefHome is GLOBALREF: another module's storage.
	GlobalRefHome

	// ValueHome is VALUE: no storage, the global symbol's value.
	ValueHome

	// BasedHome is BASED: no storage of its own, a pointer's (9.5).
	BasedHome

	// ControlledHome is CONTROLLED: generations in the heap, the newest a
	// static anchor's (9.6).
	ControlledHome

	// DefinedHome is DEFINED: another variable's storage (9.7).
	DefinedHome
)

// homeNames are the homes as the dump and the storage map show them.
var homeNames = [...]string{
	FrameHome: "frame", StaticHome: "static", ReadOnlyHome: "readonly", ExternalHome: "external",
	GlobalDefHome: "globaldef", GlobalRefHome: "globalref", ValueHome: "value", BasedHome: "based",
	ControlledHome: "controlled", DefinedHome: "defined",
}

// String is the home's name.
func (h Home) String() string { return homeNames[h] }

// storageSet is the attribute set that says where a variable is: its own,
// or a member's major structure's.
func (s *Symbol) storageSet() *Attributes {
	if s.Member != nil {
		return s.Member.Major.Attributes
	}

	return s.Attributes
}

// Home is where a variable's storage is: its major structure's, for a
// member. A name never declared (Attributes nil) is AUTOMATIC (11.1.1).
func (s *Symbol) Home() Home {
	set := s.storageSet()

	switch {
	case set == nil || s.Parameter:
		return FrameHome
	case set.Value:
		return ValueHome
	case set.Storage == BasedStorage:
		return BasedHome
	case set.Storage == ControlledStorage:
		return ControlledHome
	case set.Storage == DefinedStorage:
		return DefinedHome
	case set.Global == GlobalRef:
		return GlobalRefHome
	case set.Global == GlobalDef:
		return GlobalDefHome
	case set.Storage != StaticStorage:
		return FrameHome
	case set.Scope == ExternalScope:
		return ExternalHome
	case set.ReadOnly:
		return ReadOnlyHome
	}

	return StaticHome
}

// ReadOnly reports whether a variable is READONLY: its value never
// changes (Table 7-3), so it is never assigned.
func (s *Symbol) ReadOnly() bool {
	set := s.storageSet()

	return set != nil && set.ReadOnly
}

// Psect is the program section a STATIC variable is in: $DATA, $PDATA, its
// own name for EXTERNAL, or GLOBALDEF's section; "" for a variable in a
// frame, in another module, or with no storage.
func (s *Symbol) Psect() string {
	set := s.storageSet()

	switch s.Home() {
	case StaticHome:
		return "$DATA"
	case ReadOnlyHome:
		return "$PDATA"
	case ExternalHome:
		if s.Member != nil {
			return s.Member.Major.Name
		}

		return s.Name
	case GlobalDefHome:
		switch {
		case set.Psect != "":
			return set.Psect
		case set.ReadOnly:
			return "$PDATA"
		}

		return "$DATA"
	}

	return ""
}

// placeText is where a variable is, as the dump shows it: at -4 in the
// frame, or its home and section.
func (s *Symbol) placeText() string {
	switch h := s.Home(); h {
	case FrameHome:
		return fmt.Sprintf("at %d", s.Offset)
	case GlobalRefHome, ValueHome, BasedHome, ControlledHome, DefinedHome:
		return h.String()
	default:
		return h.String() + " " + s.Psect()
	}
}

// checkStorage checks what a variable's home asks of it, once its type is
// known: a VALUE variable is a FIXED BINARY scalar (govax's reading of
// 15.2.2: a global symbol's value is a longword), and a GLOBALDEF VALUE one
// is checked for its INITIAL value once that is read (checkValues).
func (a *analyzer) checkStorage(sym *Symbol) {
	if sym.broken || sym.Home() != ValueHome {
		return
	}

	what := ""

	switch {
	case sym.IsStructure():
		what = "a structure"
	case sym.Array != nil:
		what = "an array"
	case sym.Type.Kind != FixedBinary:
		what = sym.Type.String()
	}

	if what != "" {
		a.report("VALUEFORM", sym.Pos, sym.Name, what)

		sym.broken = true
		sym.Type = invalid

		return
	}

	if sym.Attributes.Global == GlobalDef {
		a.values = append(a.values, sym)
	}
}

// checkValues checks each GLOBALDEF VALUE variable's INITIAL list, read by
// now: one item, giving the symbol a constant value (15.2.2's example,
// TEMP GLOBALDEF FIXED VALUE INITIAL(10)).
func (a *analyzer) checkValues() {
	for _, sym := range a.values {
		// A list reported wrong has been said enough about.
		if sym.broken || (sym.Initial == nil && sym.Attributes.Initial != nil) {
			continue
		}

		ok := len(sym.Initial) == 1 && sym.Initial[0].Count == 1 && sym.Initial[0].Factors == nil

		if ok {
			_, ok = sym.Initial[0].Value.(*Const)
		}

		if !ok {
			a.report("VALUEINIT", sym.Pos, sym.Name)

			sym.broken = true
		}
	}
}

// ValueOf is a GLOBALDEF VALUE variable's value, its one INITIAL value.
func (s *Symbol) ValueOf() *Const {
	if len(s.Initial) != 1 {
		return nil
	}

	c, _ := s.Initial[0].Value.(*Const)

	return c
}

// writable reports whether an assignment may store into a variable,
// reporting it if not: a VALUE variable has no storage, and a READONLY
// one's value never changes.
func (a *analyzer) writable(sym *Symbol, pos Expr) bool {
	switch {
	case sym.Home() == ValueHome:
		a.report("NOTWRITABLE", pos.Position(), sym.QualifiedName(), "a VALUE global symbol, a constant the linker gives")
	case sym.ReadOnly():
		a.report("NOTWRITABLE", pos.Position(), sym.QualifiedName(), "READONLY")
	default:
		return true
	}

	return false
}
