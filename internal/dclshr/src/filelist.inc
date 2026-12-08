/* FILELIST.INC - what a file list holds between calls: DCLSHR's own,
 * included by the file list routines in DCLFILES.PLI, never by a caller.
 *
 * DCL$FILE_LIST allocates a FILE_LIST and gives the caller a pointer to
 * it, the "context". The caller passes the pointer back to DCL$NEXT_FILE
 * and DCL$END_FILE_LIST without looking inside: VMS's routines that
 * work through something a call at a time (LIB$FIND_FILE, $GETJPI with a
 * wildcard) give their callers such a context, so that the caller needn't
 * know, or depend on, what it holds. Each routine declares the structure
 * BASED on its context parameter, so that its members are the storage
 * the pointer addresses:
 *
 *     DECLARE CONTEXT POINTER;
 *     %INCLUDE 'FILELIST.INC';         (1 FILE_LIST BASED(CONTEXT))
 *
 * A routine refers to a member as FILE_LIST.FACILITY, or FACILITY alone
 * when no other structure has a member of that name.
 *
 * The list's FAB and NAM stay in the structure from call to call: RMS
 * keeps where a wildcard search has got to in the NAM (NAM$L_WCC), so
 * the next $SEARCH goes on from there. RMS refers to the buffers, the
 * specification's text and the expanded and resultant names, by their
 * addresses, which DCL$FILE_LIST stores in the FAB and NAM; they are in
 * the structure too, so they stay where those addresses say. RMSBLOCKS.INC
 * must be included first: the blocks are declared LIKE its templates.
 */
DECLARE 1 FILE_LIST BASED(CONTEXT),
          /* What DCL$FILE_LIST was given. */
          2 FACILITY     FIXED BINARY(31),
          2 PARAMETER    CHARACTER(31) VARYING,
          2 VERB         CHARACTER(31) VARYING,
          2 DEFAULT_NAME CHARACTER(255),          /* the default name's text */
          2 DEFAULT_TYPE CHARACTER(39) VARYING,   /* its type, for a host file */
          2 HOST         BIT(1) ALIGNED,          /* /HOST: every element is */
                                                  /* a host file */
          /* Where the list has got to. */
          2 STATE        FIXED BINARY(31),        /* NEXT_ELEMENT, SEARCHING, DONE */
          2 ELEMENTS     FIXED BINARY(31),        /* the elements begun */
          2 MORE         BIT(1) ALIGNED,          /* CLI$GET_VALUE said more follow */
          2 IS_LIST      BIT(1) ALIGNED,          /* more than one element */
          2 WILD         BIT(1) ALIGNED,          /* this element has a wildcard */
          2 FOUND        FIXED BINARY(31),        /* files this element found */
          /* The element being searched: its text, and RMS's blocks. */
          2 SPEC         CHARACTER(255),          /* the element as given */
          2 SEARCH_FAB   LIKE FAB_BLOCK,
          2 SEARCH_NAM   LIKE NAM_BLOCK,
          2 EXPANDED     CHARACTER(255),          /* $PARSE's expanded name */
          2 RESULTANT    CHARACTER(255),          /* $SEARCH's resultant name */
          /* The last file found, the related file of the next element's
           * $PARSE: a name that leaves out a part takes it from here
           * (TYPE [.SUB]A.TXT,B.TXT finds [.SUB]B.TXT). */
          2 RELATED_NAM  LIKE NAM_BLOCK,
          2 RELATED      CHARACTER(255),          /* its resultant name */
          /* The file selection qualifiers, as DCL_READ_SELECTION
           * (DCLSELECT.PLI) read them: which of the files found are
           * given to the caller. */
          2 HAS_SINCE    BIT(1) ALIGNED,          /* /SINCE was given */
          2 HAS_BEFORE   BIT(1) ALIGNED,          /* /BEFORE was given */
          2 SINCE        BIT(64) ALIGNED,         /* their times, in VMS's */
          2 BEFORE       BIT(64) ALIGNED,         /* 64-bit form ($BINTIM) */
          2 DATE_KIND    FIXED BINARY(31),        /* the date they test: */
                                                  /* CREATED_DATE, ... below */
          2 HAS_OWNER    BIT(1) ALIGNED,          /* /BY_OWNER was given */
          2 OWNER_GROUP  FIXED BINARY(31),        /* its UIC's group, */
          2 OWNER_MEMBER FIXED BINARY(31),        /* and member: ANY_PART */
                                                  /* for a "*" */
          2 EXCLUDE_COUNT FIXED BINARY(31),       /* /EXCLUDE's names, */
          2 EXCLUDE(0:16),                        /* each in its parts, */
                                                  /* 1 on; 0 is the file */
                                                  /* being judged, split */
                                                  /* the same way: */
            3 ANY_DIR    BIT(1) ALIGNED,          /* no directory given */
            3 DIR_COUNT  FIXED BINARY(31),        /* the directory's */
            3 DIR(16)    CHARACTER(39) VARYING,   /* components, '...' */
                                                  /* for an ellipsis */
            3 NAME_PAT   CHARACTER(39) VARYING,   /* the name, type, and */
            3 TYPE_PAT   CHARACTER(39) VARYING,   /* version, each '*' */
            3 VER_PAT    CHARACTER(6) VARYING,    /* when not given */
          2 CONFIRM      BIT(1) ALIGNED,          /* /CONFIRM was given */
          2 CONFIRM_ALL  BIT(1) ALIGNED;          /* ALL was answered */

