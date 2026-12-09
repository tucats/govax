$ ! LIB158C.COM - Phase 158's probe round 3 (testdata/lib158/README.md).
$ ! Run at the console, from the round 3 exchange volume:
$ !
$ !     $ @DUA1:[000000]LIB158C
$ !
$ ! It makes SYS$SYSDEVICE:[L158C], copies the probe's files there,
$ ! assembles and links the shareable image L158L and the five
$ ! programs, and defines L158L as the image here. It sets up what
$ ! LIB158G asks about (round 2's characteristics L158_C1 and L158_C2,
$ ! the stopped batch queue L158$BATCH, and the held job L158JOB on it)
$ ! and takes it down after.
$ !
$ ! Each program's cases run one to an image (L158V.MAR): RUNPART runs
$ ! case n of program p as the foreign command R3 n, and appends what it
$ ! printed to LIB158p.OUT, with a line saying how the image ended if it
$ ! ended any way but normally. A crash's report goes to the terminal,
$ ! so the session's log has it. LIB158E runs D01 in each of three
$ ! forms of the action routine, then the other DECODE_FAULT cases in
$ ! the first form that reached it. The .OUT files are copied back to
$ ! the exchange volume. The default is left in [L158C].
$ !
$ SET NOON
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME")
$ EXCH = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ CREATE/DIRECTORY SYS$SYSDEVICE:[L158C]
$ SET DEFAULT SYS$SYSDEVICE:[L158C]
$ DELETE *.*;*
$ COPY 'EXCH'[000000]*.MAR,*.OPT,L158W.COM []
$ L158_HERE == F$ENVIRONMENT("DEFAULT")
$ !
$ ! The shareable image.
$ MACRO/NOLIST L158L
$ LINK/NOMAP/SHAREABLE L158L,L158L/OPTIONS
$ SHOW SYMBOL $STATUS
$ DEFINE L158L 'L158_HERE'L158L.EXE
$ !
$ ! The programs.
$ MACRO/NOLIST L158U
$ MACRO/NOLIST L158V
$ PROGS = "E,O,G,A,I"
$ I = 0
$ BUILD:
$ P = F$ELEMENT(I, ",", PROGS)
$ IF P .EQS. "," THEN GOTO BUILT
$ MACRO/NOLIST/OBJECT=LIB158'P' L158M+LIB158'P'
$ LINK/NOMAP LIB158'P',L158U,L158V
$ SHOW SYMBOL $STATUS
$ I = I + 1
$ GOTO BUILD
$ BUILT:
$ !
$ ! LIB158G's queue, characteristics, and job.
$ DELETE/QUEUE L158$BATCH
$ DELETE/CHARACTERISTIC L158_C1
$ DELETE/CHARACTERISTIC L158_C2
$ DEFINE/CHARACTERISTIC L158_C1 23
$ DEFINE/CHARACTERISTIC L158_C2 42
$ INITIALIZE/QUEUE/BATCH/JOB_LIMIT=3/BASE_PRIORITY=3 -
	/CHARACTERISTICS=(L158_C1,L158_C2) L158$BATCH
