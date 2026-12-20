$ ! U196.COM - housekeeping for Phase 196's probe (README.md), so that
$ ! the lines bck196.script types fit the screen. "U" is "@U196" in
$ ! the probe's directory (BCK196.COM defines it).
$ !
$ !   U TREE              make [.T196...], the files the save sets hold
$ !   U FAT file r l m    FAT196 the file, its record format r, LRL l,
$ !                       and MRS m set (a value of "" leaves a field)
$ !   U RAT file a        FAT196 the file, its record attributes byte a
$ !   U ZAP dir           delete the tree [.dir...] and dir.DIR
$ !
$ ! The tree is the same wherever it is made, so a save set govax made
$ ! of it (G196.BCK) compares with VMS's own:
$ !
$ !   [.T196]A.TXT        three lines; an ACL entry
$ !   [.T196]B.DAT        300 lines, so that a file spans blocks
$ !   [.T196.SUB1]C.TXT   one line
$ !   [.T196.SUB2]D.TXT   one line
$ !
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ GOTO 'P1'
$ !
$TREE:
$ CREATE/DIRECTORY [.T196]
$ CREATE/DIRECTORY [.T196.SUB1]
$ CREATE/DIRECTORY [.T196.SUB2]
$ OPEN/WRITE F [.T196]A.TXT
$ WRITE F "ALPHA, the first line of A.TXT"
$ WRITE F "BRAVO, the second"
$ WRITE F "CHARLIE, the third"
$ CLOSE F
$ SET SECURITY/ACL=(IDENTIFIER=[1,4],ACCESS=READ+WRITE) [.T196]A.TXT
$ OPEN/WRITE F [.T196]B.DAT
$ N = 1
$TREE_LOOP:
$ WRITE F F$FAO("Record !3ZL of B.DAT: the quick brown fox jumps over the lazy dog", N)
$ N = N + 1
$ IF N .LE. 300 THEN GOTO TREE_LOOP
$ CLOSE F
$ OPEN/WRITE F [.T196.SUB1]C.TXT
$ WRITE F "C.TXT, in SUB1"
$ CLOSE F
$ OPEN/WRITE F [.T196.SUB2]D.TXT
$ WRITE F "D.TXT, in SUB2"
$ CLOSE F
$ EXIT
$ !
$FAT:
$ FAT_RFM == P3
$ FAT_LRL == P4
$ FAT_MRS == P5
$ FAT196 'P2'
$ S = $STATUS
$ DELETE/SYMBOL/GLOBAL FAT_RFM
$ DELETE/SYMBOL/GLOBAL FAT_LRL
$ DELETE/SYMBOL/GLOBAL FAT_MRS
$ EXIT S
$ !
$RAT:
$ FAT_RAT == P3
$ FAT196 'P2'
$ S = $STATUS
$ DELETE/SYMBOL/GLOBAL FAT_RAT
$ EXIT S
$ !
$ZAP:
$ IF F$SEARCH(P2 + ".DIR") .EQS. "" THEN EXIT
$ SET PROTECTION=(S:RWED,O:RWED) [.'P2'...]*.*;*
$ SET PROTECTION=(S:RWED,O:RWED) 'P2'.DIR;1
$ DELETE [.'P2'...]*.*;*/EXCLUDE=*.DIR
$ZAP_NEXT:
$ LAST = ""
$ZAP_DEEPEST:
$ D = F$SEARCH("[.''P2'...]*.DIR;*")
$ IF D .EQS. "" THEN GOTO ZAP_FOUND
$ LAST = D
$ GOTO ZAP_DEEPEST
$ZAP_FOUND:
$ IF LAST .EQS. "" THEN GOTO ZAP_EMPTY
$ DELETE 'LAST'
$ GOTO ZAP_NEXT
$ZAP_EMPTY:
$ DELETE 'P2'.DIR;1
$ EXIT
