/* PCLEXER: the lexer, which turns a line into tokens (fcalc's module
   FCLEXER). */

%REPLACE T_END BY 0;
%REPLACE T_NUMBER BY 1;
%REPLACE T_NAME BY 2;
%REPLACE T_OPERATOR BY 3;

/* The most tokens a line can make: one a character, and the end. */
%REPLACE MAX_TOKENS BY 200;

/* A token: its KIND, the column it starts in, its TEXT (a name, in
   lowercase, or an operator), and a number's value and whether it was
   written with an i, so imaginary. */
DECLARE 1 TOKEN BASED,
          2 KIND FIXED BINARY(31),
          2 COLUMN FIXED BINARY(31),
          2 TEXT CHARACTER(NAME_LENGTH) VARYING,
          2 NUMBER FLOAT BINARY(53),
          2 IMAGINARY BIT(1) ALIGNED;

%DECLARE (TOKEN_D, TOKENS_D) CHARACTER;
%TOKEN_D = '1, 2 FIXED BINARY(31), 2 FIXED BINARY(31), 2 CHARACTER(31) VARYING, ' ||
    '2 FLOAT BINARY(53), 2 BIT(1) ALIGNED';
%TOKENS_D = '1 (200), 2 FIXED BINARY(31), 2 FIXED BINARY(31), 2 CHARACTER(31) VARYING, ' ||
    '2 FLOAT BINARY(53), 2 BIT(1) ALIGNED';

DECLARE TOKENIZE ENTRY(CHARACTER(*) VARYING, TOKENS_D, FIXED BINARY(31));
