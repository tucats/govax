package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// The ENVIRONMENT options (the 1983 manual's Table 16-4, the User's
// Guide's chapter 6; PHASE-129's A.7 and A.8). A file's declaration, an
// OPEN, and a CLOSE each give GOVAX$PLIRTL a list of options, each by its
// number in envOptions (the order of A.7's table), which PLIRTL_ENV.MAR's
// table matches; there each option's FAB, RAB, or XAB field is set when
// the file is opened (or closed). DEFAULT_FILE_NAME and IGNORE_LINE_MARKS
// keep Phase 128's own way (the file block's E_ bits and text).

// EnvKind is what an ENVIRONMENT option's argument is.
type EnvKind int

// The kinds of argument.
const (
	// EnvBool is an option that is on or off: none for on, or a
	// Boolean value (UG 6.1.1).
	EnvBool EnvKind = iota + 1

	// EnvInt is an integer expression, FIXED BINARY(31).
	EnvInt

	// EnvProt is a protection: one to four of R, W, E, D (UG 6.2.23).
	EnvProt

	// EnvDate is a BIT(64) ALIGNED variable holding a VMS time.
	EnvDate

	// EnvFileID is a (6) FIXED BINARY(31) array (UG 6.2.17).
	EnvFileID

	// EnvIntTo is a FIXED BINARY(31) variable a value is returned in.
	EnvIntTo

	// EnvOwn is handled by Phase 128's own way: DEFAULT_FILE_NAME and
	// IGNORE_LINE_MARKS.
	EnvOwn
)

// envOption is one ENVIRONMENT option: its number (GOVAX$PLIRTL's), its
// argument's kind, and whether CLOSE may give it (16.1.3).
type envOption struct {
	Code  int
	Kind  EnvKind
	Close bool
}

// envOptions are the options by name, numbered as A.7's table orders them.
var envOptions = map[string]envOption{
	"APPEND": {1, EnvBool, false}, "BATCH": {2, EnvBool, true},
	"BLOCK_BOUNDARY_FORMAT": {3, EnvBool, false}, "BLOCK_IO": {4, EnvBool, false},
	"BLOCK_SIZE": {5, EnvInt, false}, "BUCKET_SIZE": {6, EnvInt, false},
	"CARRIAGE_RETURN_FORMAT": {7, EnvBool, false}, "CONTIGUOUS": {8, EnvBool, false},
	"CONTIGUOUS_BEST_TRY": {9, EnvBool, false}, "CREATION_DATE": {10, EnvDate, false},
	"CURRENT_POSITION": {11, EnvBool, false}, "DEFAULT_FILE_NAME": {12, EnvOwn, false},
	"DEFERRED_WRITE": {13, EnvBool, false}, "DELETE": {14, EnvBool, true},
	"EXPIRATION_DATE": {15, EnvDate, false}, "EXTENSION_SIZE": {16, EnvInt, false},
	"FILE_ID": {17, EnvFileID, false}, "FILE_ID_TO": {18, EnvFileID, false},
	"FILE_SIZE": {19, EnvInt, false}, "FIXED_CONTROL_SIZE": {20, EnvInt, false},
	"FIXED_CONTROL_SIZE_TO": {21, EnvIntTo, false}, "FIXED_LENGTH_RECORDS": {22, EnvBool, false},
	"GROUP_PROTECTION": {23, EnvProt, false}, "IGNORE_LINE_MARKS": {24, EnvOwn, false},
	"INDEX_NUMBER": {25, EnvInt, false}, "INDEXED": {26, EnvBool, false},
	"INITIAL_FILL": {27, EnvBool, false}, "MAXIMUM_RECORD_NUMBER": {28, EnvInt, false},
	"MAXIMUM_RECORD_SIZE": {29, EnvInt, false}, "MULTIBLOCK_COUNT": {30, EnvInt, false},
	"MULTIBUFFER_COUNT": {31, EnvInt, false}, "NO_SHARE": {32, EnvBool, false},
	"OWNER_GROUP": {33, EnvInt, false}, "OWNER_MEMBER": {34, EnvInt, false},
	"OWNER_PROTECTION": {35, EnvProt, false}, "PRINTER_FORMAT": {36, EnvBool, false},
	"READ_AHEAD": {37, EnvBool, false}, "READ_CHECK": {38, EnvBool, false},
	"RECORD_ID_ACCESS": {39, EnvBool, false}, "RETRIEVAL_POINTERS": {40, EnvInt, false},
	"REWIND_ON_CLOSE": {41, EnvBool, true}, "REWIND_ON_OPEN": {42, EnvBool, false},
	"SCALARVARYING": {43, EnvBool, false}, "SHARED_READ": {44, EnvBool, false},
	"SHARED_WRITE": {45, EnvBool, false}, "SPOOL": {46, EnvBool, true},
	"SUPERSEDE": {47, EnvBool, false}, "SYSTEM_PROTECTION": {48, EnvProt, false},
	"TEMPORARY": {49, EnvBool, false}, "TRUNCATE": {50, EnvBool, true},
	"WORLD_PROTECTION": {51, EnvProt, false}, "WRITE_BEHIND": {52, EnvBool, false},
	"WRITE_CHECK": {53, EnvBool, false},
}

