$ ! LIB158R4.COM - Phase 158's probe round 4 (testdata/lib158/README.md).
$ ! Run at the console, from the round 4 exchange volume:
$ !
$ !     $ @DUA1:[000000]LIB158R4
$ !
$ ! It makes SYS$SYSDEVICE:[L158R4], copies the probe's files there,
$ ! assembles and links the three programs, sets up what LIB158H asks
$ ! about (round 2's queue L158$BATCH and its held job L158JOB), runs
$ ! every case, and takes the queue down after.
$ !
$ ! Each program's cases run one to an image (L158V.MAR): RUNPART runs
$ ! case n of program p as the foreign command R4 n, and appends what it
$ ! printed to LIB158p.OUT, with a line saying how the image ended if it
$ ! ended any way but normally. A crash's report goes to the terminal
$ ! and to the .OUT file. LIB158K's last case (S11, case 36) runs under
$ ! a 120-second watchdog, the others under 30 seconds. The .OUT files
$ ! are copied back to the exchange volume. The default is left in
$ ! [L158R4].
$ !
$ SET NOON
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME")
$ EXCH = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ CREATE/DIRECTORY SYS$SYSDEVICE:[L158R4]
$ SET DEFAULT SYS$SYSDEVICE:[L158R4]
$ DELETE *.*;*
$ COPY 'EXCH'[000000]*.MAR,L158W.COM []
$ L158_HERE == F$ENVIRONMENT("DEFAULT")
$ !
$ ! The programs.
$ MACRO/NOLIST L158U
$ MACRO/NOLIST L158V
$ PROGS = "K,H,Y"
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
$ ! LIB158H's queue and job.
$ DELETE/QUEUE L158$BATCH
$ INITIALIZE/QUEUE/BATCH/JOB_LIMIT=3/BASE_PRIORITY=3 L158$BATCH
$ SUBMIT/QUEUE=L158$BATCH/HOLD/AFTER="1-JAN-2030 10:00"/NAME=L158JOB L158W
$ SHOW QUEUE/FULL/ALL L158$BATCH
$ !
$ ! Each program: the header, then every case until RUNPARTS says there
$ ! are no more. LIB158H's queue is taken down after it.
$ J = 0
$ ALLP:
$ P = F$ELEMENT(J, ",", PROGS)
$ IF P .EQS. "," THEN GOTO ALLDONE
$ CALL RUNPART 'P' 0
$ N = 1
$ ALLN:
$ T = ""
$ IF P .EQS. "K" .AND. N .EQ. 36 THEN T = "120"
$ CALL RUNPART 'P' 'N' 'T'
$ N = N + 1
$ IF (L158_S .AND. %X0FFFFFFF) .NE. %X1233 .AND. N .LT. 100 THEN GOTO ALLN
$ IF P .NES. "H" THEN GOTO NEXTP
$ DELETE/QUEUE L158$BATCH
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
$ DIRECTORY/SIZE
$ !
$ ! Two DCL questions round 3 left, answered in the session's log: does
$ ! a subroutine with SET NOON go on after a CALL of a label that isn't
$ ! there (D3), and does a procedure with SET NOON (D4, last, in case it
$ ! doesn't)?
$ CALL L158D3
$ WRITE SYS$OUTPUT "D3: back from L158D3, $STATUS ", $STATUS
$ CALL L158NOSUCH
$ WRITE SYS$OUTPUT "D4: went on after CALL L158NOSUCH, $STATUS ", $STATUS
$ EXIT
$ !
$ L158D3: SUBROUTINE
$ SET NOON
$ CALL L158NOSUCH
$ WRITE SYS$OUTPUT "D3: L158D3 went on after CALL L158NOSUCH, $STATUS ", $STATUS
$ EXIT
$ ENDSUBROUTINE
$ !
$ ! RUNPART runs case P2 of program P1 in an image of its own, P3 the
$ ! watchdog's seconds if not 30, its output to L158.TMP, then appended
$ ! to LIB158P1.OUT (an image that prints nothing makes no L158.TMP).
$ ! L158_S is the image's status: ^X1233 past the program's last case,
$ ! ^X1234 when the watchdog ended it. A subroutine starts with ON ERROR
$ ! THEN EXIT whatever its caller set, so SET NOON again: a case that
$ ! crashes or times out ends with a fatal status.
$ RUNPART: SUBROUTINE
$ SET NOON
$ R4 := $'L158_HERE'LIB158'P1'.EXE
$ IF F$SEARCH("L158.TMP") .NES. "" THEN DELETE L158.TMP;*
$ DEFINE/USER_MODE SYS$OUTPUT L158.TMP
$ R4 'P2' 'P3'
$ L158_S == $STATUS
$ IF F$SEARCH("L158.TMP") .NES. "" THEN APPEND/NEW_VERSION L158.TMP LIB158'P1'.OUT
$ S = L158_S .AND. %X0FFFFFFF
$ IF S .EQ. 1 .OR. S .EQ. %X1233 .OR. S .EQ. %X1234 THEN EXIT
$ OPEN/APPEND OUT LIB158'P1'.OUT
$ WRITE OUT "  ** case ", P2, ": the image ended with %X", F$FAO("!XL", L158_S)
$ CLOSE OUT
$ EXIT
$ ENDSUBROUTINE
