/* PCMESSAGES: output and messages (fcalc's module FCMESSAGES). Every line
   PCALC writes goes through SAY. An error is a code, the column of the
   line it is about, and a text it names, kept until it is reported. */

/* The message codes, an index into PCMESSAGES.PLI's table. */
%REPLACE E_BADCHAR BY 1;     %REPLACE E_BADNUMBER BY 2;   %REPLACE E_OPERAND BY 3;
%REPLACE E_RPAREN BY 4;      %REPLACE E_EXTRA BY 5;       %REPLACE E_UNDEFINED BY 6;
%REPLACE E_NOFUNC BY 7;      %REPLACE E_CONSTANT BY 8;    %REPLACE E_DIVZERO BY 9;
%REPLACE E_OVERFLOW BY 10;   %REPLACE E_DOMAIN BY 11;     %REPLACE E_NOTREAL BY 12;
%REPLACE E_TOODEEP BY 13;    %REPLACE E_LINELONG BY 14;   %REPLACE E_NAMELONG BY 15;
%REPLACE E_NOTWHOLE BY 16;   %REPLACE E_BADSET BY 17;     %REPLACE W_NOTDEF BY 18;
%REPLACE E_BADCMD BY 19;     %REPLACE E_NAMEREQ BY 20;    %REPLACE E_RESERVED BY 21;
%REPLACE E_ARGCOUNT BY 22;   %REPLACE E_BUILTIN BY 23;    %REPLACE E_RECURSION BY 24;
%REPLACE E_PARAMS BY 25;     %REPLACE E_DUPPARAM BY 26;   %REPLACE E_NOTCONFORM BY 27;
%REPLACE E_NOTSQUARE BY 28;  %REPLACE E_SINGULAR BY 29;   %REPLACE E_INDEX BY 30;
%REPLACE E_NOTSCALAR BY 31;  %REPLACE E_NOCONVERGE BY 32; %REPLACE E_BADRANGE BY 33;
%REPLACE E_TOOBIG BY 34;     %REPLACE E_RBRACKET BY 35;   %REPLACE E_NOTVECTOR BY 36;
%REPLACE E_KEYWORD BY 37;    %REPLACE E_NOROOT BY 38;     %REPLACE E_SAMESIGN BY 39;
%REPLACE W_INACCURATE BY 40; %REPLACE E_BADSTEP BY 41;    %REPLACE E_TOOMANY BY 42;
%REPLACE E_BADLIMITS BY 43;  %REPLACE E_NOPOINTS BY 44;   %REPLACE E_FILEREQ BY 45;
%REPLACE E_NOFILE BY 46;     %REPLACE E_FILEERR BY 47;    %REPLACE E_NESTING BY 48;
%REPLACE E_FILELOOP BY 49;   %REPLACE W_NOLOG BY 50;      %REPLACE I_INFILE BY 51;
%REPLACE E_NOHELP BY 52;

/* The longest record SAY writes. */
%REPLACE WIDTH BY 132;

/* PCMSG is the messages' state, one copy for the whole program: EXTERNAL
   makes every file's declaration of the name the same storage, as a
   Fortran module's variables are, and every declaration must give the same
   INITIAL values, so it is declared in this one place. A member is
   reached by a qualified name, PCMSG.CODE. VAX-11 PL/I has no PRIVATE: the
   members only PCMESSAGES.PLI's procedures use are its own by convention.

     CODE, COLUMN    the error waiting to be reported: its code (0 for
                     none) and the column of the line it is about (0 for
                     none); ARGUMENT is the text it names
     INDENT          how far right of the line's start typed text begins:
                     the prompt's width, so the pointer falls under it
     OPEN_PROMPT     the length of the prompt SAY_MORE left open, 0 if none
     SCREEN_OPEN     whether SCREEN has been opened
     LOG_OPEN        whether a log is open (PCSTATE's LOG), and LOG_PROMPT
                     whether a prompt is open in it
     PENDING         a line SAY_PART is building */
DECLARE 1 PCMSG EXTERNAL,
          2 CODE FIXED BINARY(31) INITIAL(0),
          2 COLUMN FIXED BINARY(31) INITIAL(0),
          2 INDENT FIXED BINARY(31) INITIAL(7),
          2 OPEN_PROMPT FIXED BINARY(31) INITIAL(0),
          2 SCREEN_OPEN BIT(1) ALIGNED INITIAL('0'B),
          2 LOG_OPEN BIT(1) ALIGNED INITIAL('0'B),
          2 LOG_PROMPT BIT(1) ALIGNED INITIAL('0'B),
          2 ARGUMENT CHARACTER(LINE_LENGTH) VARYING INITIAL(''),
          2 PENDING CHARACTER(WIDTH) VARYING INITIAL('');

/* SCREEN is PCALC's output, on SYS$OUTPUT; LOGFILE the log, a file of
   lines. A FILE constant is EXTERNAL unless declared otherwise: every
   file's SCREEN is the same file. SCREEN is a PRINT file, because PL/I
   writes a print file on a terminal at the end of each PUT, an open line
   too: a prompt shows before the READ that waits for the reply. (A print
   file also has pages; PCMESSAGES's ON ENDPAGE keeps it from starting
   new ones.) */
DECLARE SCREEN FILE PRINT, LOGFILE FILE STREAM OUTPUT;

DECLARE
    SAY ENTRY(CHARACTER(*) VARYING),
    SAY_MORE ENTRY(CHARACTER(*) VARYING),
    SAY_PART ENTRY(CHARACTER(*) VARYING),
    SAY_END ENTRY,
    LOG_LINE ENTRY(CHARACTER(*) VARYING),
    FAIL ENTRY(FIXED BINARY(31), FIXED BINARY(31)),
    FAIL_TEXT ENTRY(FIXED BINARY(31), FIXED BINARY(31), CHARACTER(*) VARYING),
    FAILED ENTRY RETURNS(BIT(1) ALIGNED),
    ERROR_IS_WARNING ENTRY RETURNS(BIT(1) ALIGNED),
    ERROR_CODE ENTRY RETURNS(FIXED BINARY(31)),
    ERROR_IDENT ENTRY(FIXED BINARY(31)) RETURNS(CHARACTER(10) VARYING),
    CLEAR_ERROR ENTRY,
    REPORT ENTRY,
    REPORT_SHOWN ENTRY(CHARACTER(*) VARYING),
    ALSO ENTRY(FIXED BINARY(31), CHARACTER(*) VARYING),
    HELP_LINE ENTRY(CHARACTER(*)) RETURNS(FIXED BINARY(31));
