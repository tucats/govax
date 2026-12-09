/* DCLSHR.INC - what a PL/I program needs to call DCLSHR.EXE.
 *
 * DCLSHR.EXE is a shareable image of routines for DCL commands written as
 * programs. A program %INCLUDEs this file and links against the image
 * (TYPE.OPT shows how). The routines are external procedures in another
 * image, so the program declares each one with ENTRY: the descriptors in
 * the declaration say how each argument is passed, and the compiler
 * checks each call against them. Nothing checks that they agree with the
 * procedures themselves, in DCLFILES.PLI, so this one file is the
 * declaration that both the routines and their callers include.
 *
 * The file list
 * -------------
 *
 * Most DCL commands that work on files (TYPE, DIRECTORY, DELETE, COPY,
 * ...) take a file parameter that may be a list, each element possibly a
 * wildcard, and the same file selection qualifiers: /SINCE, /BEFORE,
 * /CREATED, /MODIFIED, /EXPIRED, /BACKUP, /BY_OWNER, /EXCLUDE, and
 * /CONFIRM. The file list routines read the parameter and those
 * qualifiers from DCL with the CLI$ routines, and give the command each
 * file they select, one at a time:
 *
 *     STATUS = DCL$FILE_LIST('SPEC', 'TYPE', 149, '.LIS', LIST);
 *     IF MOD(STATUS, 2) = 0 THEN ...;             (already shown)
 *     STATUS = DCL$NEXT_FILE(LIST, NAME, FLAGS);
 *     DO WHILE (STATUS ^= RMS$_NMF);
 *         IF MOD(STATUS, 2) = 1 THEN
 *             ... act on the file NAME ...
 *         STATUS = DCL$NEXT_FILE(LIST, NAME, FLAGS);
 *     END;
 *     STATUS = DCL$END_FILE_LIST(LIST);
 *
 * One file at a time, rather than a list of every file first, so that a
 * command's output and its messages come in the order of the list:
 * TYPE A.TXT,NOSUCH.TXT types A.TXT, then says NOSUCH.TXT wasn't found.
 *
 * Host files. govax also reaches the files of the computer it runs on,
 * the host: a name such as "/home/user/notes.txt", or any name when the
 * default directory is a host directory, or every name with the command's
 * /HOST qualifier. RMS can't open one, so the list gives it with the flag
 * DCL$M_HOST, below, and its host path for a name, and the command reads
 * it with govax's own HFSRTL routines (HFS$OPEN, HFS$GET_RECORD, ...;
 * %INCLUDE $HFSDEF). An element on the host is one file: no wildcard
 * search, and no defaults from the element before it. HFSRTL is govax's,
 * not VMS's, so a program that uses host files runs only on govax.
 *
 * Messages. A routine that fails shows its message itself (with
 * $PUTMSG), and returns the condition value with its "message shown" bit
 * set (STS$M_INHIB_MSG, bit 28), so that DCL doesn't show it again when
 * the command exits with it. The messages are the "shared" messages
 * (SHR$_) of the caller's facility: %TYPE-W-SEARCHFAIL from TYPE,
 * because TYPE gave its facility number, 149.
 */

/* DCL$FILE_LIST starts a command's list of files.
 *
 *   parameter     the file parameter's name in the command's definition
 *                 (its LABEL, or P1): DCL$NEXT_FILE reads its values
 *                 with CLI$GET_VALUE.
 *   verb          the command's name, as /CONFIRM's question shows it
 *                 ("TYPE DUA0:[X]A.TXT;1 ? [N]:").
 *   facility      the command's facility number, for its messages.
 *   default_name  the default file specification: what a name gives no
 *                 part of is taken from it (TYPE's is '.LIS'). '' for
 *                 none.
 *   context       written: the list, for the other routines.
 *
 * It returns SS$_NORMAL, or a condition value whose message it has
 * shown: a /SINCE time or a /BY_OWNER owner it can't read.
 *
 * The command's definition must have /HOST and the selection qualifiers
 * (/EXCLUDE, /SINCE, /BEFORE, /CREATED, /MODIFIED, /EXPIRED, /BACKUP,
 * /BY_OWNER, /CONFIRM): the routines ask DCL about each, and DCL signals
 * a question about a qualifier the command doesn't have.
 *
 * How the arguments are passed. Strings are passed by descriptor
 * (CHARACTER(*)), so that the routine knows their lengths. Everything
 * else is passed by reference, the address of the caller's variable,
 * because these routines are PL/I procedures, and a PL/I procedure
 * receives each of its parameters that way: a parameter is the caller's
 * variable. (A VMS routine written in MACRO, such as $GETDVI, may take a
 * number by value instead, and its ENTRY declaration then says VALUE.) A
 * constant argument, such as 149, is passed as a dummy argument, a copy
 * of it made for the call. The context must be a variable, for the
 * routine to set it. */
