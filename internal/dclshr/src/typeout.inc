/* TYPEOUT.INC - TYPE's output: how far the screen has got, for /PAGE,
 * and the line being built, included by TYPE.PLI's procedures.
 *
 * TYPE_COMMAND makes one OUTPUT and passes its address, OUT, to the
 * procedures that write, each of which declares the structure BASED on
 * its OUT parameter (as DCLSHR's routines do with a file list):
 *
 *     DECLARE OUT POINTER;
 *     %INCLUDE 'TYPEOUT.INC';          (1 OUTPUT BASED(OUT))
 *
 * Why a line is built rather than written a record at a time: a record's
 * carriage control may leave its line open, for the next record to go on
 * with (a FORTRAN "$" record, a prompt; a record with no carriage
 * control at all), so a line is written, with LIB$PUT_OUTPUT (or $PUT,
 * to /OUTPUT's file), only when the carriage control ends it.
 *
 * A print file's records are the exception: each is written as it was
 * read, with its own two bytes of carriage control, to an output opened
 * as a print file (OPEN_OUTPUT, PUT_PRINT), so that a file the output
 * goes to holds the records as the file typed holds them.
 */
DECLARE 1 OUTPUT BASED(OUT),
          /* /PAGE: the lines a screen shows before "Press RETURN to
           * continue" (0 for no paging), its width, the lines shown since
           * the last prompt, and whether the user said to stop. */
          2 PAGE_LINES FIXED BINARY(31),
          2 WIDTH      FIXED BINARY(31),
          2 USED       FIXED BINARY(31),
          2 STOPPED    BIT(1) ALIGNED,
          /* The line being built, and whether the carriage control has
           * left it open: written, but not ended. */
          2 LINE       CHARACTER(32767) VARYING,
          2 OPEN       BIT(1) ALIGNED,
          /* The RAB of the file the lines go to, once OPEN_OUTPUT has
           * made it: /OUTPUT's file, or SYS$OUTPUT opened as a print
           * file. NULL() while lines go to SYS$OUTPUT with
           * LIB$PUT_OUTPUT. /NOOUTPUT: no line goes anywhere. */
          2 TO_FILE    POINTER,
          2 DISCARD    BIT(1) ALIGNED,
          /* The output's FAB and RAB, which TYPE_COMMAND fills in and
           * OPEN_OUTPUT makes the file from; whether /OUTPUT named a file
           * (the FAB names SYS$OUTPUT otherwise); and whether the file
           * was made a print file, whose records each carry two bytes
           * of carriage control (PUT_PRINT). */
          2 FILE_FAB   POINTER,
          2 FILE_RAB   POINTER,
          2 NAMED      BIT(1) ALIGNED,
          2 PRINT_FILE BIT(1) ALIGNED;

/* TYPE's own procedures, in TYPE.PLI. */
DECLARE TYPE_FILE ENTRY(CHARACTER(*), FIXED BINARY(31), POINTER)
            RETURNS(FIXED BINARY(31)),
        OPEN_OUTPUT ENTRY(POINTER, POINTER, BIT(1) ALIGNED),
        PUT_PRINT ENTRY(POINTER, CHARACTER(*), CHARACTER(2)),
        SHOW_LINE ENTRY(POINTER, CHARACTER(*)),
        END_LINE ENTRY(POINTER),
        ADD_TEXT ENTRY(POINTER, CHARACTER(*)),
        PRINT_RECORD ENTRY(POINTER, CHARACTER(*), FIXED BINARY(31), FIXED BINARY(31)),
        PRINT_CONTROL ENTRY(FIXED BINARY(31), FIXED BINARY(31), FIXED BINARY(31));
