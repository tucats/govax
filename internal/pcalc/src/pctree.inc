/* PCTREE: expressions as trees, and the parser that builds them (fcalc's
   module FCTREE). */

/* The kinds of node. A matrix's operands are its rows, and a row's its
   elements. A range's operands are the parts it was given, in order, and
   its OP says which those are: RANGE_LO, RANGE_HI, and RANGE_STRIDE added
   together, so 1:5 is 3 and ::2 is 4. */
%REPLACE N_NUMBER BY 1;    %REPLACE N_NAME BY 2;      %REPLACE N_CALL BY 3;
%REPLACE N_OPERATION BY 4; %REPLACE N_MATRIX BY 5;    %REPLACE N_ROW BY 6;
%REPLACE N_RANGE BY 7;
%REPLACE RANGE_LO BY 1;    %REPLACE RANGE_HI BY 2;    %REPLACE RANGE_STRIDE BY 4;

/* The operations. A comparison is OP_COMPARE plus its relation, 1 to 6
   (V_COMPARE's). */
%REPLACE OP_ADD BY 1;        %REPLACE OP_SUB BY 2;       %REPLACE OP_MUL BY 3;
%REPLACE OP_DIV BY 4;        %REPLACE OP_MOD BY 5;       %REPLACE OP_POWER BY 6;
%REPLACE OP_NEG BY 7;        %REPLACE OP_PLUS BY 8;      %REPLACE OP_NOT BY 9;
%REPLACE OP_AND BY 10;       %REPLACE OP_OR BY 11;       %REPLACE OP_FACTORIAL BY 12;
%REPLACE OP_EMUL BY 13;      %REPLACE OP_EDIV BY 14;     %REPLACE OP_EPOWER BY 15;
%REPLACE OP_SOLVE BY 16;     %REPLACE OP_TRANSPOSE BY 17; %REPLACE OP_CTRANSPOSE BY 18;
%REPLACE OP_COMPARE BY 20;

/* A node: what it is (KIND), its operation (OP, for an operation), the
   column it came from, a name's or call's NAME, a number's value, and its
   operands or arguments (KID, then each one's NEXT). A node is BASED: it
   is made by ALLOCATE NODE SET(P), reached as P->NODE, and freed by
   FREE P->NODE. Its KID and NEXT are POINTERs to other nodes, NULL() when
   there is none. */
DECLARE 1 NODE BASED,
          2 KIND FIXED BINARY(31),
          2 OP FIXED BINARY(31),
          2 COLUMN FIXED BINARY(31),
          2 NAME CHARACTER(NAME_LENGTH) VARYING,
          2 NUMBER LIKE VALUE,
          2 KID POINTER,
          2 NEXT POINTER;

DECLARE
    SCAN_LINE ENTRY(CHARACTER(*) VARYING),
    PARSE_EXPRESSION ENTRY RETURNS(POINTER),
    FREE_TREE ENTRY(POINTER),
    COPY_TREE ENTRY(POINTER) RETURNS(POINTER),
    TOKEN_AT ENTRY(FIXED BINARY(31), TOKEN_D),
    TOKEN_COUNT ENTRY RETURNS(FIXED BINARY(31)),
    KIND_AT ENTRY(FIXED BINARY(31)) RETURNS(FIXED BINARY(31)),
    CURRENT_COLUMN ENTRY RETURNS(FIXED BINARY(31)),
    POSITION ENTRY RETURNS(FIXED BINARY(31)),
    ADVANCE ENTRY(FIXED BINARY(31)),
    AT_END ENTRY RETURNS(BIT(1) ALIGNED),
    IS_OPERATOR ENTRY(CHARACTER(*) VARYING) RETURNS(BIT(1) ALIGNED),
    NODES_IN_USE ENTRY RETURNS(FIXED BINARY(31));
