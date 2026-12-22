$ ! INC202M.COM - inc202's source volume (README.md): its directories
$ ! and files, made on the volume P1 names ("DUA2:"), each file's lines
$ ! the same on any system that runs this. [A] and [B] hold text files,
$ ! some of which INC202C.COM changes between the backups; [A]ACL.TXT
$ ! has an ACL, [A]V.TXT two versions, [A]BIG.DAT 60 blocks; [B]NOBAK.TXT
$ ! is marked NOBACKUP, [B]B1.TXT owned by [200,201], and [B]LOST.TXT
$ ! has its directory entry removed, a lost file; [B] keeps 3 versions.
$ D = P1
$ CREATE/DIRECTORY 'D'[A]
$ CREATE/DIRECTORY 'D'[A.SUB]
$ CREATE/DIRECTORY 'D'[B]
$ CALL TEXT 'D'[A]A1.TXT 3 A1
$ CALL TEXT 'D'[A]GONE.TXT 2 GONE
$ CALL TEXT 'D'[A]REN.TXT 2 REN
$ CALL TEXT 'D'[A]V.TXT 1 V1
$ CALL TEXT 'D'[A]V.TXT 1 V2
$ CALL TEXT 'D'[A]ACL.TXT 1 ACL
$ SET SECURITY/ACL=(IDENTIFIER=[200,201],ACCESS=READ) 'D'[A]ACL.TXT
$ CALL BIG 'D'[A]BIG.DAT 120
$ CALL TEXT 'D'[A.SUB]S1.TXT 2 S1
$ CALL TEXT 'D'[B]B1.TXT 4 B1
$ SET FILE/OWNER=[200,201] 'D'[B]B1.TXT
$ CALL TEXT 'D'[B]CHG.TXT 2 CHG
$ CALL TEXT 'D'[B]NOBAK.TXT 2 NOBAK
$ SET FILE/NOBACKUP 'D'[B]NOBAK.TXT
$ CALL TEXT 'D'[B]LOST.TXT 2 LOST
$ SET FILE/REMOVE 'D'[B]LOST.TXT;1
$ SET DIRECTORY/VERSION_LIMIT=3 'D'[B]
$ EXIT
$ !
$ ! TEXT file count word: file with count lines, "word line n".
$ TEXT: SUBROUTINE
$     OPEN/WRITE OUT 'P1'
$     N = 0
$ AGAIN:
$     N = N + 1
$     WRITE OUT P3, " line ", N
$     IF N .LT. 'P2' THEN GOTO AGAIN
$     CLOSE OUT
$     EXIT
$ ENDSUBROUTINE
$ !
$ ! BIG file count: file with count records of 250 bytes, each its
$ ! number, a space, and a letter that steps with the number, repeated
$ ! (bck201's MID.DAT and BIG1.DAT are made the same way).
$ BIG: SUBROUTINE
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
