/* INCL.PLI's declarations, with INCLTWO.INC's below them. */
    DECLARE (I, TOTAL) FIXED BINARY(31),
            LIMIT FIXED BINARY(15) INITIAL(100),
            TITLE CHARACTER(20) INITIAL('Sum of 1 to 100');
    %INCLUDE 'INCLTWO.INC';
