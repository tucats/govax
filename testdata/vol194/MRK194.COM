$ ! MRK194.COM - vol194's marked file (README.md). P1 is the file to
$ ! write, P2 the marker. Eighty records, each the marker repeated to
$ ! at least 220 characters (WRITE takes a symbol of 255 at most), so
$ ! that every block of the file holds the whole marker at least once
$ ! and LB194's FIND counts each block.
$ SET NOON
$ R = ""
$RL:
$ R = R + P2
$ IF F$LENGTH(R) .LT. 220 THEN GOTO RL
$ OPEN/WRITE MF 'P1'
$ N = 0
$WL:
$ WRITE MF R
$ N = N + 1
$ IF N .LT. 80 THEN GOTO WL
$ CLOSE MF
$ EXIT
