/* PREPGEN's definitions, guarded by its PREPDEFS_READ so they are read
   once. The test is "= '0'B", not "^PREPDEFS_READ": a BIT variable is
   BIT(31), '1'B in it is '1' and thirty '0's, and the ^ of that has a 1
   bit, which %IF takes for true. */
%IF PREPDEFS_READ = '0'B %THEN %DO;
    %PREPDEFS_READ = '1'B;
    %DEACTIVATE PREPDEFS_READ;
    DECLARE TITLE CHARACTER(16) INITIAL('Sum of powers');
    %DECLARE LENGTH_OF_WORD FIXED;
    %LENGTH_OF_WORD = LENGTH('preprocessor');
%END;
