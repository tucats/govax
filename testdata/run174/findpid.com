$ ! FINDPID.COM name - Phase 174's probe (testdata/run174/README.md): the
$ ! PID of the process called name, in any group, in the global symbol
$ ! FOUND ("" if there is none), and a line saying what F$GETJPI says of
$ ! it. It needs WORLD to see other users' processes.
$ SET NOON
$ FOUND == ""
$ CTX = ""
$ LOOP:
$ PID = F$PID(CTX)
$ IF PID .EQS. "" THEN GOTO NONE
$ IF F$GETJPI(PID, "PRCNAM") .NES. P1 THEN GOTO LOOP
$ FOUND == PID
$ WRITE SYS$OUTPUT "FINDPID ", P1, " ", PID, " ", F$GETJPI(PID, "STATE"), -
	" MODE ", F$GETJPI(PID, "MODE"), " JOBTYPE ", F$GETJPI(PID, "JOBTYPE"), -
	" OWNER ", F$GETJPI(PID, "OWNER"), " MASTER ", F$GETJPI(PID, "MASTER_PID")
$ WRITE SYS$OUTPUT "FINDPID ", P1, " USER ", F$GETJPI(PID, "USERNAME"), -
	" UIC ", F$GETJPI(PID, "UIC"), " PRIB ", F$GETJPI(PID, "PRIB"), -
	" TT [", F$GETJPI(PID, "TERMINAL"), "] IMAGE ", F$GETJPI(PID, "IMAGNAME")
$ EXIT
$ NONE:
$ WRITE SYS$OUTPUT "FINDPID ", P1, " none"
$ EXIT
