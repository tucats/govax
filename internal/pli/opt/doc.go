// Package opt is the PL/I compiler's optimizer: what /OPTIMIZE adds between
// lowering and the code generator (docs/planning/PHASE-131 - PLI
// optimizer.md).
//
// # What an optimizer may do
//
// An optimizer rewrites a program so that it runs in fewer instructions, or
// touches memory less, without changing what the program does. "What the
// program does" is the whole difficulty, and PL/I makes it harder than
// FORTRAN does. Take
//
//	FILL: PROCEDURE(K);
//	    DECLARE K FIXED BINARY(31);
//	    DO J = 1 TO 3;
//	        TABLE(K) = TABLE(K) + J;
//	    END;
//	END FILL;
//
// TABLE(K)'s address looks the same on every trip, so computing it once
// before the loop looks like a free gain. But K is a parameter, which in
// PL/I is the caller's own storage (the 1983 manual's 13.1.8.2), and a
// caller may pass TABLE(5) itself as K: then each store into TABLE(K)
// changes K, and the next trip's element is another. An ON-unit may read a
// variable whenever a condition is raised, so a value kept in a register
// must be written back before anything that can raise one. Each pass here
// has to know such rules, and the phase doc's Decisions list them.
//
// # Passes
//
// The optimizer is a list of passes, Passes, run in order on each routine
// of the IR (package ir). A pass changes the routine in place and needs
// nothing from the pass before it but a correct routine, which is why
// ir.Check runs after each one: a pass that breaks a routine is named at
// once, rather than being found later as a program that prints the wrong
// thing.
//
// A second list, CodePasses, works on a routine's instructions rather than
// its IR, once the code generator has chosen them and before they are
// written (macgen.Code): that is the only place to ask how far a branch
// goes. internal/macgen's passes are these, shared with the FORTRAN
// compiler. The code generator calls them through Improve, and Code.Check
// runs after each.
//
// # How it is tested
//
// A pass's own tests look at what it does to small routines. What says it
// is right is that every program of the corpus runs both ways, with
// /OPTIMIZE and /NOOPTIMIZE, and must print the same
// (internal/console/pliprograms_test.go). Without /OPTIMIZE this package
// isn't run at all, and the compiler's output is what it always was.
package opt