DECLARE DCL$FILE_LIST ENTRY(
            CHARACTER(*),               /* parameter */
            CHARACTER(*),               /* verb */
            FIXED BINARY(31),           /* facility */
            CHARACTER(*),               /* default_name */
            POINTER)                    /* context */
        RETURNS(FIXED BINARY(31));

/* DCL$NEXT_FILE gives the list's next file.
 *
 *   context   the list, from DCL$FILE_LIST.
 *   filespec  written: the file's full specification, the device,
 *             directory, name, type, and version RMS found
 *             ("DUA0:[X]A.TXT;1"), or a host file's path. A VARYING
 *             string, passed by descriptor, so that the routine sets its
 *             length.
 *   flags     written: DCL$M_WILDCARD, DCL$M_LIST, and DCL$M_HOST, below.
 *
 * It returns SS$_NORMAL with the next file; RMS$_NMF when the list is
 * done; or the failure of one element of the list (a name that found no
 * file: SEARCHFAIL), its message shown, after which the next call goes
 * on with the next element. A command's status is its last failure.
 *
 * The selection qualifiers judge a host file by its host attributes:
 * its name and type from the last part of its path, version 1, in no
 * directory; its one date, when it was last written, for all four of
 * /CREATED, /MODIFIED, /EXPIRED, and /BACKUP; its owner the process's
 * UIC. One that isn't there, or that they leave out, is SEARCHFAIL with
 * RMS$_FNF. With none of them, a host file is given without looking for
 * it: the command's HFS$OPEN says whether it is there (RMS$_FNF, which
 * the command shows as SEARCHFAIL). A process that may not use host
 * files (govax's vax.sysprv.host) is OPENIN with RMS$_PRV. */
DECLARE DCL$NEXT_FILE ENTRY(
            POINTER,                    /* context */
            CHARACTER(*) VARYING,       /* filespec */
            FIXED BINARY(31))           /* flags */
        RETURNS(FIXED BINARY(31));

/* DCL$END_FILE_LIST ends the list, giving back its storage. It returns
 * SS$_NORMAL. */
DECLARE DCL$END_FILE_LIST ENTRY(
            POINTER)                    /* context */
        RETURNS(FIXED BINARY(31));

/* DCL$FILE_MESSAGE shows a message about a file, as VMS's commands show
 * one, and returns its condition value, marked shown:
 *
 *     %TYPE-W-OPENIN, error opening DUA0:[X]A.TXT;1 as input
 *     -RMS-E-FLK, file currently locked by another user
 *
 *   facility  the command's facility number (149 for TYPE).
 *   message   one of the shared messages below (SHR$_OPENIN), each of
 *             which takes a file's name.
 *   filespec  the file's name, for the message.
 *   status    RMS's status (the FAB's or RAB's STS), shown after it.
 *   value     RMS's status value (STV), shown when it adds something.
 *
 * The facility, message, status, and value are numbers, passed by
 * reference; the name a string, by descriptor. */
DECLARE DCL$FILE_MESSAGE ENTRY(
            FIXED BINARY(31),           /* facility */
            FIXED BINARY(31),           /* message */
            CHARACTER(*),               /* filespec */
            FIXED BINARY(31),           /* status */
            FIXED BINARY(31))           /* value */
        RETURNS(FIXED BINARY(31));

/* The shared messages about a file. Each is a message number any
 * facility may use (SHR$ is the "shared" facility, 0): its condition
 * value is the command's facility number times 65536, plus the number.
 * Their severity is 0, a warning: %TYPE-W-...; a caller adds another
 * (SHR$_OPENOUT + 4 is %TYPE-F-OPENOUT). */
%REPLACE SHR$_OPENIN     BY 4248;   /* error opening !AS as input */
%REPLACE SHR$_OPENOUT    BY 4256;   /* error opening !AS as output */
%REPLACE SHR$_READERR    BY 4272;   /* error reading !AS */
%REPLACE SHR$_SEARCHFAIL BY 4664;   /* error searching for !AS */

/* DCL$NEXT_FILE's flags, each a bit of the number it writes. */
%REPLACE DCL$M_WILDCARD BY 1;   /* the element the file came from had a wildcard */
%REPLACE DCL$M_LIST     BY 2;   /* the file is from a list's second element or later */
%REPLACE DCL$M_HOST     BY 4;   /* a host file: open it with HFS$OPEN */
