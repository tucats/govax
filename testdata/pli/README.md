# The PL/I end-to-end programs

`docs/planning/PHASE-120 - PLI first light.md`'s subtask 9 (and
PHASE-119's Decision 20): each `name.pli` is a PL/I program and
`name.out` what running it prints at the terminal, followed by SHOW
SYMBOL's line for `$STATUS`. `TestPLIPrograms`
(`internal/console/pliprograms_test.go`) copies each source to a volume,
runs PLI, MACRO, LINK, and RUN on govax, checks that the first three said
nothing, and compares RUN's output with `name.out`. Every program runs
with paging off; those in `pliPagingPrograms` run with paging on too. The
programs run in shards of 16, each shard a process of its own, so no
subtest comes near the 30-second rule (`tools/testtimes`).

A program that converts between numbers, characters, and bits without a
conversion built-in has `name.msg`, the warnings PLI must give it (12.4.3:
ASSIGNCVT, INITCVT, NOTARITH, NOTBIT), worked by hand like the output; PLI must give exactly
those. Any other file here but this README and `.gitignore` (`name.inc`, a
file a program's `%INCLUDE` names) is copied to the volume beside the
programs before they run.

The expected output is worked by hand from the 1983 manual's rules and the
phase docs' choices (Phase 120's Part A: A.3.3's derived precisions, A.5's
LIST layout on the test terminal's 80 columns), never copied from a run:
there is no VAX-11 PL/I to check against. A program ended by a trap shows
VMS's catch-all message and traceback, whose layout is held to VMS's own
by `testdata/tb70` (the header line ends with a carriage return, as VMS's
does); its code addresses aren't compared, since they move whenever the
code generator changes. To add a program, add both files; this
directory's `.gitignore` keeps `*.out` from the repository's own rule.
Every program stays as later phases add theirs.

| Program | What it exercises |
| ------- | ----------------- |
| `squares.pli` | The first program: a title, then a controlled DO writing two FIXED BINARY(31) items a line (Phase 120) |
| `arith.pli` | FIXED BINARY arithmetic: precedence, division truncating toward zero, each result's derived precision and so its LIST width (BIN(15)+BIN(7) is 16, a constant's r), bytes and words, integer constants as FIXED DECIMAL of their digits, folded (Phase 120) |
| `loops.pli` | Every DO of the subset: TO, BY, a negative step, BY before TO, no passes, one pass, a limit and step evaluated once, DO WHILE, a labeled nest closed by `END OUTER`, the control variable afterwards; PUT LIST continuing a line until an item doesn't fit (Phase 120) |
| `chars.pli` | CHARACTER values: truncation and padding, INITIAL with a replication factor, comparisons with the shorter padded, ASCII order, multiple targets, a doubled apostrophe, trailing blanks of an item kept (Phase 120) |
| `logic.pli` | IF and ELSE IF chains, a dangling ELSE and `ELSE;`, every comparison operator, `&`, `\|`, and `^` with their precedence, and govax's short-circuit tests (12.3 allows them) stepping round a division by zero (Phase 120) |
| `euclid.pli` | Three small algorithms in the subset: greatest common divisors, the Collatz sequence, primes by trial division written five to a line by PUT LIST alone (Phase 120) |
| `incl.pli` | `%INCLUDE` of declarations from `incl.inc`, which includes `incltwo.inc` (Phase 120) |
| `stops.pli` | STOP inside nested loops, its open line written as the image ends (Phase 120) |
| `early.pli` | RETURN from the main procedure in a loop, the line PUT LIST built written at image exit (Phase 120) |
| `layout.pli` | LIST layout at its edges: items ending on and before a tab stop, items that just fit in 80 columns and don't, items longer than a line split, `PUT LIST(...) SKIP`, blank lines from SKIP and SKIP(3) (Phase 120) |
| `arrays.pli` | Arrays: lower bounds, two dimensions, elements by constant, computed, and subscripted subscripts, row-major PUT LIST of whole arrays, a whole array given a scalar, one of its own elements, and another array, a copy past MOVC3's 65,535 bytes (Phase 121) |
| `structs.pli` | Structures: members by qualified and partly qualified names, subscripts after any name of an array of structures' reference, LIKE, a union's members sharing storage, INITIAL members, whole structures assigned (to an identical one and from a scalar) and written, a member array given a scalar, and an unconnected array written a member at a time (Phase 121) |
| `initial.pli` | INITIAL lists: iteration factors (one around a parenthesized expression), `*`, values cut to their elements' length, arrays filled in row-major order, an array of structures' member given a run that crosses from one structure to the next, a factored declaration's value for each name; `%REPLACE` in bounds and values (Phase 121) |
| `statics.pli` | STATIC storage of every class: a READONLY table, STATIC arrays and a structure whose INITIAL values are in the image (`*` leaving an element zero), a variable declared outside the procedure and changed, an AUTOMATIC INITIAL list whose iteration factor is that variable, EXTERNAL, GLOBALDEF, and GLOBALDEF VALUE variables, VMS's `SS$_NORMAL` as a GLOBALREF VALUE, and a STATIC variable initialized to a VALUE symbol (Phase 121) |
| `stock.pli` | A stock report: a STATIC table of parts outside the procedure, an array of structures three levels deep with INITIAL values in the image, values worked out and the table sorted by exchanging whole structures through one declared identical (LIKE would copy the members' INITIAL lists too), a factored declaration nested in another, members qualified where an inner name hides them, a substructure given a scalar (Phase 121) |
| `calendar.pli` | Calendar arithmetic on initialized tables: READONLY day names with a lower bound of 0, a STATIC table of months as structures, Gauss's rule for the weekday a year begins on, leap years, each month's first weekday and a tally of them, a day of the year; `%REPLACE` for the year (Phase 121) |
| `ppfib.pli` | The manual's working example of a preprocessor procedure (20.2.3.18), as printed: a recursive procedure computing Fibonacci numbers while the program compiles, a preprocessor Y standing for each in a PUT statement, the program's own Y seen once it is deactivated (Phase 122) |
| `activate.pli` | 20.2.3.3's `%ACTIVATE` example as a program, 20.2.3.4's `%DEACTIVATE` example corrected (it is wrong as printed: the phase doc's A.12), and 20.2.3.18's procedure A1 invoked with no arguments from program text (Phase 122) |
| `prepgen.pli` | Conditional compilation and generated code: declarations chosen by a `%REPLACE` name, an include file (`prepdefs.inc`) guarded so it is read once (by `= '0'B`: the `^` of a `BIT(31)` holding `'1'B` is true), a table's assignments made by a recursive STATEMENT procedure, a STATEMENT procedure with keyword arguments in either order and with positional ones, program text from COPY, SUBSTR, TRANSLATE, and LENGTH, a BIT variable tested, and text passed over by `%IF` and by a forward `%GOTO` to a labeled null statement (Phase 122) |
| `overflow.pli` | FIXEDOVERFLOW before Phase 127's conditions: a store too big for a word traps, VMS's catch-all reports it, and the line already begun is written after it by the exit handler (Phase 120) |
| `decimal.pli` | FIXED DECIMAL at run time: each operator's derived precision and scale, and so its LIST width (A/B as DEC(31,27)); fractional digits truncated as a value is stored; comparisons of values of different scales; A.3.1.1's layouts (`-0.123000`, `  135.75`); a STATIC array and an AUTOMATIC one with iteration factors in INITIAL; a structure with a decimal member; a bill with tax (Phase 123) |
| `decovf.pli` | FIXEDOVERFLOW of FIXED DECIMAL: an ADDP4 into three digits traps with DV set, SS$_DECOVF, VMS's catch-all reports it (Phase 123) |
| `scaled.pli` | Scaled FIXED BINARY at run time: operands lined up by shifts, fractions truncated toward zero as a value is stored (`-1.6875` into FIXED BINARY(31) is `-1`), a capped product and quotients through a quadword, a negative scale, comparisons, arrays, STATIC and AUTOMATIC INITIAL, and LIST output through FIXED DECIMAL (FIXED BINARY(15,4)'s 1.6875 as `1.68`); worked with an independent model of A.4's and A.5's rules (Phase 123) |
| `binovf.pli` | FIXEDOVERFLOW of scaled FIXED BINARY: 1.5*1.5 as FIXED BINARY(31,31), whose EDIV back into a longword traps with IV set, SS$_INTOVF (Phase 123) |
| `floats.pli` | FLOAT in F_ and D_floating: each operation in its derived type's format, a shorter operand converted first (X+Y with X F and Y D), constants rounded once to the format they are used in (`X = 1/3E0` holds), comparisons, arrays, STATIC and AUTOMATIC INITIAL, an underflow that is zero without OPTIONS(UNDERFLOW), and LIST output by A.3.1.2 (` 3.3333334E-01`, FLOAT DECIMAL(1)'s ` 0.E+00`); worked with an independent model of VAX rounding and the layout (Phase 123) |
| `floovf.pli` | OVERFLOW: 1E38*10 in F_floating, the floating overflow fault, SS$_FLTOVF_F, reported by VMS's catch-all (Phase 123) |
| `flound.pli` | UNDERFLOW with OPTIONS(UNDERFLOW): the entry code sets FU, so 1E-30*1E-30 is the floating underflow fault, SS$_FLTUND_F (Phase 123) |
| `convert.pli` | Conversions when the program runs: FIXED BINARY and FIXED DECIMAL each way, scaled, with a negative scale, and into a word; FIXED to FLOAT rounded once (2**24+1 in F_floating is 2**24+2); FLOAT to FIXED truncated toward zero (-0.0099 is 0.00); mixed operands in arithmetic and comparisons; one value given to targets of three kinds; a FIXED DECIMAL subscript; FIXED DECIMAL and FLOAT through GOVAX$PLIRTL's PLIG$CVT_PF and PLIG$CVT_FP (Phase 123) |
| `doarith.pli` | A controlled DO's variable of every arithmetic type: FIXED DECIMAL by a scaled step, downward by a constant, scaled FIXED BINARY by a FLOAT step from a variable, a FLOAT variable to a limit held before the loop changes it, an integer to a FLOAT limit compared exactly, a start held because the limit reads the variable, a DO with no TO or BY (Phase 123) |
| `cvtovf.pli` | FIXEDOVERFLOW in a conversion: a FIXED BINARY value too large for FIXED DECIMAL(3), CVTLP's decimal overflow trap, SS$_DECOVF (Phase 123) |
| `bits.pli` | Bit strings: constants in bases 2 and 16, assignment padding with zeros and cutting, `^`, `&`, `\|`, and `\|\|` on strings held in a longword and on longer ones done by GOVAX$PLIRTL, comparisons of strings of different lengths, tests of any length, a comparison's value stored, SUBSTR read and written (one moved onto its own string from the end back), LENGTH, BIT(0), a packed array, unaligned members of a structure and an array of structures of them, STATIC and AUTOMATIC INITIAL, and PUT LIST of each; worked with an independent model of the LIST layout (Phase 124) |
| `powers.pli` | Exponentiation by IBM's special cases: FIXED DECIMAL and FIXED BINARY to a small unsigned integer constant as exact products (D**3 as DEC(17,6), a 30-digit E**2), past 31 digits, a power of 0, or a signed exponent FLOAT; FLOAT to an integer by OTS$POWRJ and OTS$POWDJ, keeping its type; I**J as FLOAT BINARY(31); a FLOAT exponent by OTS$POWRR and OTS$POWDD; right to left (`2**3**2` is 512), `-X**2` as -(X**2); constants folded as OTS$POWxJ computes; compound interest by multiplication, as a FLOAT power, and as an exact decimal one; worked with an independent model of VAX rounding (Phase 123) |
| `powund.pli` | A power with no value: 0 to the power -1, MTHRTL's MTH$_UNDEXP, reported by VMS's catch-all (Phase 123) |
| `builtin.pli` | The arithmetic and conversion built-ins: ABS, SIGN, MAX, MIN, MOD, FLOOR, CEIL, TRUNC, and ROUND of FIXED BINARY, FIXED DECIMAL, and FLOAT values, each with its own result type and so its LIST width (MIN of FIXED BINARY(15,4) and (15) is (19,4); MOD has its divisor's integral digits); MOD as FLOOR's remainder with the divisor's sign (`MOD(-7,3)` is 2), and MOD(x,0) as x; FLOOR and CEIL of negative decimals; ROUND half away from zero (2.45 to 2.5, -0.05 to -0.1); ADD, MULTIPLY, and DIVIDE with a precision given (DIVIDE(-7,3,15,3) in FIXED BINARY is -2.25, written -2.2); BINARY, DECIMAL, FIXED, and FLOAT with and without one; built-ins in a test; a bill rounded to the cent; worked with an independent model of A.9's types and the LIST layouts (Phase 123) |
| `mathfns.pli` | The mathematical built-ins in F_ and D_floating, each a call of the MTH$ routine of its name and format: square root, exponential, and logarithms of 2; pi as 4·ATAN(1), and SIN and COS of a sixth and a third of it; SIND, COSD, TAND, and TAN of 30; the inverse and hyperbolic functions of 0.5; ATAN and ATAND of two arguments in their derived type (the angle of (-1,-1) is -135 degrees); FIXED BINARY(31) and FIXED DECIMAL(7,2) arguments as FLOAT BINARY(31) (D_floating, 10 digits) and FLOAT DECIMAL(7); constants folded at their own precision (`ATAND(1E0, -1E0)` is FLOAT DECIMAL(1), written ` 1.E+02`); an array, a loop, and a test; every value worked by an independent model of the functions (Python's decimal module at 90 digits), VAX rounding, and the LIST layouts (Phase 123) |
| `mathneg.pli` | A square root of a negative number: MTHRTL's MTH$_SQUROONEG, a severe error, reported by VMS's catch-all, the image's status (Phase 123) |
| `ledger.pli` | Financial arithmetic in FIXED DECIMAL, end to end: a loan paid off month by month, its interest rounded to the cent by ROUND and its last payment cut to what is owed; savings compounded monthly at a rate DIVIDE truncates to eight places; an invoice's lines rounded and taxed; a refund rounded half away from zero; a bill split three ways (the last share 33.34); and IBM's 25+1/3 made to work, by DIVIDE's precision (` 25.3333`) and by whole numbers first ((25·3+1)/3 as DEC(31,26)); worked with an independent model of A.4's and A.9's types and the LIST layouts (Phase 123) |
| `onethird.pli` | IBM's 25+1/3 when the program runs: 1/D is FIXED DECIMAL(31,30), and 25 beside it needs a second integral digit FIXED DECIMAL(31,30) doesn't have, so the ADDP6 traps (FIXEDOVERFLOW, SS$_DECOVF), reported by VMS's catch-all (Phase 123) |
| `numeric.pli` | Numeric programs in F_ and D_floating, end to end: Newton's square root of 2 against SQRT, Simpson's rule for pi against 4·ATAN(1), e as the sum of 1/k! against EXP(1); 1E0/N, FLOAT DECIMAL(1) over FIXED BINARY(15), computed in F_floating though its target is D_floating (` 1.000000014901161E-01`); every operation worked by an independent model of VAX rounding, the functions by Python's decimal module (Phase 123) |
| `varying.pli` | CHARACTER VARYING: the current length after each assignment (8.3.2.2), a value cut to the maximum, a fixed string's blanks kept, a null string, `\|\|` of fixed and varying strings (one cut at the maximum), SUBSTR read with constant and computed positions and lengths and written as a pseudovariable (12.5's ISAAC NEWTON) in a scalar and an array element, LENGTH, comparisons padded with blanks, a string reversed a character at a time, STATIC and AUTOMATIC INITIAL (one value cut), an array and a structure of VARYING strings written by PUT LIST, several targets, and a string moved onto itself (Phase 124) |
| `strcvt.pli` | Numbers to characters and back (Appendix A): FIXED DECIMAL, scaled and negative, FIXED BINARY, scaled, and FLOAT converted by assignment (padded, cut, into VARYING) and by CHARACTER() with and without a length; constants folded when compiling; strings read as numbers with blanks, signs, points, and exponents, truncated to FIXED DECIMAL and FIXED BINARY targets and rounded to FLOAT; a null string; a string as an operand of `+` (FIXED DECIMAL(31,0)); STATIC and AUTOMATIC INITIAL; several targets of both kinds; with its warnings in `strcvt.msg` (Phase 124) |
| `cnverr.pli` | ERROR in a conversion: a string that isn't a number, GOVAX$PLIRTL's OTS$_INPCONERR until Phase 127, with GOVAX$PLIRTL's frame in the traceback (Phase 124) |
| `chrovf.pli` | FIXEDOVERFLOW converting to CHARACTER a FIXED BINARY(3) value past its converted precision, where PUT LIST widens the item instead (Phase 124) |
| `bitcvt.pli` | Conversions involving bit strings: numbers of each type to bits (IBM's lengths, 8.4.4's `'0001000000'B`, a value cut), bits to FIXED BINARY, FIXED DECIMAL, and FLOAT, a 40-bit string with leading zeros, a bit string as an operand of `+`, bits to characters and back, a character string compared with a bit string, tests of a number and of a character string (NOTBIT), BIT() with and without a length, CHARACTER() of bits, and several targets of both kinds; with its warnings in `bitcvt.msg` (Phase 124) |
| `bitovf.pli` | FIXEDOVERFLOW converting BIT(32) whose first bit is 1 to a number: GOVAX$PLIRTL's integer overflow trap (Phase 124) |
| `biterr.pli` | ERROR converting a character string with a blank to a bit string, OTS$_INPCONERR until Phase 127 (Phase 124) |
| `pictures.pli` | PICTURE: the manual's CREDIT, PRICE and BAD_PRICE, NUM and BAD_NUM, and VALP pictures edited (8.2.4.1, 8.2.4.4, 19.2), a STATIC INITIAL date, S, T, `*`, and Y, a picture's value as a number (to FIXED BINARY, FLOAT, and FIXED DECIMAL, in `+`, in a comparison, in ROUND), its characters (`||`, a comparison with a string, a CHARACTER target), VALID, PUT LIST, and several targets both ways; worked with package picture's rules by hand (Phase 124) |
| `picerr.pli` | ERROR editing a negative value into a picture without a sign, OTS$_OUTCONERR until Phase 127 (Phase 124) |
| `strfns.pli` | The string built-ins: COLLATE, HIGH and LOW of a constant and a computed length, COPY of characters and bits (constant, fixed, and computed counts), INDEX of characters and of bits, SEARCH, VERIFY, TRANSLATE with and without d (19.2's padding of c making every other character a blank), TRIM of one and three arguments (a null e), BOOL constant and computed, and CHARACTER and BIT of a computed length made on the stack (Phase 124) |
| `convfns.pli` | BYTE (19.2's code 200 is H), RANK, UNSPEC (19.2's FIXED BINARY(15) 2) and UNSPEC as a pseudovariable (12.5's `'110'B`), STRING of a structure, an array, and bit flags and STRING as a pseudovariable (12.5's FRANKLIN D. ROOSEVELT and `STRING(FLAGS) = '0'B`), VALID of a picture STRING filled with characters it can't make and with ones it can, and BINARY, DECIMAL, FIXED, and FLOAT of character and bit strings (Phase 124) |
| `picbad.pli` | ERROR reading a picture's value from characters it couldn't have made, put there by STRING as a pseudovariable, OTS$_INPCONERR until Phase 127 (Phase 124) |
| `textproc.pli` | Text processing: words found with VERIFY and INDEX and taken with SUBSTR in a loop, a sentence reversed a word at a time into a VARYING string, TRANSLATE to capitals, a letter counted with INDEX, a palindrome built and reversed a character at a time and compared, and a line centered with COPY of a computed count; worked with an independent Python model of the program (Phase 124) |
| `bitsets.pli` | Bit maps: the 168 primes to 1000 by a sieve in a BIT(1000) string (SUBSTR read and written at computed places), its first 40 bits, BINARY of 8 of them, INDEX in a long SUBSTR, and sets of 1 to 30 as BIT(30) strings with `&`, `\|`, `^`, and BOOL's exclusive or, counted and searched; worked with an independent Python model (it isn't BITMAP, which would be [000000]BITMAP.SYS's name) (Phase 124) |
| `report.pli` | A report formatted with pictures: invoice lines as a structure of strings and pictures (ZZZ9, a drifting `$` with a comma, CR) written whole by STRING, a total with two commas, a date picture's INITIAL, and amounts typed as text put in a picture by STRING and checked with VALID before they are added; the pictures worked by hand (Phase 124) |
| `doforms.pli` | Every DO form: DO UNTIL (run at least once), WHILE and UNTIL together, a controlled DO's UNTIL tested before the step and WHILE after the assignment, several specifications, REPEAT with a CHARACTER variable and with doubling, an array element and a FIXED DECIMAL value as the control variable, and LEAVE of the innermost group, of a labeled one, and of a simple DO; worked with an independent Python model (Phase 125) |
| `gotos.pli` | SELECT with WHEN lists, a WHEN's DO group, OTHERWISE, and a nested SELECT with a null OTHERWISE; a loop made of a GOTO to a label constant; a GOTO to a label array's element by a computed subscript; LABEL variables and an array of them given label constants (one before its label) and gone to; LABEL values compared (Phase 125) |
| `selerr.pli` | A SELECT with no WHEN true and no OTHERWISE: PLIG$ERROR's message and SS$_ABORT until Phase 127 (Phase 125) |
| `begins.pli` | BEGIN blocks: a variable shadowing an outer one, the parent's and the grandparent's variables (binary, VARYING, decimal) reached through the static link, an AUTOMATIC INITIAL made afresh in a loop, and RETURN in a begin block returning from the procedure (Phase 125) |
| `procs.pli` | Internal procedures: recursion through outer variables (5!), a recursive procedure's AUTOMATIC variable per activation, procedures nested three deep reaching their parent's and grandparent's variables and the main procedure's STATIC one, and a call from the deepest to a procedure declared two blocks out (Phase 125) |
| `args.pli` | Parameters and arguments: by reference, a dummy for a mismatched variable (DUMMYARG, in `args.msg`), a parenthesized variable and an expression as dummies, a FIXED DECIMAL parameter given a constant, a CHARACTER(*) parameter given a fixed string (changed in place), a constant, and a VARYING string, an array and a structure by reference, an AUTOMATIC CHARACTER(N) of a parameter's length, and a nested procedure changing its parent's parameter (Phase 125) |

## Programs of several compilations

`modules/` holds programs built from several compilations (Phase 121,
subtask 10), a directory each, as `testdata/fortran/modules` does for
FORTRAN: `name/name.pli` is the main program, and every other `.pli` file
in the directory a compilation of its own. `TestPLIModules` compiles and
assembles each alone, links the objects once per line of `links.txt` (the
modules in that order, the image named for the directory), and holds every
run to `name.out`, in both paging modes; PLI, MACRO, and LINK must say
nothing.

| Program | What it exercises |
| ------- | ----------------- |
| `shared` | EXTERNAL and GLOBALDEF variables shared between three compilations, two of them data alone: an EXTERNAL structure whose INITIAL values one module gives, an EXTERNAL variable another gives and one no other module declares, a GLOBALDEF VALUE symbol, a GLOBALDEF variable, and a READONLY GLOBALDEF one (Phase 121) |

## Programs built in variants

`variants/` holds programs compiled more than once with different PLI
qualifiers (Phase 122, subtask 9), `/VARIANT`'s above all. Each line of
`variants/builds.txt` is one build: the program, the file of what it should
print, and PLI's qualifiers (the rest of the line). `TestPLIVariants` builds
and runs each, and holds what PLI says (a variant reported by `%INFORM` or
`%WARN`, with its summary) followed by what RUN prints to that file; MACRO
and LINK must say nothing. Every build runs with paging off; the builds of
the programs in `pliPagingVariants` run with paging on too. Any other file there but `.txt` and `.out` files
(`special.src`) is copied to the volume for `%INCLUDE`.

| Program | What it exercises |
| ------- | ----------------- |
| `greeting` | 20.2.1's example of compilation control and 20.2.4.4's: VARIANT() with no `/VARIANT`, with an empty one, unquoted (in capitals) and quoted (as typed); a greeting built by the preprocessor with its quotes; a known variant reported by `%INFORM`, an unknown one by `%WARN`; NONE taking the null statement; `SPECIAL.SRC` included only for SPECIAL (Phase 122) |
| `formats` | Table 8-3's formats, built without `/G_FLOAT` (D_floating, and FLOATPREC making FLOAT DECIMAL(34) and FLOAT BINARY(113) 15 and 53) and with it (G_ and H_floating, three- and four-digit exponents): CVTFD/CVTFG and CVTDH/CVTGH before an operation, FLOAT BINARY(113) written in 34 digits (Phase 123) |
| `cvtfmts` | Conversions to and from every floating format, built without `/G_FLOAT` (D_floating, FLOATPREC making FLOAT DECIMAL(30) 15) and with it (G_ and H_floating): FIXED DECIMAL through PLIG$CVT_PF and PLIG$CVT_FP, scaled FIXED BINARY through CVTLx and CVTxL with a power of two between (Phase 123) |
| `notint` | NOTINT when the program runs: a FLOAT and a scaled FIXED DECIMAL subscript, each a warning, converted to FIXED BINARY(31) and truncated toward zero (Phase 123) |
| `powfmts` | Powers in every floating format, built without `/G_FLOAT` (D_floating, FLOATPREC making FLOAT BINARY(113) 53) and with it (OTS$POWGJ, OTS$POWGG, OTS$POWHJ_R3, and OTS$POWHH_R3, the last two's results in R0 to R3): a negative integer exponent, a square root by a FLOAT exponent, 2**100 in 34 digits (Phase 123) |
| `bifmts` | The built-ins that call MTHRTL in every floating format, built without `/G_FLOAT` (D_floating, FLOATPREC making FLOAT BINARY(113) 53, by MTH$DINT and MTH$DMOD) and with it (MTH$GINT, MTH$GMOD, MTH$HINT, and MTH$HMOD, the H results through a hidden first argument): FLOOR, CEIL, and TRUNC of -7.25, MOD's remainder given the divisor's sign, and 10^30+0.5, whose fraction only H_floating keeps (Phase 123) |
| `mathfmts` | The mathematical built-ins in every floating format, built without `/G_FLOAT` (D_floating, FLOATPREC making FLOAT BINARY(113) 53) and with it (MTH$GSQRT, MTH$HSQRT, MTH$HATAN2, and the rest, the H results through a hidden first argument): square roots, logarithms, a sine, an arc hyperbolic tangent, two-argument arc tangents, and COSD(60) times 4 exactly 2, in 16 and 34 digits, worked by the same model as `mathfns` (Phase 123) |
| `numfmts` | `numeric.pli`'s programs in every floating format, built without `/G_FLOAT` (D_floating, FLOATPREC making FLOAT BINARY(113) 53 for each of four names) and with it (G_ and H_floating, MTH$GSQRT, MTH$HSQRT, MTH$HEXP), in both paging modes: Newton's square root of 2 exact in 34 digits, e from 33 terms 1.16E-33 from MTHRTL's, and a tenth from F_floating in H_floating's 34 digits; worked by the same models (Phase 123) |
