package macgen

import "strconv"

// MaxSymbol is the longest symbol MACRO-32 takes: 31 characters.
const MaxSymbol = 31

// Names makes the MACRO symbols of one module by the rule both of govax's
// compilers share (PHASE-74's Decision 10, PHASE-119's Decision 9).
// Everything a routine owns is named by a prefix (the routine's name), a
// period, and its own name: SQUARES.I for the variable I, SQUARES.L10 for a
// statement label. MACRO allows a period in a symbol and neither FORTRAN's
// names nor PL/I's can hold one, so these never collide with a routine's
// entry point (a global symbol, its name in the program) or with each
// other, and someone debugging the program can EXAMINE SQUARES.I.
//
// A symbol that would pass MACRO's 31 characters gets a numbered form,
// counted through the module so it is unique: as much of the prefix as
// fits, then .$N and the number (A_VERY_LONG_ROUTINE_NAME.$N1). A
// compiler's storage map lists the numbered forms (RoutineNames.Long).
//
// The zero value is ready to use.
type Names struct {
	long int

	// prefixes are each prefix's names, made once.
	prefixes map[string]*RoutineNames
}

// RoutineNames are the symbols of one prefix: one routine's.
type RoutineNames struct {
	n      *Names
	prefix string

	// made are the symbols made so far, by name; long are the names given
	// numbered forms, in the order made.
	made map[string]string
	long []string
}

// Routine is the namer of the symbols whose prefix is name, made on first
// use and the same one after.
func (n *Names) Routine(name string) *RoutineNames {
	if r := n.prefixes[name]; r != nil {
		return r
	}

	if n.prefixes == nil {
		n.prefixes = map[string]*RoutineNames{}
	}

	r := &RoutineNames{n: n, prefix: name, made: map[string]string{}}
	n.prefixes[name] = r

	return r
}

// Prefix is the prefix the routine's symbols start with.
func (r *RoutineNames) Prefix() string {
	return r.prefix
}

// Symbol is the MACRO symbol for one of the routine's names: a variable, an
// argument, a compiler's cell, a datum, or a label.
func (r *RoutineNames) Symbol(name string) string {
	if s, ok := r.made[name]; ok {
		return s
	}

	s := r.prefix + "." + name
	if len(s) > MaxSymbol {
		r.n.long++
		suffix := ".$N" + strconv.Itoa(r.n.long)
		s = r.prefix[:min(len(r.prefix), MaxSymbol-len(suffix))] + suffix
		r.long = append(r.long, name)
	}

	r.made[name] = s

	return s
}

// Long are the names given numbered forms so far, in the order made.
func (r *RoutineNames) Long() []string {
	return r.long
}
