package sysdef

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// The system service modules (the 1983 manual's B.1 and B.2, the User's
// Guide's 19.1 to 19.3; docs/planning/PHASE-130 - PLI and VMS.md, A.5).
//
// Each service has a module of its own name, SYS$ASSIGN for $ASSIGN,
// declaring it an external entry with a parameter descriptor for each of
// its arguments, returning FIXED BINARY(31), as the manuals print:
//
//	/* SYS$ASSIGN: govax's declaration of the system service */
//	declare sys$assign external entry (
//	    char(*),                /* devnam */
//	    fixed bin(15),          /* chan */
//	    fixed bin(31) value,    /* [acmode] */
//	    char(*),                /* [mbxnam] */
//	    bit(32) aligned value)  /* [flags] */
//	    options(variable) returns(fixed bin(31));
//
// A comment names each argument as VSI's format line does, in brackets
// if it may be omitted. A service with an argument that may be omitted is
// OPTIONS(VARIABLE), so a call may leave it out between commas (B.2.3);
// one without (SYS$BINTIM, SYS$CLREF, as the manuals print them) isn't,
// so a call with too few arguments is an error when it compiles.
//
// The arguments come from generatedServices (services_generated.go, made
// by gen from VSI's System Services Reference Manual, cut to govax's
// MACRO library's $name_S macros), then serviceOverrides: services VSI
// no longer documents, and descriptors the manuals print otherwise.
// descriptorFor turns each argument's usage, type, access, and mechanism
// into a descriptor by the manuals' Tables B-1 and B-2.

// serviceIncludes are the definition modules a service's module includes
// after its declaration, as the User's Guide's Table 19-3 lists them
// ("Included in"), so that a program using the service has the item
// codes or masks it takes. The table names no others: SYS$QIO doesn't
// include $IODEF, the User's Guide's 19-6 and 20-2 declaring IO$_ names
// GLOBALREF after %INCLUDE SYS$QIO, which a %REPLACE of them would break.
// The W forms, which VMS added later, include what their services do.
var serviceIncludes = map[string][]string{
	"SYS$GETJPI":  {"$JPIDEF"},
	"SYS$GETJPIW": {"$JPIDEF"},
	"SYS$SNDOPR":  {"$OPCDEF"},
	"SYS$CREPRC":  {"$PQLDEF", "$PRVDEF"},
	"SYS$SETPRV":  {"$PRVDEF"},
	"SYS$CRMPSC":  {"$SECDEF"},
	"SYS$MGBLSC":  {"$SECDEF"},
	"SYS$DGBLSC":  {"$SECDEF"},
}

// ServiceArg is one argument of a system service, as VSI's System
// Services Reference Manual describes it: its name as the service's
// format line writes it, its OpenVMS usage, type, access, and mechanism,
// whether it may be omitted, and whether it stands for a run of them
// ([p1]...[pn]). Descriptor, when set (an override), is its PL/I
// parameter descriptor, in place of the one descriptorFor would give.
type ServiceArg struct {
	Name, Usage, Type, Access, Mechanism string
	Optional, Repeats                    bool
	Descriptor                           string
}

// Service is a system service: its name (SYS$ASSIGN) and its arguments.
type Service struct {
	Name string
	Args []ServiceArg
}

// rmsArgs are an RMS service's arguments (the VAX-11 RMS Reference
// Manual's 8.1, and govax's MACRO library's $OPEN and the rest): the
// control block, by reference, and the error and success completion
// routines, each a procedure's address.
func rmsArgs(block string) []ServiceArg {
	return []ServiceArg{
		{Name: block, Usage: block, Type: "longword (unsigned)", Access: "modify", Mechanism: "by reference"},
		{Name: "err", Usage: "ast_procedure", Type: "procedure value", Access: "call without stack unwinding", Mechanism: "by reference", Optional: true},
		{Name: "suc", Usage: "ast_procedure", Type: "procedure value", Access: "call without stack unwinding", Mechanism: "by reference", Optional: true},
	}
}

