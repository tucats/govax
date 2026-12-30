$ ! QU212J.COM - the counts of a DCL process, for Phase 212's quota
$ ! probe (README.md). quo212.script runs it as a procedure, in a
$ ! subprocess, as the input of a detached LOGINOUT, and as a batch job.
$ ! Each count is shown with its limit, count/limit.
$ !
$ !   @QU212J          the counts, and SHOW PROCESS/QUOTAS
$ !   @QU212J NEST     the same, then the counts one procedure deeper
$ !   @QU212J HOLD     the same, then a wait of six seconds, so that the
$ !                    process that started it can show its own counts
$ !                    meanwhile
$ SET NOON
$ WRITE SYS$OUTPUT "QU212J START ", F$MODE(), " [", P1, "] ", -
	F$GETJPI("","PRCNAM")
$ WRITE SYS$OUTPUT "AST ", F$GETJPI("","ASTCNT"), "/", F$GETJPI("","ASTLM"), -
	" BIO ", F$GETJPI("","BIOCNT"), "/", F$GETJPI("","BIOLM"), -
	" DIO ", F$GETJPI("","DIOCNT"), "/", F$GETJPI("","DIOLM")
$ WRITE SYS$OUTPUT "BYT ", F$GETJPI("","BYTCNT"), "/", F$GETJPI("","BYTLM"), -
	" FIL ", F$GETJPI("","FILCNT"), "/", F$GETJPI("","FILLM")
$ WRITE SYS$OUTPUT "TQ ", F$GETJPI("","TQCNT"), "/", F$GETJPI("","TQLM"), -
	" ENQ ", F$GETJPI("","ENQCNT"), "/", F$GETJPI("","ENQLM"), -
	" PRC ", F$GETJPI("","PRCCNT"), "/", F$GETJPI("","PRCLM")
$ IF P1 .EQS. "INNER" THEN GOTO DONE
$ SHOW PROCESS/QUOTAS
$ IF P1 .EQS. "NEST" THEN @QU212_DIR:QU212J INNER
$ IF P1 .EQS. "HOLD" THEN WAIT 00:00:06
$DONE:
$ WRITE SYS$OUTPUT "QU212J END [", P1, "]"
