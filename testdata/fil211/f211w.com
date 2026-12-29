$ ! F211W.COM - Phase 211's files probe (README.md): where the file
$ ! system puts each of a run of 8-block files, made one at a time on a
$ ! blank volume, DUA2:. P1 is INITIALIZE's qualifiers, and P2 the
$ ! number of files. The procedure shows each file's first block (one
$ ! "Count: 8 LBN: n" line for a file, in the order they were made),
$ ! then the index file's pieces and the free blocks.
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
$ DIRECTORY/SIZE=ALL 'D'[000000]H8.DAT
$ WRITE SYS$OUTPUT "free at the start: ",F$GETDVI(D,"FREEBLOCKS")
$ N = 0
$FILL:
$ N = N + 1
$ COPY/CONTIGUOUS 'D'[000000]H8.DAT 'D'[F]F'F$FAO("!4ZL",N)'.DAT
$ IF $STATUS .AND. N .LT. 'P2' THEN GOTO FILL
$ WRITE SYS$OUTPUT N," files made; free: ",F$GETDVI(D,"FREEBLOCKS")
$ DUMP/HEADER/BLOCK=COUNT:0/OUTPUT=F211W.TMP 'D'[F]F*.DAT
$ SEARCH F211W.TMP "LBN:"
$ WRITE SYS$OUTPUT "the index file:"
$ DUMP/HEADER/BLOCK=COUNT:0/OUTPUT=F211W.TMP 'D'[000000]INDEXF.SYS
$ SEARCH F211W.TMP "LBN:","End of file block","Highest block"
$ WRITE SYS$OUTPUT "the directory and the template:"
$ DUMP/HEADER/BLOCK=COUNT:0/OUTPUT=F211W.TMP 'D'[000000]F.DIR,H8.DAT
$ SEARCH F211W.TMP "LBN:"
$ DELETE F211W.TMP;*
$ DISMOUNT/NOUNLOAD 'D'
$ EXIT
