$! WAITFOR.COM: waits until the file that P1 names exists, and, if P2
$! is given, the file that P2 names as well. The milestone's users
$! keep in step this way, each looking every tenth of a second.
$LOOP:
$ IF F$SEARCH(P1) .EQS. "" THEN GOTO AGAIN
$ IF P2 .EQS. "" THEN EXIT
$ IF F$SEARCH(P2) .NES. "" THEN EXIT
$AGAIN:
$ WAIT 0:0:0.10
$ GOTO LOOP
