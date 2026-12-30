package sysdef

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// The run-time library routine modules (docs/planning/PHASE-130 - PLI and
// VMS.md, A.6). The manuals give PL/I no modules for LIB$ routines; govax
// does, as FORTRAN's FORSYSDEF does not: a module per LIB$ routine
// govax's LIBRTL provides, LIB$GET_INPUT declaring LIB$GET_INPUT, made as
// the service modules are (services.go), from generatedRoutines
// (routines_generated.go, which gen makes from VSI's OpenVMS RTL Library
// (LIB$) Manual) by the same descriptors:
//
//	/* LIB$GET_INPUT: govax's declaration of the run-time library routine */
//	declare lib$get_input external entry (
//	    char(*),                /* resultant-string */
//	    char(*),                /* [prompt-string] */
//	    fixed bin(15))          /* [resultant-length] */
//	    options(variable) returns(fixed bin(31));
//
// What a routine returns gives its RETURNS: a condition value or another
// longword FIXED BINARY(31); a procedure value or an address
// (LIB$ESTABLISH's and LIB$REVERT's old handler) POINTER, since a PL/I
// ENTRY value is two longwords and R0 holds one; nothing (LIB$SIGNAL,
// LIB$STOP, LIB$MOVC3) no RETURNS, so that the routine is CALLed. Most
// of LIB$'s inputs go by reference, so a constant argument is passed as a
// dummy (the User's Guide's 14.3), and LIB$ reads a zero address as an
// argument omitted.

// Routine is a LIB$ routine: its name, what it returns (a Usage of "" for
// nothing: LIB$SIGNAL, LIB$STOP), and its arguments.
type Routine struct {
	Name    string
	Returns ServiceArg
	Args    []ServiceArg
}

// routineOverrides are the routines' arguments whose blocks VSI's LIB$
// text leaves blank or garbles, from the argument's own description:
// "the address of an unsigned longword", "the address of a word", "the
// address of a character string"; and LIB$EDIV's quotient and
// remainder, which it marks written by value, an output's impossible
// mechanism.
var routineOverrides = map[string]map[string]string{
	"LIB$ASN_WTH_MBX":             {"maximum-message-size": "fixed bin(31)"},
	"LIB$CVTF_FROM_INTERNAL_TIME": {"operation": "fixed bin(31)"},
	"LIB$CVT_DTB":                 {"numeric-string": "any"},
	"LIB$CVT_HTB":                 {"numeric-string": "any"},
	"LIB$CVT_OTB":                 {"numeric-string": "any"},
	"LIB$DEC_OVER":                {"new-setting": "fixed bin(31)"},
	"LIB$EDIV":                    {"longword-integer-quotient": "fixed bin(31)", "remainder": "fixed bin(31)"},
	"LIB$FORMAT_SOGW_PROT":        {"protection-mask": "fixed bin(15)"},
}

// Routines returns every LIB$ routine a module declares, the overrides in
// place, and govax's HFS$ routines (hfs.go) and JSON$ routines (json.go),
// sorted by name.
func Routines() []Routine {
	list := make([]Routine, 0, len(generatedRoutines)+len(hfsRoutines)+len(jsonRoutines))

	for _, r := range generatedRoutines {
		if over, ok := routineOverrides[r.Name]; ok {
			r.Args = slices.Clone(r.Args)

			for i := range r.Args {
				if d, found := over[r.Args[i].Name]; found {
					r.Args[i].Descriptor = d
				}
			}
		}

		list = append(list, r)
	}

	list = append(list, hfsRoutines...)
	list = append(list, jsonRoutines...)

	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })

	return list
}

// returnsFor is a routine's RETURNS descriptor, "" for none.
func returnsFor(r Routine) string {
	usage, typ := strings.ToLower(r.Returns.Usage), strings.ToLower(r.Returns.Type)

	switch {
	case usage == "":
		return ""
	case strings.Contains(typ, "procedure") || usage == "address" || usage == "routine":
		return "pointer"
	}

	return "fixed bin(31)"
}

// routineLines is a routine's module.
func routineLines(r Routine) []string {
	descriptors, comments := serviceDescriptors(Service{Name: r.Name, Args: r.Args})
	name := strings.ToLower(r.Name)

	lines := []string{"/* " + r.Name + ": govax's declaration of the run-time library routine */"}

	var tail []string

	if slices.ContainsFunc(r.Args, func(a ServiceArg) bool { return a.Optional || a.Repeats }) {
		tail = append(tail, "options(variable)")
	}

	if d := returnsFor(r); d != "" {
		tail = append(tail, "returns("+d+")")
	}

	end := ";"
	if len(tail) > 0 {
		end = ""
	}

	if len(descriptors) == 0 {
		lines = append(lines, "declare "+name+" external entry"+end)
	} else {
		lines = append(lines, "declare "+name+" external entry (")

		for i, d := range descriptors {
			closing := ","
			if i == len(descriptors)-1 {
				closing = ")" + end
			}

			lines = append(lines, fmt.Sprintf("    %-24s/* %s */", d+closing, comments[i]))
		}
	}

	if len(tail) > 0 {
		lines = append(lines, "    "+strings.Join(tail, " ")+";")
	}

	return lines
}
