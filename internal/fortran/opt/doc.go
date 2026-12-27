// Package opt is the optimizer of the FORTRAN compiler. It implements the
// /OPTIMIZE qualifier, which is the default, between lowering (package ir)
// and the code generator (package codegen).
//
// The driver, package fortran, calls [Optimize] with all the routines of a
// source file. It also passes [Improve] to the code generator, which calls it
// for each routine after the instructions have been chosen. With /NOOPTIMIZE
// this package is not used. The package reports no errors to the user. It
// knows the FORTRAN rules about storage, but it does not know the syntax of the
// language.
//
// # The task of an optimizer
//
// An optimizer rewrites a program so that it executes fewer instructions, or
// refers to memory less, without changing what the program does. Deciding
// what the program does is the difficult part. Consider
//
//	   DO 10 I = 1, N
//	      A(I) = B(J)*C
//	10 CONTINUE
//
// B(J)*C appears to be the same on every iteration, so computing it once
// before the loop seems to be a gain. However, if N is 0 the loop never runs.
// If C then contained a reserved floating-point operand, the rewritten
// program would fault where the original did not. The value is also not the
// same on every iteration if A shares storage with J, B, or C. Each pass here
// must observe such rules.
//
// The main goal is fewer memory references. On a VAX, reading or writing
// memory usually costs more than an operation on registers, so a value that
// stays in a register is worth more than an instruction that is saved.
//
// # Background
//
// These terms appear in the comments of every pass:
//
//   - The control flow graph has the basic blocks of a routine as its nodes,
//     and an edge from each block to every block that can follow it.
//   - Block A dominates block B if every path from an entry of the routine to
//     B passes through A. A value that is computed in A is then available in
//     B, provided that nothing changes it. In the graph below, B1 dominates
//     every block, but B2 does not dominate B4, because the path through B3
//     avoids it.
//   - A natural loop is found from the graph, not from the DO statement. It
//     has a header, a block that dominates every block of the loop, and an
//     edge from inside the loop back to the header. A loop that a program
//     writes with GO TO is therefore treated in the same way.
//   - A preheader is a new block just before the header. Code that is moved
//     out of the loop goes there.
//   - A value is live at a point if some path from that point reads it before
//     anything replaces it. A store of a value that is not live is dead, and
//     can be removed.
//   - A web, or live range, is a set of stores into a variable together with
//     every read that can see them. A variable that is used for two unrelated
//     purposes has two webs.
//   - Register allocation decides which values are in registers. Two values
//     that are live at the same time cannot share one.
//   - Aliasing means that two names refer to the same storage. In FORTRAN
//     this results from EQUIVALENCE, COMMON, arguments, and pointers.
//
// The graph for the definition of dominance is the following:
//
//	   B1
//	  /  \
//	B2    B3
//	  \  /
//	   B4
//
// # Calls expanded in line
//
// Optimize works in two stages. The first looks at the routines of a file
// together. [Inline] (inline.go) replaces the call of a small procedure with
// a copy of the code of that procedure. This removes the cost of the call.
// More important, a variable that was passed by reference no longer needs an
// address, so it can stay in a register. The later passes see the caller and
// the copy as one routine.
//
// Two limits control the growth of the code: inlineSize for a procedure and
// inlineGrowth for a caller. Only procedures in the same source file can be
// expanded. Nothing is expanded when the program is compiled with the symbols
// of /DEBUG, because the debugger must be able to stop at a routine and step
// by calls. Each block of a copy records where it came from (ir.Inline), so
// that a traceback can still name the procedure.
//
// One pass, results, runs before the expansion ([BeforeInline]), because it
// recognizes a function by its call.
//
// # Passes
//
// The second stage runs a list of passes, [Passes], on each routine. A pass
// is a function that changes a routine in place. Each pass has a file whose
// opening comment teaches the technique on a small FORTRAN example. In order,
// the passes are:
//
//  1. do limits (dolimit.go) ends a DO loop by comparing its variable with
//     the limit, so that no separate count is needed.
//  2. one character (onechar.go) treats a string of one character as a byte.
//  3. temporaries (webs.go) separates the unrelated uses of a temporary.
//  4. results (results.go) builds the value of a function of a derived type
//     in the variable to which it is assigned, not in a temporary that is
//     then copied.
//  5. forward (forward.go) uses a stored value in place of a read, and
//     resolves branches whose condition is constant.
//  6. unreachable (unreachable.go) removes blocks that can no longer run.
//  7. temporaries again repeats step 3, because a branch that forward
//     resolved can separate two uses.
//  8. dead code (deadcode.go) removes stores that nothing reads.
//  9. loop elements (elements.go) keeps an array element in a temporary
//     during a loop, if its subscripts do not change in the loop. The
//     temporary can then receive a register.
//  10. ranges (ranges.go) determines the range of values that each integer can
//     have. A MOD by a power of two can then become a mask, and a test with
//     only one possible result becomes a jump.
//  11. moves (moves.go) copies a record or string a quadword at a time.
//  12. deferred indexes (deferred.go) reaches an element of an adjustable
//     array through its address in memory.
//  13. loop invariants (invariant.go) computes a value before the loop if it
//     is the same on every iteration.
//  14. common subexpressions (cse.go) computes a value once if a block
//     computes it several times.
//  15. call values (callvalues.go) uses the value of a function in R0, where
//     the call returned it.
//  16. webs (webs.go) gives each web of a variable a cell of its own.
//  17. registers (registers.go) assigns registers to values.
//  18. rotate (rotate.go) moves the test of a loop to its end, which saves a
//     branch on each iteration.
//
// The order matters, because each pass simplifies the work of later ones.
// Four constraints are the most important:
//
//   - do limits must see the loops as lowering wrote them. It uses
//     ir.CountedLoop, which other passes make obsolete.
//   - ranges and loop elements depend on the constants that forward finds. If
//     they change anything, they run forward, unreachable, temporaries, and
//     dead code again themselves.
//   - moves needs the constant lengths that forward produces.
//   - webs and registers follow every pass that recognizes a place by its
//     form in memory, because a value in a register no longer has that form.
//
// # Register allocation
//
// Six registers are available. Expressions use R0 to R5 within a statement,
// and a called routine can change R0 and R1. R6 to R11 survive a call,
// because the calling standard requires a routine to save the registers from
// R2 up that it uses.
//
// The allocator lists the candidates first: temporaries, variables during a
// loop, the addresses of arguments and arrays, and indexes that a loop
// increments (induction.go). The gain of a candidate is the number of memory
// references that it saves, and a reference counts ten times more for each
// loop that contains it. The candidates receive registers in order of gain.
//
// A register is not free. A routine saves and restores each register that it
// uses on every call, which is two memory references (saveCost). A register
// whose values gain no more than that is given up. A small procedure
// therefore often keeps its variables in memory.
//
// A variable in static storage must normally be up to date in memory when the
// routine returns, because VAX FORTRAN lets a subprogram find the value again
// on the next call. If no path reads the variable at the start of a later
// call before assigning it, the value cannot matter, and the variable can be
// in a register throughout. SAVE, STATIC, COMMON, VOLATILE, and an address
// that is passed elsewhere prevent this. deadcode.go defines the rule.
//
// # Analyses
//
// The facts that a pass needs come from the following files, which change
// nothing:
//
//   - graph.go builds the [Graph] of a routine, with its entries and
//     dominators. loops.go adds the natural loops. The algorithms are in
//     internal/flow, which the PL/I compiler also uses.
//   - places.go determines which bytes of storage an ir.Mem can refer to
//     ([Place]), and whether two places can overlap ([Conflict]).
//   - effects.go determines what a statement reads and writes, and what a
//     call can change ([Storage]). A local variable whose address has ever
//     been passed to anything can be changed by any call.
//   - walker.go visits the expressions and places in a routine.
//
// A Graph and a Storage describe a routine as it was when they were built. A
// pass that changes the routine must build new ones.
//
// # Instruction passes
//
// A second list, [CodePasses], works on instructions instead of the IR. Only
// at that point is the distance of a branch known. The two passes, peephole
// and branches, are in internal/macgen, because the PL/I compiler shares
// them. Package codegen supplies the facts about FORTRAN variables that they
// need.
//
// # Maintenance rules
//
//   - A pass can depend on nothing but a correct routine and the constraints
//     of order above. ir.Check runs after every pass, and a failure stops the
//     compiler with the name of the pass. An error is therefore found where
//     it was made.
//   - A pass must not introduce a fault on a path that had none.
//     Floating-point operations and division can fault, and /CHECK=OVERFLOW
//     makes integer operations fault also.
//   - Nothing that refers to a VOLATILE place can be removed, merged, or
//     moved.
//   - A dummy argument is assumed to share no storage with another dummy
//     argument or with a common block. A FORTRAN program that stores into
//     storage shared in this way is not valid. Fortran 90 pointers and
//     targets have rules of their own (places.go).
//   - A second run of the whole list must change nothing. TestPassesOnCorpus
//     verifies this.
//
// # Adding a pass
//
// Follow these steps to add a pass:
//
//  1. Measure first. Compile the kernels in testdata/opt206/kernels, and
//     determine what the pass could save. The directory
//     testdata/opt206/measure has the measuring tools.
//  2. Write the pass in a file of its own. Open the file with a comment that
//     shows a FORTRAN example before and after.
//  3. Add it to Passes, and state in the comment there why it has that
//     position.
//  4. Write tests of single routines, including the cases in which the pass
//     must do nothing.
//  5. Add a program to testdata/fortran that would print something different
//     if the pass broke the rules. The existing ones have names that start
//     with opt.
//  6. Run the tests below.
//
// An earlier experiment is worth knowing before you start. Extending common
// subexpressions across blocks saved only 0.03 percent of the instructions of
// FCALC, the largest sample program, when it was safe. In a bolder form it
// saved instructions at the cost of more memory references, and it took
// registers that other values needed more. The pass was not adopted. Its
// source is in testdata/opt206/measure/commonvalues.go.txt.
//
// # Testing
//
// The tests in this package examine what a pass does to small routines.
// TestPassesOnCorpus runs the passes on every routine in the test programs.
// TestGraphsOnCorpus compares the graph algorithms with the definitions,
// computed in a slow and simple way.
//
// The proof that the optimizer is right is in internal/console.
// TestFortranPrograms and TestFortran90Programs run every program of the
// corpus both with and without optimization, and the output must be the same.
// TestFortranOptimizerRandom does the same for programs that are generated at
// random. Its comment lists the environment variables that repeat a failure
// or run more programs.
//
// # Further reading
//
// Sections 16 and 41 of docs/FORTRAN-INTERNALS.md are a guided tour of the
// optimizer. In docs/planning, PHASE-84 - FORTRAN optimizer.md has the
// original decisions. PHASE-206 - FORTRAN performance.md has the
// measurements, the ideas that were tried and not adopted, and the work that
// remains, such as expansion across source files.
package opt