// EnvValue is one option of a list: its number and kind, and its value:
// a Boolean's or a constant integer's in Int; an integer expression or a
// protection string in Value (an OPEN's or CLOSE's, evaluated when it
// runs); a protection constant in Text (a declaration's); a variable in
// Var.
type EnvValue struct {
	Name  string
	Code  int
	Kind  EnvKind
	Int   int64
	Value Expr
	Text  string
	Var   Expr
	Pos   source.Pos
}

// EnvList is the file block's ENVIRONMENT flag that says the declaration's
// list follows its name and DEFAULT_FILE_NAME (PLIRTL_FILE.MAR's E_LIST).
const EnvList = 1 << 2

// envRanges are the ranges an integer option's value must be in (UG
// chapter 6; A.7), checked here for a constant and by GOVAX$PLIRTL for any
// (UNDEFINEDFILE).
var envRanges = map[string][2]int64{
	"BUCKET_SIZE": {0, 32}, "FIXED_CONTROL_SIZE": {0, 255}, "MAXIMUM_RECORD_SIZE": {0, 32767},
	"MULTIBLOCK_COUNT": {0, 127}, "MULTIBUFFER_COUNT": {0, 127}, "RETRIEVAL_POINTERS": {-1, 127},
	"OWNER_MEMBER": {0, 255}, "OWNER_GROUP": {0, 255}, "EXTENSION_SIZE": {0, 65535},
	"INDEX_NUMBER": {0, 254}, "MAXIMUM_RECORD_NUMBER": {0, 2147483647},
}

// envConflicts are pairs of options that can't both be on (UG chapter 6's
// rules), reported when one list gives both as constants.
var envConflicts = [][2]string{
	{"APPEND", "SUPERSEDE"}, {"NO_SHARE", "SHARED_READ"}, {"NO_SHARE", "SHARED_WRITE"},
	{"PRINTER_FORMAT", "CARRIAGE_RETURN_FORMAT"}, {"PRINTER_FORMAT", "FIXED_LENGTH_RECORDS"},
	{"PRINTER_FORMAT", "BLOCK_IO"}, {"CARRIAGE_RETURN_FORMAT", "BLOCK_IO"},
	{"BLOCK_BOUNDARY_FORMAT", "BLOCK_IO"}, {"RECORD_ID_ACCESS", "BLOCK_IO"},
	{"FIXED_CONTROL_SIZE", "BLOCK_IO"}, {"FIXED_CONTROL_SIZE", "INDEXED"},
	{"INDEXED", "APPEND"}, {"INDEXED", "BATCH"}, {"INDEXED", "BLOCK_IO"},
	{"INDEXED", "MAXIMUM_RECORD_NUMBER"}, {"INDEXED", "PRINTER_FORMAT"},
	{"FILE_ID", "FILE_ID_TO"}, {"FILE_ID", "DEFAULT_FILE_NAME"}, {"TEMPORARY", "DEFAULT_FILE_NAME"},
}

