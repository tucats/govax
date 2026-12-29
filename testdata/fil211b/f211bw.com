$ ! F211BW.COM - the follow-up to Phase 211's files probe (README.md):
$ ! where the file system puts each of a run of 8-block files, made one
$ ! at a time on a blank volume, DUA2:. P1 is INITIALIZE's qualifiers,
$ ! and P2 the number of files.
$ !
$ ! Each file's header is dumped to a file, which is then searched for
$ ! the file's name and its blocks' place. VMS 7.1's DUMP/OUTPUT makes
$ ! a version of its output for each file that a wildcard finds
$ ! (testdata/fil211's W01), so every version is searched: the files
$ ! come newest first there, and in the order of their names where
$ ! DUMP writes one file.
$ SET NOON
$ D = "DUA2:"
$ IF F$GETDVI(D,"MNT") THEN DISMOUNT/NOUNLOAD 'D'
$ INITIALIZE'P1' 'D' F211W
$ MOUNT/NOASSIST 'D' F211W
$ ! The directory is made big enough first, so that it never moves.
$ CREATE/DIRECTORY/ALLOCATION=100 'D'[F]
$ ! The template: 8 blocks of fixed 128-byte records, allocated its
$ ! size and no more (F211W.FDL).
$ CREATE/FDL=F211W.FDL 'D'[000000]H8.DAT
$ OPEN/APPEND X 'D'[000000]H8.DAT
$ N = 0
$H8:
$ N = N + 1
$ WRITE X F$FAO("!4ZL!124*H",N)
$ IF N .LT. 32 THEN GOTO H8
$ CLOSE X
$ WRITE SYS$OUTPUT "the directory:"
$ F = D + "[000000]F.DIR"
$ GOSUB PLACE
$ WRITE SYS$OUTPUT "the template:"
$ F = D + "[000000]H8.DAT"
$ GOSUB PLACE
$ WRITE SYS$OUTPUT "free at the start: ",F$GETDVI(D,"FREEBLOCKS")
$ N = 0
$FILL:
$ N = N + 1
$ COPY/CONTIGUOUS 'D'[000000]H8.DAT 'D'[F]F'F$FAO("!4ZL",N)'.DAT
$ IF $STATUS .AND. N .LT. 'P2' THEN GOTO FILL
$ WRITE SYS$OUTPUT N," files made; free: ",F$GETDVI(D,"FREEBLOCKS")
$ WRITE SYS$OUTPUT "the files:"
$ F = D + "[F]F*.DAT"
$ GOSUB PLACE
$ WRITE SYS$OUTPUT "the index file:"
$ F = D + "[000000]INDEXF.SYS"
$ GOSUB PLACE
$ DISMOUNT/NOUNLOAD 'D'
$ EXIT
$PLACE:
$ DUMP/HEADER/BLOCK=COUNT:0/OUTPUT=F211W.TMP 'F'
$ SEARCH/NOHEADING F211W.TMP;* "Dump of file","LBN:"
$ DELETE F211W.TMP;*
$ RETURN
