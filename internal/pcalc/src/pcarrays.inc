/* PCARRAYS: quantities, the values the evaluator deals in: a scalar, or a
   vector or matrix of complex numbers (fcalc's module FCARRAYS). */

/* A QUANTITY is a VALUE, S, when it is a scalar, and an array of ROWS by
   COLS complex elements when it is not; a vector is an array with one row
   or one column. An array has at least two elements: an operation whose
   result would have one gives a scalar instead.

   The elements live in storage of their own, a BLOCK, which E points to:
   a POINTER is an address, and P->BLOCK is the BLOCK at the address P
   holds. BLOCK is a self-defining structure: CELL's bound is written
   N REFER(COUNT), so ALLOCATE BLOCK makes BLOCK_SIZE cells and stores that
   number in COUNT, and from then on the block has COUNT cells, wherever it
   is reached from. A quantity's elements are its block's cells in
   Fortran's order, down each column in turn, as fcalc's are: element
   (I, J) is cell (J - 1) * ROWS + I, so a single index, RESHAPE, and SAVE
   count them as fcalc does. Each cell is a CNUM's shape, so PCVALUES's
   C_ADD and the rest take one as it is: P->BLOCK.CELL(K). A scalar's E is
   NULL(), PL/I's null pointer.

   LIKE copies VALUE's members into S, as they are, one level down. */
DECLARE 1 QUANTITY BASED,
          2 ROWS FIXED BINARY(31),
          2 COLS FIXED BINARY(31),
          2 S LIKE VALUE,
          2 E POINTER;

DECLARE 1 BLOCK BASED,
          2 COUNT FIXED BINARY(31),
          2 CELL(BLOCK_SIZE REFER(COUNT)),
            3 RE FLOAT BINARY(53),
            3 IM FLOAT BINARY(53);

/* BLOCK_SIZE is the cells ALLOCATE BLOCK makes: set just before it. */
DECLARE BLOCK_SIZE FIXED BINARY(31) STATIC INITIAL(0);

%DECLARE QUANTITY_D CHARACTER;
%QUANTITY_D = '1, 2 FIXED BINARY(31), 2 FIXED BINARY(31), 2, ' ||
    '3, 4 FLOAT BINARY(53), 4 FLOAT BINARY(53), 3 FIXED BINARY(31), 2 POINTER';

/* The most elements an array may have. */
%REPLACE MAX_ELEMENTS BY 10000;

/* PCARR.IN_USE is the arrays made and not yet released: SHOW MEMORY
   reports it. */
DECLARE 1 PCARR EXTERNAL,
          2 IN_USE FIXED BINARY(31) INITIAL(0);

DECLARE
    SCALAR_QUANTITY ENTRY(VALUE_D, QUANTITY_D),
    REAL_QUANTITY ENTRY(FLOAT BINARY(53), QUANTITY_D),
    FAILURE ENTRY(FIXED BINARY(31), QUANTITY_D),
    NEW_ARRAY ENTRY(FIXED BINARY(31), FIXED BINARY(31), QUANTITY_D),
    FINISH_ARRAY ENTRY(QUANTITY_D),
    RELEASE ENTRY(QUANTITY_D),
    DUPLICATE ENTRY(QUANTITY_D, QUANTITY_D),
    ARRAYS_IN_USE ENTRY RETURNS(FIXED BINARY(31)),
    IS_ARRAY ENTRY(QUANTITY_D) RETURNS(BIT(1) ALIGNED),
    IS_VECTOR ENTRY(QUANTITY_D) RETURNS(BIT(1) ALIGNED),
    NUMEL ENTRY(QUANTITY_D) RETURNS(FIXED BINARY(31)),
    SAME_SHAPE ENTRY(QUANTITY_D, QUANTITY_D) RETURNS(BIT(1) ALIGNED),
    QUANTITY_ERROR ENTRY(QUANTITY_D) RETURNS(FIXED BINARY(31)),
    QUANTITY_TRUTH ENTRY(QUANTITY_D) RETURNS(BIT(1) ALIGNED),
    ELEMENT ENTRY(QUANTITY_D, FIXED BINARY(31), FIXED BINARY(31), VALUE_D),
    ELEMENT_AT ENTRY(QUANTITY_D, FIXED BINARY(31), VALUE_D),
    LARGEST_MAGNITUDE ENTRY(QUANTITY_D) RETURNS(FLOAT BINARY(53)),
    SHOW_QUANTITY ENTRY(QUANTITY_D, CHARACTER(*) VARYING),
    LIST_QUANTITY ENTRY(CHARACTER(*) VARYING, QUANTITY_D);
