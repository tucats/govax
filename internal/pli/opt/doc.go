// Package opt is the PL/I compiler's optimizer. It implements /OPTIMIZE,
// which is the default of the PLI command. The optimizer runs after lowering
// (internal/pli/ir) and before the code generator (internal/pli/codegen),
// and again on the instructions that the code generator chooses.
//
// The driver, internal/pli, calls [Optimize] with the whole program in its
// intermediate representation (IR). It passes [Improve] to the code
// generator, which calls it with the instructions of each routine. With
// /NOOPTIMIZE, neither function runs.
//
// The package knows the IR, the conventions of PLIGRTL (the PL/I run-time
// library), and which registers the code generator needs. It knows nothing
// of PL/I source text, and it reports no errors to the programmer.
//
// # The task of an optimizer
//
// An optimizer rewrites a program so that it does the same thing with less
// work. The goals here, in order, are fewer memory references and then fewer
// instructions. Take a loop:
//
//	DO I = 1 TO 100;
//	    S = S + A(I);
//	END;
//
// Without optimization, each iteration reads I and S from the stack frame and
// writes them back. With optimization, both variables stay in registers, and
// one AOBLEQ instruction adds 1 to I, compares it with 100, and branches.
//
// # Correctness
//
// "The same thing" is the difficult part. This procedure looks as though
// the address of TABLE(K) could be computed once, before the loop:
//
//	FILL: PROCEDURE(K);
//	    DECLARE K FIXED BINARY(31);
//	    DO J = 1 TO 3;
//	        TABLE(K) = TABLE(K) + J;
//	    END;
//	END FILL;
//
// K is a parameter, and a PL/I parameter is the storage of the caller
// (section 13.1.8.2 of the 1983 manual). A caller can pass TABLE(5) as K.
// Each store into TABLE(K) then changes K, and the next iteration uses another
// element. Every pass must respect these rules:
//
//   - A store through a parameter or a pointer can change any storage whose
//     address the program has given away.
//   - An ON-unit can read or change a variable whenever a condition is
//     raised. Its variables must be up to date at each such point.
//   - The optimized program raises the same conditions, in the same cases
//     and the same order. X + 5 - 3 does not become X + 2 unless X + 5 is
//     known to fit, because the program can have a FIXEDOVERFLOW ON-unit.
//     The arithmetic of a subscript is exempt, because a subscript is within
//     its bounds. Two evaluations of one expression can also become one.
//   - An AST routine can run between any two instructions. Storage that one
//     can reach never stays in a register.
//   - A store into a declared variable is never deleted. Only the stores
//     into temporaries that the compiler made can be.
//
// When a pass cannot prove that a change is safe, it does not make it.
//
// # Basic blocks, dominators, and loops
//
// The code of a routine is a list of basic blocks. A basic block is a run of
// statements that control enters only at the top and leaves only at the
// bottom. The blocks and the jumps between them form the control flow graph:
//
//	     B1: S = 0; I = 1
//	      |
//	      v
//	+--> B2: S = S + A(I); I = I + 1; if I <= 100 goto B2
//	|     |      |
//	+-----+      v
//	            B3: return
//
// Block X dominates block Y if every path from the entry to Y passes through
// X. A fact that X establishes is therefore known in Y, if nothing between
// them changes it. A loop is a jump back to a block that dominates the
// source of the jump. The graph algorithms are in internal/flow, which the
// FORTRAN optimizer shares, and graph.go applies them to the IR. A routine
// can have several entries: its first block, the prologue of each ENTRY
// statement, and each block that a GOTO in another routine or a LABEL value
// can reach.
//
// # Liveness, webs, and register allocation
//
// A value is live at a point if some path from that point reads it before
// anything replaces it. Two values that are live at the same time cannot
// share a register. The register allocator (registers.go) works from that:
//
//  1. It divides each variable into webs. A web is one independent life of
//     the variable, from the stores that set it to the reads that use them.
//     A variable that serves two separate loops has two webs, and each can
//     have its own register (webs.go).
//  2. It computes liveness, from the end of the routine to the start.
//  3. It builds the interference graph. The nodes are webs, and an edge
//     joins two webs that are live together.
//  4. It weighs each web by the memory references that a register saves. A
//     reference counts eight times as much for each loop around it.
//  5. It colors the graph. The colors are the registers R0 to R11, and no
//     two neighbors have the same color. A web that gets no color stays in
//     the stack frame. A web that is copied to another tries to share its
//     register, so that the copy disappears.
//
// VAX details complicate the coloring. The code generator computes
// expressions in R0 to R5, and character and packed decimal instructions
// change some of those registers. codegen.Survey tells the allocator what
// each statement needs. A called procedure can change R0 and R1. R2 to R11
// must be saved and restored by a procedure that uses them, so the allocator
// uses one only if the saving exceeds that cost. An 8-byte floating value
// takes two adjacent registers.
//
// # Analyses
//
// The passes ask a few shared analyses what is safe:
//
//   - places.go: whether two places in storage can overlap.
//   - effects.go: what each statement can read, change, or raise. [Summary]
//     holds the facts about the whole program, such as what each procedure
//     can touch. [Storage] applies them to one routine.
//   - confined.go: which procedures only read and store through a parameter,
//     and never keep its address. A variable that is passed only to such
//     procedures can live in a register between the calls. It is written to
//     its home in the frame before a call and read again after it.
//   - descriptors.go: which variable a descriptor in the frame describes at
//     each call.
//   - ranges.go and flowranges.go: the interval that a value lies in.
//     After IF I > 0, for example, I is at least 1 in the THEN clause.
//   - webs.go: the separate lives of each variable.
//
// The Summary is computed again before each pass, because the pass before
// it can change the answers.
//
// # Map of the passes
//
// [Passes] lists the passes over the IR in the order they run, and
// [Optimize] runs them. Several passes run more than once, because one
// exposes work for another. Each file opens with a PL/I example and the code
// before and after the pass.
//
//  1. rotate (rotate.go) moves the test of a loop from its top to its
//     bottom, so that each iteration has one branch instead of two.
//  2. flatten (flatten.go) turns the tests inside a statement or a condition
//     into blocks and branches, so that later passes see every path.
//  3. ConstantSets (constsets.go) finds each STATIC string that nothing
//     changes and that TRANSLATE, SEARCH, or VERIFY uses. It builds the
//     table for the function during compilation.
//  4. Inline (inline.go) replaces a call of a small procedure, or of a
//     procedure with a single call, with the body of the procedure.
//  5. words (words.go) widens a FIXED BINARY(15) or FIXED BINARY(7) variable
//     to a longword, so that a register can hold it.
//  6. forward (forward.go, direct.go, deadcode.go) carries constants and
//     copies from the store to the reads. It also settles branches, and it
//     deletes unreachable blocks and unused temporaries.
//  7. simplify (simplify.go) computes constant arithmetic, combines the
//     constants of a sum, moves the constant part of a subscript into the
//     displacement, and settles tests by the ranges of their operands.
//  8. linkage (linkage.go) reads parameters straight from the argument list,
//     drops a static link that nothing reads, and returns a longword in R0.
//  9. moves (moves.go) copies a short string or structure with MOVQ and
//     MOVL, which change no register, in place of MOVC3.
//  10. common subexpressions (cse.go) computes a value once that one block
//     computes several times. The value goes into a temporary, $Cn.
//  11. common values (commonvalues.go) does the same across blocks, for a
//     value that is available on every path. Its temporaries are $Gn.
//  12. loop invariants (invariant.go) moves a value that no iteration changes to
//     a block before the loop. Its temporaries are $Hn.
//  13. strength reduction (strength.go) replaces a multiplication in a
//     subscript with a temporary, $Sn, that is incremented with the loop.
//  14. loop elements (elements.go) holds one array element, such as C(I, J)
//     in a loop over K, in a temporary, $Ln, for the whole loop.
//  15. registers (registers.go) assigns registers to webs.
//
// ConstantSets and Inline work on the whole program instead of one routine,
// so they are not in the list. Optimize calls them after flatten.
//
// [CodePasses] lists the passes over instructions (macgen.Code). They run
// after code generation, because only then are the instructions and the
// distances between them known:
//
//   - peephole (macgen.Peephole) improves short runs of instructions.
//   - tests (tests.go) removes a TSTx whose answer is already in the
//     condition codes. PL/I alone uses this pass.
//   - branches (macgen.Branches) shortens each branch that is near enough
//     to its target.
//
// macgen's passes serve the FORTRAN compiler also. A change to one of them
// changes the output of both compilers.
//
// unshare.go and rewrite.go are support code. The passes edit value trees in
// place, so no two statements can hold the same node. unshare copies any
// node that is shared. The rewriter visits the values and places that a
// statement reads.
//
// # Inline expansion
//
// Inline expands the innermost calls first. Constants in inline.go set the
// limits on the size of a callee and of the caller that receives it. It
// refuses a procedure whose own frame matters, such as one that has ON
// statements or ENTRY statements, one that is recursive, or one that jumps to
// a label outside itself. The refusal and examine functions list all
// the reasons.
//
// A traceback must still name the procedure that was expanded. The IR marks
// expanded blocks (ir.Inline), the code generator writes labels for them,
// and internal/dbgsym reads those labels from the image.
//
// # Compilation with /DEBUG
//
// The debugger is told one place for each variable. When the program has
// debug symbols, the optimizer therefore keeps each declared variable in one
// place for the whole routine. It also expands no procedure and holds no
// array element in a temporary.
//
// # Checks
//
// ir.Check runs after every IR pass, and Code.Check runs after every code
// pass. A pass that breaks a routine causes a panic that names the pass. The
// driver reports the panic as the fatal message COMPILERBUG. These checks
// find a malformed routine, but they cannot find a routine that is well
// formed and wrong. Only the tests below can do that.
//
// # New passes
//
// To add a pass:
//
//  1. Write it in a file of its own. Open the file with a PL/I example, the
//     code before and after, and the conditions under which it is correct.
//  2. Ask Storage and Effects what a statement can touch. Do not decide it
//     from the form of the statement.
//  3. Add an entry to Passes or CodePasses, and describe it in the comment
//     there and in the map above.
//  4. Add a unit test of small routines. Include cases in which the pass
//     must do nothing.
//  5. Run the corpus and the random programs, and measure the kernels.
//  6. Rebuild the committed images that are written in PL/I, with go
//     generate, because their code changes. The internal/pli documentation
//     lists them.
//
// # Testing
//
// The tests of this package examine what each pass does to small routines.
// TestAnalysesOnCorpus applies the analyses to real programs. TestBoundsHold
// compares the instruction lengths that the branch pass assumes with the
// lengths that MACRO assembles. TestOptimizeChecksEachPass and
// TestImproveChecksEachPass verify that a broken pass is caught.
//
// The strongest tests are in internal/console. TestPLIPrograms runs each
// program of testdata/pli with and without /OPTIMIZE, and the output must be
// the same. TestPLIOptimizerRandom does so with generated programs. Set
// GOVAX_PLI_RANDOM to the number of programs and GOVAX_PLI_SEED to the first
// seed.
//
// The kernels in testdata/opt131 and testdata/opt205 measure instructions
// and memory references. The README.md of testdata/opt205 describes the
// measuring build.
//
// # Limits
//
// The optimizer sees one compilation at a time. A call to a procedure in
// another module is never expanded, and is assumed to touch everything that
// it could reach.
//
// # Further reading
//
// Section 15 of docs/PLI-INTERNALS.md follows examples through the passes.
// The design decisions are in docs/planning/PHASE-131 - PLI optimizer.md and
// docs/planning/PHASE-205 - PLI performance.md. internal/fortran/opt is the
// corresponding package of the FORTRAN compiler.
package opt