// serviceOverrides are the services VSI's text doesn't describe and the
// arguments the manuals print otherwise. Each replaces the generated
// service of its name, if there is one.
func serviceOverrides() []Service {
	byName := map[string]Service{}

	for _, s := range generatedServices {
		byName[s.Name] = s
	}

	// with returns a generated service with the named arguments'
	// descriptors set.
	with := func(name string, descriptors map[string]string) Service {
		s := byName[name]
		s.Args = slices.Clone(s.Args)

		for i := range s.Args {
			if d, ok := descriptors[s.Args[i].Name]; ok {
				s.Args[i].Descriptor = d
			}
		}

		return s
	}

	list := []Service{
		// The logical name services of VMS's version 3, which VMS still
		// had in 7.3 but VSI no longer documents. $TRNLOG is as the 1983
		// manual's B.4.1 prints its module; $CRELOG and $DELLOG are
		// govax's, with the arguments of govax's $CRELOG_S and $DELLOG_S
		// macros and the table flag and access mode by value, as
		// $TRNLOG's search disable mask is.
		{Name: "SYS$TRNLOG", Args: []ServiceArg{
			{Name: "lognam", Descriptor: "char(*)"},
			{Name: "rsllen", Descriptor: "fixed bin(15)", Optional: true},
			{Name: "rslbuf", Descriptor: "char(*)"},
			{Name: "table", Descriptor: "fixed bin(7)", Optional: true},
			{Name: "acmode", Descriptor: "fixed bin(7)", Optional: true},
			{Name: "dsbmsk", Descriptor: "fixed bin(31) value", Optional: true},
		}},
		{Name: "SYS$CRELOG", Args: []ServiceArg{
			{Name: "tblflg", Descriptor: "fixed bin(31) value", Optional: true},
			{Name: "lognam", Descriptor: "char(*)"},
			{Name: "eqlnam", Descriptor: "char(*)"},
			{Name: "acmode", Descriptor: "fixed bin(31) value", Optional: true},
		}},
		{Name: "SYS$DELLOG", Args: []ServiceArg{
			{Name: "tblflg", Descriptor: "fixed bin(31) value", Optional: true},
			{Name: "lognam", Descriptor: "char(*)", Optional: true},
			{Name: "acmode", Descriptor: "fixed bin(31) value", Optional: true},
		}},

		// $CANWAK, which VSI's text leaves out: the VMS 5.0 System
		// Services Reference Manual's arguments.
		{Name: "SYS$CANWAK", Args: []ServiceArg{
			{Name: "pidadr", Usage: "process_id", Type: "longword (unsigned)", Access: "modify", Mechanism: "by reference", Optional: true},
			{Name: "prcnam", Usage: "process_name", Type: "character-coded text string", Access: "read only", Mechanism: "by descriptor-fixed-length string descriptor", Optional: true},
		}},

		// The User's Guide's 19-5 and the 1983 manual's B.4.2.2 print
		// $SETIMR's request identification as FIXED BINARY(31) VALUE,
		// and 19-2 $CREMBX's protection mask as BIT(32) ALIGNED VALUE.
		with("SYS$SETIMR", map[string]string{"reqidt": "fixed bin(31) value"}),
		with("SYS$CANTIM", map[string]string{"reqidt": "fixed bin(31) value"}), // as $SETIMR's
		with("SYS$CREMBX", map[string]string{"promsk": "bit(32) aligned value"}),

		// Arguments whose block VSI's text garbles: $CLRCLUEVT's access
		// mode, by value as every service's is, and $CREPRC's reserved
		// item list.
		with("SYS$CLRCLUEVT", map[string]string{"acmode": "fixed bin(31) value"}),
		with("SYS$CREPRC", map[string]string{"itmlst": "any"}),
	}

	for _, name := range []string{"CLOSE", "CREATE", "DISPLAY", "ENTER", "ERASE", "EXTEND", "OPEN", "PARSE", "REMOVE", "SEARCH"} {
		list = append(list, Service{Name: "SYS$" + name, Args: rmsArgs("fab")})
	}

	for _, name := range []string{"CONNECT", "DELETE", "DISCONNECT", "FIND", "FLUSH", "FREE", "GET", "NXTVOL", "PUT", "READ", "RELEASE", "REWIND", "SPACE", "TRUNCATE", "UPDATE", "WRITE"} {
		list = append(list, Service{Name: "SYS$" + name, Args: rmsArgs("rab")})
	}

	rename := rmsArgs("oldfab")
	rename = append(rename, ServiceArg{Name: "newfab", Usage: "fab", Type: "longword (unsigned)", Access: "modify", Mechanism: "by reference", Optional: true})
	list = append(list,
		Service{Name: "SYS$RENAME", Args: rename},
		Service{Name: "SYS$WAIT", Args: rmsArgs("rab")[:1]})

	return list
}

