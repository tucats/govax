/* PCSYMBOLS: the names a user defines, and the constants PCALC defines
   (fcalc's module FCSYMBOLS). */

/* The most parameters a function may have. */
%REPLACE MAX_PARAMS BY 8;

/* A variable: its name, its value, and its children in the binary search
   tree of variables. */
DECLARE 1 VARIABLE BASED,
          2 NAME CHARACTER(NAME_LENGTH) VARYING,
          2 Q LIKE QUANTITY,
          2 LEFT POINTER,
          2 RIGHT POINTER;

/* A user's function, f(x, y) = expr: its name, its parameters' names, the
   expression as a parsed tree (which the evaluator walks at each call),
   and the expression's text as it was typed (which LIST shows), in a
   binary search tree of its own beside the variables': a name may be both
   a variable and a function, since a function's name is always followed
   by a parenthesis. */
DECLARE 1 FUNCTION_ENTRY BASED,
          2 NAME CHARACTER(NAME_LENGTH) VARYING,
          2 COUNT FIXED BINARY(31),
          2 PARAMS(MAX_PARAMS) CHARACTER(NAME_LENGTH) VARYING,
          2 BODY POINTER,
          2 TEXT CHARACTER(LINE_LENGTH) VARYING,
          2 LEFT POINTER,
          2 RIGHT POINTER;

/* PCSYM's two roots: the variables' tree and the functions'. */
DECLARE 1 PCSYM EXTERNAL,
          2 ROOT POINTER,
          2 FUNCTIONS POINTER;

%DECLARE PARAMS_D CHARACTER;
%PARAMS_D = '(8) CHARACTER(31) VARYING';

DECLARE
    START_SYMBOLS ENTRY,
    IS_CONSTANT ENTRY(CHARACTER(*) VARYING) RETURNS(BIT(1) ALIGNED),
    CONSTANT_VALUE ENTRY(CHARACTER(*) VARYING, VALUE_D) RETURNS(BIT(1) ALIGNED),
    FIND_VARIABLE ENTRY(CHARACTER(*) VARYING, QUANTITY_D) RETURNS(BIT(1) ALIGNED),
    HOLDS_ARRAY ENTRY(CHARACTER(*) VARYING) RETURNS(BIT(1) ALIGNED),
    SET_VARIABLE ENTRY(CHARACTER(*) VARYING, QUANTITY_D),
    REMOVE_VARIABLE ENTRY(CHARACTER(*) VARYING) RETURNS(BIT(1) ALIGNED),
    CLEAR_VARIABLES ENTRY,
    LIST_VARIABLES ENTRY,
    EACH_VARIABLE ENTRY(ENTRY),
    FIND_FUNCTION ENTRY(CHARACTER(*) VARYING) RETURNS(POINTER),
    DEFINE_FUNCTION ENTRY(CHARACTER(*) VARYING, FIXED BINARY(31), PARAMS_D, POINTER, CHARACTER(*) VARYING),
    REMOVE_FUNCTION ENTRY(CHARACTER(*) VARYING) RETURNS(BIT(1) ALIGNED),
    CLEAR_FUNCTIONS ENTRY,
    LIST_FUNCTIONS ENTRY,
    HEADING ENTRY(POINTER) RETURNS(CHARACTER(300) VARYING),
    EACH_FUNCTION ENTRY(ENTRY);
