$ ! D211BU.COM - Phase 211's DCL probe, round 2 (README.md): the two
$ ! disks dismounted, each as many times as it was mounted. A volume
$ ! that MOUNT/SHARE mounted again needs a DISMOUNT for each mount.
$ SET NOON
$ N = 0
$LOOP:
$ IF .NOT. (F$GETDVI("DUA2:","MNT") .OR. F$GETDVI("DUA3:","MNT")) THEN GOTO DONE
$ N = N + 1
$ IF F$GETDVI("DUA3:","MNT") THEN DISMOUNT/NOUNLOAD DUA3:
$ IF F$GETDVI("DUA2:","MNT") THEN DISMOUNT/NOUNLOAD DUA2:
$ WAIT 00:00:01
$ IF N .LT. 6 THEN GOTO LOOP
$DONE:
$ WRITE SYS$OUTPUT "rounds of DISMOUNT: ",N,"; mounted now: DUA2 ", -
	F$GETDVI("DUA2:","MNT")," DUA3 ",F$GETDVI("DUA3:","MNT")
$ EXIT
