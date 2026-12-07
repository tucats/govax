$ ! PWD153B.COM - Phase 153's batch job (case J01): says whose it is.
$ WRITE SYS$OUTPUT "PWD153B ran as ", F$GETJPI("","USERNAME")
$ EXIT
