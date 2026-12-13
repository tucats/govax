$ ! STOPNAME.COM name - Phase 174's probe (testdata/run174/README.md):
$ ! stops each process called name, in any group, by its PID. It needs
$ ! WORLD for other users' processes.
$ SET NOON
$ CTX = ""
$ LOOP:
$ PID = F$PID(CTX)
$ IF PID .EQS. "" THEN EXIT
$ IF F$GETJPI(PID, "PRCNAM") .NES. P1 THEN GOTO LOOP
$ WRITE SYS$OUTPUT "STOPNAME ", P1, " ", PID
$ STOP/IDENTIFICATION='PID'
$ GOTO LOOP
