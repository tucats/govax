$ ! PLI127.COM - Phase 127's PLIMSG probe: the PLI facility's condition
$ ! values and identifications (testdata/pli127/README.md). No message
$ ! text is asked for or kept. Run it with the exchange volume's [000000]
$ ! as the default directory:
$ !
$ !     @PLI127/OUTPUT=PLI127.LOG
$ !
$ ! P1 names another facility (FOR, say) for a rehearsal on govax, which
$ ! has no PLIMSG.EXE; the default is PLI.
$ !
$ SET NOON
$ SET VERIFY
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME")
$ FAC = P1
$ IF FAC .EQS. "" THEN FAC = "PLI"
$ IF FAC .EQS. "PLI" THEN DIRECTORY/DATE/SIZE SYS$MESSAGE:PLIMSG.EXE,SYS$LIBRARY:PLIRTL.EXE
$ ! $GETMSG finds PLIMSG's messages once it is the process's message file.
$ IF FAC .EQS. "PLI" THEN SET MESSAGE SYS$MESSAGE:PLIMSG
$ !
$ ! Stage 1: the facility's number and every message's identification.
$ ! LINK may warn that PLI$_ERROR is undefined; PLI127 then scans for the
$ ! facility instead.
$ !
$ MACRO/NOLIST PLI127
$ LINK/NOMAP PLI127
$ PLI127X := $'F$ENVIRONMENT("DEFAULT")'PLI127
$ DEFINE/USER SYS$OUTPUT PLI127-VAX.TXT
$ PLI127X 'P1'
$ TYPE PLI127-VAX.TXT
$ !
$ ! Stage 2: PLI127N.MAR, a longword holding the symbol PLI$_ident for each
$ ! message found, which LINK fills in with the message's value, severity
$ ! and all, from whatever library defines it.
$ !
$ SET NOVERIFY
$ OPEN/READ IN PLI127-VAX.TXT
$ OPEN/WRITE OUT PLI127N.MAR
$ WRITE OUT "	.TITLE	PLI127N - the symbols of stage 1's messages"
$ WRITE OUT "; Written by PLI127.COM."
$ N = 0
$NEXT:
$ READ/END_OF_FILE=DONE IN LINE
$ IF F$EXTRACT(0,2,LINE) .NES. "M " THEN GOTO NEXT
$ ID = F$ELEMENT(5," ",LINE)
$ ID = ID - "%"
$ WRITE OUT "	.PSECT	P_CODES,NOEXE,WRT,LONG"
$ WRITE OUT "	.LONG	''FAC'$_''ID'"
$ WRITE OUT "	.PSECT	P_NAMES,NOEXE,WRT,BYTE"
$ WRITE OUT "	.ASCIC	~''FAC'$_''ID'~"
$ N = N + 1
$ GOTO NEXT
$DONE:
$ CLOSE IN
$ WRITE OUT "	.PSECT	P_COUNT,NOEXE,WRT,LONG"
$ WRITE OUT "COUNT::	.LONG	''N'"
$ WRITE OUT "	.END"
$ CLOSE OUT
$ SET VERIFY
$ SHOW SYMBOL N
$ MACRO/NOLIST PLI127N
$ MACRO/NOLIST PLI127P
$ ! With the default libraries (STARLET.OLB, IMAGELIB.OLB).
$ LINK/NOMAP PLI127P,PLI127N
$ DEFINE/USER SYS$OUTPUT PLI127S.TXT
$ RUN PLI127P
$ IF FAC .NES. "PLI" THEN GOTO END
$ !
$ ! Again with PLIRTL.EXE's universal symbols, for any value the default
$ ! libraries lack (only its symbol table is read, by LINK).
$ !
$ OPEN/WRITE OPT PLI127R.OPT
$ WRITE OPT "SYS$LIBRARY:PLIRTL/SHAREABLE"
$ CLOSE OPT
$ LINK/NOMAP/EXECUTABLE=PLI127R PLI127P,PLI127N,PLI127R/OPTIONS
$ DEFINE/USER SYS$OUTPUT PLI127R.TXT
$ RUN PLI127R
$END:
$ DIRECTORY/SIZE *.TXT
$ EXIT