$ SUBMIT/QUEUE=L158$BATCH/HOLD/AFTER="1-JAN-2030 10:00"/NAME=L158JOB L158W
$ SHOW QUEUE/FULL/ALL L158$BATCH
$ !
$ ! The condition round 2's node name routines returned (V.24), as DCL
$ ! knows it.
$ WRITE SYS$OUTPUT F$MESSAGE(%X03B08492)
$ !
$ ! LIB158E: D01 in each form (1 a ZEM descriptor, 2 a BPV descriptor,
$ ! 0 round 2's entry mask address), then D02 to D24 in the first that
$ ! reached the action routine, then T09.
$ CALL RUNPART E 0
$ FOUND = 0
$ FORMS = "1,2,0"
$ I = 0
$ FORM:
$ F = F$ELEMENT(I, ",", FORMS)
$ IF F .EQS. "," THEN GOTO FORMED
$ K = F * 100 + 1
$ CALL RUNPART E 'K'
$ SEARCH/NOOUTPUT L158.TMP "the action routine reached"
$ IF $SEVERITY .EQ. 1 .AND. .NOT. FOUND
$ THEN
$   FOUND = 1
$   HUND = F * 100
$ ENDIF
$ I = I + 1
$ GOTO FORM
$ FORMED:
$ IF FOUND THEN GOTO DSTART
$ OPEN/APPEND OUT LIB158E.OUT
$ WRITE OUT "  ** no form reached the action routine: D02 to D24 not run"
$ CLOSE OUT
$ GOTO T09
$ DSTART:
$ N = 2
$ DCASES:
$ K = HUND + N
$ CALL RUNPART E 'K'
$ N = N + 1
$ IF N .LE. 24 THEN GOTO DCASES
$ T09:
$ CALL RUNPART E 25
$ !
$ ! The others: the header, then every case until RUNPARTS says there
$ ! are no more. LIB158G's queue is taken down after it.
$ J = 0
$ ALLP:
$ P = F$ELEMENT(J, ",", "O,G,A,I")
$ IF P .EQS. "," THEN GOTO ALLDONE
$ CALL RUNPART 'P' 0
$ N = 1
$ ALLN:
$ CALL RUNPART 'P' 'N'
$ N = N + 1
$ IF (L158_S .AND. %X0FFFFFFF) .NE. %X1233 .AND. N .LT. 100 THEN GOTO ALLN
$ IF P .NES. "G" THEN GOTO NEXTP
$ DELETE/QUEUE L158$BATCH
$ DELETE/CHARACTERISTIC L158_C1
$ DELETE/CHARACTERISTIC L158_C2
$ NEXTP:
$ J = J + 1
$ GOTO ALLP
$ ALLDONE:
$ !
$ I = 0
$ COPIES:
$ P = F$ELEMENT(I, ",", PROGS)
$ IF P .EQS. "," THEN GOTO COPIED
$ COPY LIB158'P'.OUT 'EXCH'[000000]LIB158'P'.OUT
$ I = I + 1
$ GOTO COPIES
$ COPIED:
$ DEASSIGN L158L
$ DIRECTORY/SIZE
$ !
$ ! Two DCL questions writing this raised, answered in the session's
$ ! log: may a subroutine CALL a label outside it (D1), and does a
$ ! subroutine inherit its caller's SET NOON (D2: @ of a file that isn't
$ ! there is an error)?
$ CALL L158D1
$ WRITE SYS$OUTPUT "D1: back from L158D1"
$ CALL L158D2
$ WRITE SYS$OUTPUT "D2: back from L158D2, $STATUS ", $STATUS
$ EXIT
$ !
$ L158D1: SUBROUTINE
$ SET NOON
$ CALL L158D1B
$ WRITE SYS$OUTPUT "D1: CALL L158D1B from inside L158D1 gave ", $STATUS
$ EXIT
$ ENDSUBROUTINE
$ L158D1B: SUBROUTINE
$ WRITE SYS$OUTPUT "D1: L158D1B reached"
$ EXIT
$ ENDSUBROUTINE
$ L158D2: SUBROUTINE
$ @L158_NOSUCH
$ WRITE SYS$OUTPUT "D2: L158D2 went on after the error"
$ EXIT
$ ENDSUBROUTINE
$ !
$ ! RUNPART runs case P2 of program P1 in an image of its own, its
$ ! output to L158.TMP (left for the caller to search), then appended
$ ! to LIB158P1.OUT (an image that prints nothing makes no L158.TMP). L158_S is the image's status: ^X1233 past the
$ ! program's last case, ^X1234 when the watchdog ended it. A
$ ! subroutine starts with ON ERROR THEN EXIT whatever its caller set,
$ ! so SET NOON again: a case that crashes or times out ends with a
$ ! fatal status. It is the only subroutine, since a CALL inside one
$ ! might not find a label outside it.
$ RUNPART: SUBROUTINE
$ SET NOON
$ R3 := $'L158_HERE'LIB158'P1'.EXE
$ IF F$SEARCH("L158.TMP") .NES. "" THEN DELETE L158.TMP;*
$ DEFINE/USER_MODE SYS$OUTPUT L158.TMP
$ R3 'P2'
$ L158_S == $STATUS
$ IF F$SEARCH("L158.TMP") .NES. "" THEN APPEND/NEW_VERSION L158.TMP LIB158'P1'.OUT
$ S = L158_S .AND. %X0FFFFFFF
$ IF S .EQ. 1 .OR. S .EQ. %X1233 .OR. S .EQ. %X1234 THEN EXIT
$ OPEN/APPEND OUT LIB158'P1'.OUT
$ WRITE OUT "  ** case ", P2, ": the image ended with %X", F$FAO("!XL", L158_S)
$ CLOSE OUT
$ EXIT
$ ENDSUBROUTINE