// Services returns every service a module declares, sorted by name: the
// generated table with the overrides in place.
func Services() []Service {
	byName := map[string]Service{}

	for _, s := range generatedServices {
		byName[s.Name] = s
	}

	for _, s := range serviceOverrides() {
		byName[s.Name] = s
	}

	list := make([]Service, 0, len(byName))
	for _, s := range byName {
		list = append(list, s)
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })

	return list
}

// mechanism is an argument's mechanism without VSI's notes of address
// size and platform: "by reference", "by value", "by descriptor...".
func mechanism(a ServiceArg) string {
	m := strings.ToLower(a.Mechanism)
	for _, note := range []string{"32- or 64-bit ", "64-bit ", " (alpha and ia-64)", " (alpha)"} {
		m = strings.ReplaceAll(m, note, "")
	}

	return m
}

// byReferenceANY are the usages of longwords passed by reference that are
// the first of a structure or a list, not a longword the service reads or
// writes alone: ANY, which takes a structure or an array.
var byReferenceANY = []string{
	"item_list", "arg_list", "block", "vector_", "cntrlblk", "fab", "rab",
}

// descriptorFor is an argument's PL/I parameter descriptor, by the 1983
// manual's Tables B-1 and B-2 (B.2.2) and B.2.1's rules: an input that fits
// in 32 bits by immediate value, a character string by descriptor, and
// anything else by reference.
//
//	by value, an address                 POINTER VALUE
//	by value, a mask                     BIT(32) ALIGNED VALUE
//	by value, an AST parameter           ANY VALUE
//	by value, anything else              FIXED BINARY(31) VALUE
//	a procedure (an AST routine, ...)    ENTRY VALUE
//	by descriptor, a character string    CHARACTER(*)
//	by descriptor, anything else         ANY
//	an address range (inadr, retadr)     (2) FIXED BINARY(31)
//	a time, a quadword mask              BIT(64) ALIGNED
//	a longword mask by reference         BIT(32) ALIGNED
//	an address by reference              POINTER
//	an array by reference                ANY
//	F_floating, D_floating by reference  FLOAT BINARY(24), (53)
//	by reference, a word                 FIXED BINARY(15)
//	by reference, a byte                 FIXED BINARY(7)
//	by reference, a longword             FIXED BINARY(31)
//	by reference, anything else          ANY
//
// (The rows for an AST parameter, a procedure, the buffers ANY takes, and
// a mask by reference, as the User's Guide's 14.3 declares $READEF's
// state, are the manuals' own; VSI's usages put each argument in its row.)
func descriptorFor(a ServiceArg) string {
	if a.Descriptor != "" {
		return a.Descriptor
	}

	usage, typ, mech := strings.ToLower(a.Usage), strings.ToLower(a.Type), mechanism(a)

	switch {
	case strings.Contains(typ, "procedure"):
		return "entry value"
	case usage == "varying_arg" && mech == "unspecified":
		return "any value" // LIB$SYS_FAO's directive arguments, as $FAO's
	case strings.HasPrefix(mech, "by value"):
		switch {
		case usage == "address" || typ == "address" || strings.HasSuffix(a.Name, "-address"):
			return "pointer value" // LIB$EXTV's base-address, a longword by VSI's usage
		case usage == "mask_longword" || typ == "mask_longword":
			return "bit(32) aligned value"
		case usage == "user_arg" || usage == "user_parm" || usage == "varying_arg":
			return "any value"
		}

		return "fixed bin(31) value"
	case strings.HasPrefix(mech, "by descriptor") && textual(a):
		return "char(*)"
	case strings.HasPrefix(mech, "by descriptor"):
		return "any" // the program passes DESCRIPTOR(x)
	case usage == "address_range":
		return "(2) fixed bin(31)"
	case usage == "date_time" || usage == "mask_quadword" || usage == "mask_privileges":
		return "bit(64) aligned"
	case usage == "mask_longword":
		return "bit(32) aligned"
	case usage == "address" && strings.HasPrefix(mech, "by reference"):
		return "pointer"
	case strings.Contains(mech, "array"):
		return "any"
	case typ == "f_floating":
		return "float bin(24)"
	case typ == "d_floating":
		return "float bin(53)"
	}

	for _, u := range byReferenceANY {
		if strings.Contains(usage, u) {
			return "any"
		}
	}

	switch {
	case strings.HasPrefix(typ, "word"):
		return "fixed bin(15)"
	case strings.HasPrefix(typ, "byte"):
		return "fixed bin(7)"
	case strings.HasPrefix(typ, "longword"):
		return "fixed bin(31)"
	}

	return "any"
}

