/* PCALC, a scientific calculator: the limits and constants every part
   shares. (fcalc's module FCKINDS.)

   A note for readers new to VAX-11 PL/I, which the rest of PCALC's files
   build on. A PL/I program is external procedures, compiled one file at a
   time and linked together: PCALC is a file of external procedures for
   each of fcalc's modules, PCxxxx.PLI, and an include file, PCxxxx.INC, of
   what other files need from it: its constants, its structures'
   templates, the ENTRY declarations of its procedures, and its EXTERNAL
   variables. A file that uses another's procedures says so with
   %INCLUDE 'PCxxxx.INC';, as a Fortran 90 unit says USE. PL/I has no
   modules: the include file is how one file tells the compiler about
   another's procedures, which it can't see.

   %REPLACE name BY constant; makes a name stand for a constant wherever
   it is written after, as a Fortran PARAMETER does. It suits whole
   numbers. A floating constant is different: in PL/I a constant's
   precision is its digits', so 1E300 is FLOAT DECIMAL(1) and
   3.14159265358979323846264338328 FLOAT DECIMAL(30). Next to a FLOAT
   BINARY(53) value, a constant is converted once, from its exact value, to
   the variable's G_floating, and all is well; but two constants together
   (PI / 2, 1E0 / 3E0) are computed at their own precision, F_floating for
   1E0 / 3E0, before anything else sees them. So PCALC keeps its floating
   constants in STATIC variables, each given its value once, here, and
   never computes with constants alone. A constant must also fit its own
   type's range: 1E300 is FLOAT DECIMAL(1), F_floating under /G_FLOAT,
   whose range ends near 1E38, so a constant past that range is written
   with eight or more digits, 1.0000000E300, which makes it G_floating.

   PCALC is compiled /G_FLOAT, which makes FLOAT BINARY(53) G_floating, as
   fcalc's REAL(KIND=RK) is under FORTRAN/G_FLOATING: 15 significant
   digits and a range past 1E300. Every number PCALC keeps is complex, its
   real and imaginary parts FLOAT BINARY(53) (PCVALUES.INC), and no value
   it keeps is larger than LIMIT or, but for zero, smaller than SMALL, so
   no operation it does goes near the machine's limits (PCVALUES.PLI). */

/* The longest line PCALC reads (as fcalc reads from a file), and the
   longest name. */
%REPLACE LINE_LENGTH BY 199;
%REPLACE NAME_LENGTH BY 31;

/* The most significant digits a value is shown with. */
%REPLACE MAX_DIGITS BY 15;

/* STATIC gives each variable one place for the program's life, and
   INITIAL its value there before the program starts: these are constants
   in all but name. Each file that includes this one has its own copy. */
DECLARE
    /* The largest and smallest magnitudes PCALC keeps. */
    LIMIT FLOAT BINARY(53) STATIC INITIAL(1.0000000E300),
    SMALL FLOAT BINARY(53) STATIC INITIAL(1.0000000E-300),

    /* LOG(LIMIT) and LOG(SMALL): EXP of anything outside them is out of
       range. */
    LOG_LIMIT FLOAT BINARY(53) STATIC INITIAL(690.775527898213705205),
    LOG_SMALL FLOAT BINARY(53) STATIC INITIAL(-690.775527898213705205),

    /* More digits than G_floating holds: each is rounded to the nearest
       value it has. */
    PI FLOAT BINARY(53) STATIC INITIAL(3.14159265358979323846264338328),
    E_VALUE FLOAT BINARY(53) STATIC INITIAL(2.71828182845904523536028747135),

    /* The machine's epsilon, 2**-52: the difference between 1 and the next
       larger G_floating number. (A constant has at most 34 digits; these
       32 round to 2**-52 exactly.) */
    EPS FLOAT BINARY(53) STATIC INITIAL(2.2204460492503130808472633361816E-16),

    /* The largest whole number PCALC counts as one: below 2**52, where
       every whole number is exact. */
    WHOLE_LIMIT FLOAT BINARY(53) STATIC INITIAL(4.0E15);