/* FILE_LIST.STATE's values. */
%REPLACE NEXT_ELEMENT BY 0;     /* the next element is to be read and parsed */
%REPLACE SEARCHING    BY 1;     /* the element's files are being searched for */
%REPLACE DONE         BY 2;     /* the list is done: RMS$_NMF from now on */

/* FILE_LIST.DATE_KIND's values: the date of a file /SINCE and /BEFORE
 * test, by /CREATED (the default), /MODIFIED, /EXPIRED, or /BACKUP. */
%REPLACE CREATED_DATE  BY 0;
%REPLACE MODIFIED_DATE BY 1;
%REPLACE EXPIRED_DATE  BY 2;
%REPLACE BACKUP_DATE   BY 3;

/* OWNER_GROUP's or OWNER_MEMBER's value for a "*": any. */
%REPLACE ANY_PART BY -1;

/* The most /EXCLUDE names, and directory components in one, a list
 * holds. */
%REPLACE MAX_EXCLUDES   BY 16;
%REPLACE MAX_COMPONENTS BY 16;

/* DCLSHR's own procedures, in DCLSELECT.PLI: not in its transfer
 * vector, so only DCLSHR calls them. Each is described where it is. */
DECLARE DCL_READ_SELECTION ENTRY(POINTER)
            RETURNS(FIXED BINARY(31)),
        DCL_SELECTED ENTRY(POINTER)
            RETURNS(BIT(1) ALIGNED),
        DCL_CONFIRMED ENTRY(POINTER, CHARACTER(*))
            RETURNS(FIXED BINARY(31)),
        DCL_SHOW_CONDITION ENTRY(FIXED BINARY(31), FIXED BINARY(31),
            CHARACTER(*), CHARACTER(*))
            RETURNS(FIXED BINARY(31)),
        DCL_SPLIT_DIRECTORY ENTRY(POINTER, FIXED BINARY(31), CHARACTER(*)),
        DCL_SPLIT_NAME ENTRY(POINTER, FIXED BINARY(31), CHARACTER(*)),
        DCL_EXCLUDES ENTRY(POINTER, FIXED BINARY(31))
            RETURNS(BIT(1) ALIGNED),
        DCL_WILD_MATCH ENTRY(CHARACTER(*), CHARACTER(*))
            RETURNS(BIT(1) ALIGNED),
        DCL_COMPARE_TIMES ENTRY(BIT(64) ALIGNED, BIT(64) ALIGNED)
            RETURNS(FIXED BINARY(31)),
        DCL_HOST_SELECTED ENTRY(POINTER, CHARACTER(*), BIT(64) ALIGNED)
            RETURNS(BIT(1) ALIGNED);

/* DCL_CONFIRMED's answers. */
%REPLACE CONFIRM_NO   BY 0;     /* pass the file over */
%REPLACE CONFIRM_YES  BY 1;     /* take it */
%REPLACE CONFIRM_QUIT BY 2;     /* take no more: the list is done */

