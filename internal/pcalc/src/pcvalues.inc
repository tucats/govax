/* PCVALUES: values and their arithmetic (fcalc's module FCVALUES). A VALUE
   is a complex number and an error code. */

/* CNUM is a complex number: its real and imaginary parts. VAX-11 PL/I has
   COMPLEX data, but PCALC, as fcalc does, works on the parts itself, with
   guards against overflow, so a complex number is a structure of two
   FLOAT BINARY(53) members. BASED makes this declaration a template: it
   has no storage of its own, and other declarations copy its members with
   LIKE, as DECLARE 1 Z LIKE CNUM; does.

   VALUE is a CNUM, Z, and ERR, 0 or the code of the error that made it.
   An operation that fails gives a value with its error set, and an
   operation on such a value passes the error on, so the evaluator need
   only look at the last value it gets. A PL/I function returns only a
   scalar, so a procedure that makes a VALUE takes the variable to put it
   in as its last argument: CALL V_ADD(A, B, R) is fcalc's R = A + B. */
DECLARE 1 CNUM BASED,
          2 RE FLOAT BINARY(53),
          2 IM FLOAT BINARY(53);

DECLARE 1 VALUE BASED,
          2 Z,
            3 RE FLOAT BINARY(53),
            3 IM FLOAT BINARY(53),
          2 ERR FIXED BINARY(31);

/* An ENTRY declaration describes a structure parameter with a descriptor
   for each name, level numbers and no names. Written out each time, a
   VALUE's would fill pages, so the preprocessor holds the text:
   %DECLARE makes CNUM_D a preprocessor variable, and from then on the
   compiler sees its value wherever the name is written. */
%DECLARE (CNUM_D, VALUE_D) CHARACTER;
%CNUM_D = '1, 2 FLOAT BINARY(53), 2 FLOAT BINARY(53)';
%VALUE_D = '1, 2, 3 FLOAT BINARY(53), 3 FLOAT BINARY(53), 2 FIXED BINARY(31)';

/* How a value is shown: SET FORMAT's choices, and the state. */
%REPLACE F_AUTO BY 1;
%REPLACE F_FIXED BY 2;
%REPLACE F_SCIENTIFIC BY 3;
%REPLACE F_ENGINEERING BY 4;

/* PCVAL is the display's settings: DIGITS, the significant digits a value
   is shown with (SET DIGITS), or under FIXED the places after the point;
   NUMBER_FORMAT (SET FORMAT); and NUMBER_BASE, the base a whole number is
   shown in (SET BASE): 10, 16, 8, or 2. */
DECLARE 1 PCVAL EXTERNAL,
          2 DIGITS FIXED BINARY(31) INITIAL(12),
          2 NUMBER_FORMAT FIXED BINARY(31) INITIAL(1),
          2 NUMBER_BASE FIXED BINARY(31) INITIAL(10);

DECLARE
    REAL_VALUE ENTRY(FLOAT BINARY(53), VALUE_D),
    COMPLEX_VALUE ENTRY(FLOAT BINARY(53), FLOAT BINARY(53), VALUE_D),
    ERROR_VALUE ENTRY(FIXED BINARY(31), VALUE_D),
    CLEAN ENTRY(CNUM_D, VALUE_D),
    LOGICAL_VALUE ENTRY(BIT(1) ALIGNED, VALUE_D),
    IS_REAL ENTRY(VALUE_D) RETURNS(BIT(1) ALIGNED),
    IS_WHOLE ENTRY(VALUE_D) RETURNS(BIT(1) ALIGNED),
    TRUTH ENTRY(VALUE_D) RETURNS(BIT(1) ALIGNED),
    R_ADD ENTRY(FLOAT BINARY(53), FLOAT BINARY(53), FIXED BINARY(31)) RETURNS(FLOAT BINARY(53)),
    R_MUL ENTRY(FLOAT BINARY(53), FLOAT BINARY(53), FIXED BINARY(31)) RETURNS(FLOAT BINARY(53)),
    R_DIV ENTRY(FLOAT BINARY(53), FLOAT BINARY(53), FIXED BINARY(31)) RETURNS(FLOAT BINARY(53)),
    IS_ZERO ENTRY(CNUM_D) RETURNS(BIT(1) ALIGNED),
    C_ABS ENTRY(CNUM_D) RETURNS(FLOAT BINARY(53)),
    C_ADD ENTRY(CNUM_D, CNUM_D, FIXED BINARY(31), CNUM_D),
    C_SUB ENTRY(CNUM_D, CNUM_D, FIXED BINARY(31), CNUM_D),
    C_MUL ENTRY(CNUM_D, CNUM_D, FIXED BINARY(31), CNUM_D),
    C_DIV ENTRY(CNUM_D, CNUM_D, FIXED BINARY(31), CNUM_D),
    V_NEG ENTRY(VALUE_D, VALUE_D),
    V_ADD ENTRY(VALUE_D, VALUE_D, VALUE_D),
    V_SUB ENTRY(VALUE_D, VALUE_D, VALUE_D),
    V_MUL ENTRY(VALUE_D, VALUE_D, VALUE_D),
    V_DIV ENTRY(VALUE_D, VALUE_D, VALUE_D),
    V_POWER ENTRY(VALUE_D, VALUE_D, VALUE_D),
    EXP_REAL ENTRY(FLOAT BINARY(53), VALUE_D),
    EXP_VALUE ENTRY(VALUE_D, VALUE_D),
    LOG_VALUE ENTRY(VALUE_D, VALUE_D),
    ANGLE_OF ENTRY(FLOAT BINARY(53), FLOAT BINARY(53)) RETURNS(FLOAT BINARY(53)),
    V_ABS ENTRY(VALUE_D, VALUE_D),
    V_MOD ENTRY(VALUE_D, VALUE_D, VALUE_D),
    V_FACTORIAL ENTRY(VALUE_D, VALUE_D),
    V_COMPARE ENTRY(VALUE_D, VALUE_D, FIXED BINARY(31), VALUE_D),
    NEAR_TO ENTRY(FLOAT BINARY(53), FLOAT BINARY(53), FLOAT BINARY(53)) RETURNS(BIT(1) ALIGNED),
    FORMAT_REAL ENTRY(FLOAT BINARY(53)) RETURNS(CHARACTER(32) VARYING),
    FORMAT_VALUE ENTRY(VALUE_D) RETURNS(CHARACTER(120) VARYING),
    FORMAT_BESIDE ENTRY(VALUE_D, FLOAT BINARY(53)) RETURNS(CHARACTER(120) VARYING),
    SCIENTIFIC_TEXT ENTRY(FLOAT BINARY(53), FIXED BINARY(31)) RETURNS(CHARACTER(32) VARYING),
    EXPONENT_TEXT ENTRY(FIXED BINARY(31)) RETURNS(CHARACTER(6) VARYING),
    TO_INTEGER ENTRY(CHARACTER(*) VARYING) RETURNS(FIXED BINARY(31));
