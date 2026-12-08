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
          2 RELATED      CHARACTER(255);          /* its resultant name */

/* FILE_LIST.STATE's values. */
%REPLACE NEXT_ELEMENT BY 0;     /* the next element is to be read and parsed */
%REPLACE SEARCHING    BY 1;     /* the element's files are being searched for */
%REPLACE DONE         BY 2;     /* the list is done: RMS$_NMF from now on */
