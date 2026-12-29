$ ! D211BMR.COM - Phase 211's DCL probe, round 2 (README.md): the
$ ! reader of the mailbox D211_MBX, run in a subprocess with its output
$ ! to a log. It reads until a record STOP and one more read after it,
$ ! and counts each end of file that a read finds.
$ SET NOON
$ OPEN/READ MR D211_MBX
$ WRITE SYS$OUTPUT "READER: OPEN ",$STATUS
$ N = 0
$ LAST = 0
$LOOP:
$ READ/END_OF_FILE=EOF/ERROR=ERR MR LINE
$ WRITE SYS$OUTPUT "READER: READ >",LINE,"<"
$ IF LAST THEN GOTO DONE
$ IF LINE .EQS. "STOP" THEN LAST = 1
$ GOTO LOOP
$EOF:
$ N = N + 1
$ WRITE SYS$OUTPUT "READER: END OF FILE ",N," ",$STATUS
$ IF LAST THEN GOTO DONE
$ IF N .LT. 8 THEN GOTO LOOP
$ GOTO DONE
$ERR:
$ WRITE SYS$OUTPUT "READER: ERROR ",$STATUS
$DONE:
$ CLOSE MR
$ WRITE SYS$OUTPUT "READER: CLOSED ",$STATUS
$ EXIT
