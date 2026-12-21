$ ! BCK201M.COM - bck201's data files (README.md), made in the current
$ ! directory: MID.DAT, 160 records, for the block and group sizes, and
$ ! BIG1.DAT and BIG2.DAT, 2800 records each, for a save set longer than
$ ! a reel of a million bytes. Each record is 250 bytes (WRITE takes an
$ ! item of 255 at most): its number, a space, and a letter that steps
$ ! with the number, repeated, so that the files are the same on any
$ ! system that runs this.
$ CALL MAKE MID.DAT 160
$ CALL MAKE BIG1.DAT 2800
$ CALL MAKE BIG2.DAT 2800
$ EXIT
$ !
$ ! MAKE file count: file with count records.
$ MAKE: SUBROUTINE
$     LETTERS = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
$     OPEN/WRITE OUT 'P1'
$     N = 0
$ AGAIN:
$     N = N + 1
$     L = F$EXTRACT(N - (N / 26) * 26, 1, LETTERS)
$     WRITE OUT F$FAO("!6ZL !243*" + L, N)
$     IF N .LT. 'P2' THEN GOTO AGAIN
$     CLOSE OUT
$     EXIT
$ ENDSUBROUTINE
