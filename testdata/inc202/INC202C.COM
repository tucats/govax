$ ! INC202C.COM - inc202's changes to the source volume between its
$ ! backups (README.md): P1 the round, 1 or 2, P2 the volume ("DUA2:").
$ !
$ ! Round 1: a new file, a file appended to, a file deleted, a file
$ ! renamed into another directory, a new directory and a file in it, a
$ ! new version of a file.
$ ! Round 2: the new file appended to again, the new directory and its
$ ! file deleted, a file deleted and another made in a subdirectory, a
$ ! file's protection changed and nothing else.
$ D = P2
$ IF P1 .EQ. 2 THEN GOTO ROUND2
$ CALL TEXT 'D'[A]NEW.TXT 2 NEW1
$ OPEN/APPEND OUT 'D'[B]CHG.TXT
$ WRITE OUT "CHG appended in round 1"
$ CLOSE OUT
$ DELETE 'D'[A]GONE.TXT;*
$ RENAME 'D'[A]REN.TXT;1 'D'[B]REN.TXT;1
$ CREATE/DIRECTORY 'D'[C]
$ CALL TEXT 'D'[C]C1.TXT 2 C1
$ CALL TEXT 'D'[A]V.TXT 1 V3
$ EXIT
$ ROUND2:
$ OPEN/APPEND OUT 'D'[A]NEW.TXT
$ WRITE OUT "NEW appended in round 2"
$ CLOSE OUT
$ DELETE 'D'[C]C1.TXT;*
$ SET SECURITY/PROTECTION=(O:RWED) 'D'[000000]C.DIR;1
$ DELETE 'D'[000000]C.DIR;1
$ DELETE 'D'[A.SUB]S1.TXT;*
$ CALL TEXT 'D'[A.SUB]S2.TXT 1 S2
$ SET SECURITY/PROTECTION=(W:R) 'D'[B]B1.TXT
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