// textual reports whether an argument passed by descriptor is a
// character string (a name, a time, text), not a number or a buffer of
// another type, which ANY with the DESCRIPTOR built-in passes.
func textual(a ServiceArg) bool {
	t := strings.ToLower(a.Type + " " + a.Usage)

	return strings.Contains(t, "char") || strings.Contains(t, "text") || strings.Contains(t, "string") ||
		strings.Contains(t, "_name") || strings.Contains(t, "byte stream")
}

// isP reports whether an argument is one of the trailing P1 to Pn of
// $QIO and $FAO, which a format line writes [p1] ,[p2] ... or
// [p1]...[pn].
func isP(a ServiceArg) bool {
	return len(a.Name) == 2 && a.Name[0] == 'p' && a.Name[1] >= '1' && a.Name[1] <= '9'
}

// serviceDescriptors are a service's descriptors and their comments, in
// order. Trailing P1 to Pn are one descriptor, ANY VALUE, which
// OPTIONS(VARIABLE) uses for each of them (the User's Guide's 14.5.1), or
// none if the descriptor before them is already ANY VALUE ($QIO's AST
// parameter, as the User's Guide's 19-6 prints SYS$QIO).
func serviceDescriptors(s Service) (descriptors, comments []string) {
	for _, a := range s.Args {
		if isP(a) {
			if len(descriptors) == 0 || descriptors[len(descriptors)-1] != "any value" {
				descriptors = append(descriptors, "any value")
				comments = append(comments, "[p1]...[pn]")
			} else {
				comments[len(comments)-1] += ", and [p1]...[pn]"
			}

			break // the rest are P2 to Pn
		}

		comment := a.Name
		if a.Optional {
			comment = "[" + comment + "]"
		}

		descriptors = append(descriptors, descriptorFor(a))
		comments = append(comments, comment)
	}

	return descriptors, comments
}

// serviceLines is a service's module.
func serviceLines(s Service) []string {
	descriptors, comments := serviceDescriptors(s)
	name := strings.ToLower(s.Name)

	lines := []string{"/* " + s.Name + ": govax's declaration of the system service */"}

	variable := slices.ContainsFunc(s.Args, func(a ServiceArg) bool { return a.Optional || a.Repeats })

	tail := "    returns(fixed bin(31));"
	if variable {
		tail = "    options(variable) returns(fixed bin(31));"
	}

	if len(descriptors) == 0 {
		lines = append(lines, "declare "+name+" external entry", tail)
	} else {
		lines = append(lines, "declare "+name+" external entry (")

		for i, d := range descriptors {
			end := ","
			if i == len(descriptors)-1 {
				end = ")"
			}

			lines = append(lines, fmt.Sprintf("    %-24s/* %s */", d+end, comments[i]))
		}

		lines = append(lines, tail)
	}

	for _, inc := range serviceIncludes[s.Name] {
		lines = append(lines, "%include "+inc+";")
	}

	return lines
}