// envList analyzes an ENVIRONMENT list: each option known (ENVOPTION),
// given once (ENVTWICE), with its argument's kind; in a declaration
// (decl), whose options have no place to be evaluated in, a constant or a
// STATIC or EXTERNAL variable (ENVEXPR); in a CLOSE (close), only the five
// options CLOSE takes (ENVCLOSE). Phase 128's two options are skipped
// (their own analysis has them). It returns the list and whether all was
// well.
func (a *analyzer) envList(options []*ast.Option, decl, close bool) ([]EnvValue, bool) {
	var list []EnvValue

	ok := true
	seen := map[string]bool{}

	for _, o := range options {
		opt, known := envOptions[o.Name]

		switch {
		case !known:
			a.report("ENVOPTION", o.Pos, o.Name)

			ok = false

			continue
		case seen[o.Name]:
			a.report("ENVTWICE", o.Pos, o.Name)

			ok = false

			continue
		case close && !opt.Close:
			a.report("ENVCLOSE", o.Pos, o.Name)

			ok = false

			continue
		}

		seen[o.Name] = true

		if opt.Kind == EnvOwn {
			continue
		}

		v := EnvValue{Name: o.Name, Code: opt.Code, Kind: opt.Kind, Pos: o.Pos}

		var good bool

		switch opt.Kind {
		case EnvBool:
			v.Int, good = a.envBool(o)
		case EnvInt:
			v.Int, v.Value, good = a.envInt(o, decl)
		case EnvProt:
			v.Text, v.Value, good = a.envProt(o, decl)
		default:
			v.Var, good = a.envVariable(o, opt.Kind, decl)
		}

		if good {
			list = append(list, v)
		}

		ok = ok && good
	}

	return list, ok && a.envChecks(list)
}

// envBool is a Boolean option's value: 1 with no argument, else its
// argument's, which must be a constant (a computed one is NOTIMPL).
func (a *analyzer) envBool(o *ast.Option) (int64, bool) {
	switch arg := o.Arg(); arg.(type) {
	case nil:
		return 1, true
	case *ast.BitString, *ast.Number:
		if constTrue(arg) {
			return 1, true
		}

		return 0, true
	default:
		a.notImpl(arg.Position(), "ENVIRONMENT's "+o.Name+" with a value that isn't a constant")

		return 0, false
	}
}

// envInt is an integer option's value: a constant's (Int), or in an OPEN
// an expression, FIXED BINARY(31) (Value).
func (a *analyzer) envInt(o *ast.Option, decl bool) (int64, Expr, bool) {
	if o.Arg() == nil {
		a.report("ONEARG", o.Pos, o.Name)

		return 0, nil, false
	}

	e := a.integerValue(o.Name, o.Arg())
	if e == nil {
		return 0, nil, false
	}

	c, isConst := e.(*Const)
	if isConst && c.Value != nil && c.Value.IsInt64() {
		n := c.Value.Int64()

		if r, ranged := envRanges[o.Name]; ranged && (n < r[0] || n > r[1]) {
			a.report("ENVRANGE", o.Arg().Position(), o.Name, r[0], r[1])

			return 0, nil, false
		}

		return n, nil, true
	}

	if decl {
		a.report("ENVEXPR", o.Arg().Position(), o.Name, "a constant")

		return 0, nil, false
	}

	return 0, e, true
}

// envProt is a protection option's string (UG 6.2.23): a constant's
// letters, checked (ENVPROT), in a declaration; any CHARACTER expression
// in an OPEN.
func (a *analyzer) envProt(o *ast.Option, decl bool) (string, Expr, bool) {
	if s, isString := o.Arg().(*ast.String); isString {
		text := s.Token.Value
		if len(text) < 1 || len(text) > 4 {
			a.report("ENVPROT", s.Position(), o.Name, text)

			return "", nil, false
		}

		for _, c := range text {
			switch c {
			case 'R', 'W', 'E', 'D', 'r', 'w', 'e', 'd':
			default:
				a.report("ENVPROT", s.Position(), o.Name, text)

				return "", nil, false
			}
		}

		return text, nil, true
	}

	if decl {
		if o.Arg() != nil {
			a.report("ENVEXPR", o.Arg().Position(), o.Name, "a string constant")
		} else {
			a.report("ONEARG", o.Pos, o.Name)
		}

		return "", nil, false
	}

	e := a.textOption(o)

	return "", e, e != nil
}

