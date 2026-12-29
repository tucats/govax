$ ! D211Y.COM - Phase 211's DCL probe (README.md): a procedure that a
$ ! Ctrl/Y interrupts. A command fails first, so that $STATUS is not a
$ ! success when the key is typed.
$ !
$ !   @D211Y          runs an image that never ends
$ !   @D211Y WAIT     waits a minute with no image
$ SET NOON
$ D211NOSUCHVERB
$ IF P1 .EQS. "WAIT" THEN GOTO NOIMAGE
$ D2 L
$ WRITE SYS$OUTPUT "Y after the image ",$STATUS
$ EXIT
$NOIMAGE:
$ WRITE SYS$OUTPUT "WAITING"
$ WAIT 00:01:00
$ WRITE SYS$OUTPUT "Y after the wait ",$STATUS
$ EXIT
