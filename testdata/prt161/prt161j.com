$ ! PRT161J.COM - Phase 161's batch job, whose log is printed.
$ ! Written by testdata/prt161/gen.go.
$ WRITE SYS$OUTPUT "PRT161J ran as ", F$GETJPI("","USERNAME"), " in ", F$ENVIRONMENT("PROCEDURE")
$ WRITE SYS$OUTPUT "A line in Mixed Case, for the printer"
$ SHOW SYMBOL P1
$ IF P1 .EQS. "FAIL" THEN EXIT %X00018292
$ EXIT 1
