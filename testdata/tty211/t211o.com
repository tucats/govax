$ ! T211O.COM - Phase 211's terminal probe (README.md): twelve lines, a
$ ! second apart, for Ctrl/O to turn off and on.
$ N = 0
$LOOP:
$ N = N + 1
$ WRITE SYS$OUTPUT F$FAO("t211o line !2ZL",N)
$ WAIT 00:00:01
$ IF N .LT. 12 THEN GOTO LOOP
$ WRITE SYS$OUTPUT "t211o done"
$ EXIT