// envVariable is a variable option's variable (UG 6.1.1): a reference of
// the kind's type, a BIT(64) ALIGNED time, a connected (6) FIXED
// BINARY(31) array, or a FIXED BINARY(31) scalar; in a declaration, a
// whole STATIC or EXTERNAL variable, whose address is known when the
// program is linked (ENVEXPR otherwise).
func (a *analyzer) envVariable(o *ast.Option, kind EnvKind, decl bool) (Expr, bool) {
	if o.Arg() == nil {
		a.report("ONEARG", o.Pos, o.Name)

		return nil, false
	}

	if !a.variableForm(o.Arg()) {
		return nil, false
	}

	v := a.aggregate(o.Arg())

	_, isRef := v.(*Ref)
	if _, isElem := v.(*Elem); !isRef && !isElem {
		if _, bad := v.(*broken); !bad {
			a.report("NOTVARIABLE", o.Arg().Position(), "this", "an expression")
		}

		return nil, false
	}

	t := v.Type()
	sym := nodeOf(v)
	want := map[EnvKind]string{
		EnvDate:   "a BIT(64) ALIGNED variable",
		EnvFileID: "a (6) FIXED BINARY(31) array",
		EnvIntTo:  "a FIXED BINARY(31) variable",
	}[kind]

	var right bool

	switch kind {
	case EnvDate:
		right = t.Kind == Bit && t.Length == 64 && isScalar(v) && sym.Member == nil
	case EnvFileID:
		right = isRef && sym.Array != nil && sym.Array.Count == 6 && len(sym.Array.Bounds) == 1 &&
			t.Kind == FixedBinary && t.Precision == MaxBinary && t.Scale == 0 && !unconnected(v)
	case EnvIntTo:
		right = isScalar(v) && t.Kind == FixedBinary && t.Precision == MaxBinary && t.Scale == 0
	}

	switch {
	case t.Kind == Invalid:
		return nil, false
	case !right:
		a.report("OPTIONTYPE", o.Arg().Position(), o.Name, want, t.String())

		return nil, false
	case decl:
		home := sym.Home()
		if !isRef || sym.Member != nil || (home != StaticHome && home != ExternalHome && home != GlobalDefHome && home != GlobalRefHome) {
			a.report("ENVEXPR", o.Arg().Position(), o.Name, "a whole STATIC or EXTERNAL variable")

			return nil, false
		}
	}

	return v, true
}

// envChecks reports the ranges and conflicts one list shows (A.7): two
// options envConflicts pairs, both on.
func (a *analyzer) envChecks(list []EnvValue) bool {
	on := map[string]int{}

	for i, v := range list {
		if v.Kind == EnvBool && v.Int != 0 || v.Kind != EnvBool {
			on[v.Name] = i
		}
	}

	ok := true

	for _, pair := range envConflicts {
		x, hasX := on[pair[0]]
		y, hasY := on[pair[1]]

		if hasX && hasY {
			a.report("ENVCONFLICT", list[max(x, y)].Pos, pair[0], pair[1])

			ok = false
		}
	}

	return ok
}

// pendingEnv is a file constant's declared ENVIRONMENT list, read once
// every declaration has been, as INITIAL is, so that a variable it names
// is known.
type pendingEnv struct {
	sym *Symbol
	set *Attributes
}

// declaredEnvironments analyzes each file constant's declared list.
func (a *analyzer) declaredEnvironments() {
	for _, p := range a.envs {
		a.block, a.outer = p.sym.Block, externalOf(p.sym.Block)

		list, ok := a.envList(p.set.Environment, true, false)
		if !ok {
			p.sym.broken = true

			continue
		}

		p.sym.FileEnv = list
	}
}
