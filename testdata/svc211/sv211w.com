$ ! SV211W.COM - the process that Phase 211's services probe (README.md)
$ ! forces to exit. svc211.script runs it in a subprocess, its output to
$ ! a log, and SV211's case FO calls $FORCEX for that process.
$ !
$ !   @SV211W          waits twelve seconds with no image (WAIT is
$ !                    DCL's own), then runs two images
$ !   @SV211W IMAGE    runs an image that hibernates, then another
$ !
$ ! Each line that begins WAITER: shows $STATUS as the step before it
$ ! left it.
$ SET NOON
$ IF P1 .EQS. "IMAGE" THEN GOTO IMAGE
$ WRITE SYS$OUTPUT "WAITER: NO IMAGE"
$ WAIT 00:00:12
$ WRITE SYS$OUTPUT "WAITER: WAITED ",$STATUS
$ SV HI
$ WRITE SYS$OUTPUT "WAITER: FIRST IMAGE ",$STATUS
$ SV HI
$ WRITE SYS$OUTPUT "WAITER: SECOND IMAGE ",$STATUS
$ EXIT
$IMAGE:
$ WRITE SYS$OUTPUT "WAITER: IMAGE"
$ SV FW
$ WRITE SYS$OUTPUT "WAITER: IMAGE ENDED ",$STATUS
$ SV HI
$ WRITE SYS$OUTPUT "WAITER: NEXT IMAGE ",$STATUS
$ EXIT
