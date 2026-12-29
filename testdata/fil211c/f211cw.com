$ ! F211CW.COM - the second follow-up to Phase 211's files probe
$ ! (README.md): where the file system puts files that the first
$ ! follow-up didn't make, on a blank volume, DUA2:. P1 is
$ ! INITIALIZE's qualifiers, P2 says which run, and P3 is the number
$ ! of files:
$ !
$ !   PLAIN    P3 files of 8 blocks that needn't be contiguous, each
$ !            made by CREATE/FDL
$ !   COPIED   P3 files made by COPY with no qualifier
$ !   CONTIG   P3 files made by COPY/CONTIGUOUS (for a volume whose
$ !            clusters are not one block)
$ !   HOLES    twenty contiguous files; four of them deleted; files of
$ !            each kind made; the volume dismounted and mounted; and
$ !            files of each kind made again
$ !
$ ! A file's header is dumped to a file, which is then searched for
$ ! the file's name and its blocks' place. VMS 7.1's DUMP/OUTPUT makes
$ ! a version of its output for each file that a wildcard finds, so
$ ! every version is searched.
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
$ FROM = 1
$ TO = F$INTEGER(P3)
$ GOTO 'P2'
$PLAIN:
$ HOW = "P"
$ GOSUB MAKE
$ GOTO DONE
$COPIED:
$ HOW = "D"
$ GOSUB MAKE
$ GOTO DONE
$CONTIG:
$ HOW = "C"
$ GOSUB MAKE
$ GOTO DONE
$HOLES:
$ TO = 20
$ HOW = "C"
$ GOSUB MAKE
$ WRITE SYS$OUTPUT "twenty contiguous files:"
$ GOSUB FILES
$ DELETE 'D'[F]F0005.DAT;*,F0010.DAT;*,F0011.DAT;*,F0012.DAT;*
$ WRITE SYS$OUTPUT "0005 and 0010 to 0012 deleted; free: ",F$GETDVI(D,"FREEBLOCKS")
$ FROM = 21
$ TO = 23
$ HOW = "C"
$ GOSUB MAKE
$ FROM = 24
$ TO = 24
$ HOW = "B"
$ GOSUB MAKE
$ FROM = 25
$ TO = 27
$ HOW = "P"
$ GOSUB MAKE
$ WRITE SYS$OUTPUT "0021 to 0023 contiguous, 0024 contiguous of 16 blocks, 0025 to 0027 plain:"
$ GOSUB FILES
$ DISMOUNT/NOUNLOAD 'D'
$ MOUNT/NOASSIST 'D' F211W
$ WRITE SYS$OUTPUT "dismounted and mounted; free: ",F$GETDVI(D,"FREEBLOCKS")
$ FROM = 28
$ TO = 30
$ HOW = "C"
$ GOSUB MAKE
$ FROM = 31
$ TO = 31
$ HOW = "B"
$ GOSUB MAKE
$ FROM = 32
$ TO = 34
$ HOW = "P"
$ GOSUB MAKE
$ WRITE SYS$OUTPUT "0028 to 0030 contiguous, 0031 contiguous of 16 blocks, 0032 to 0034 plain:"
$ GOSUB FILES
$ GOTO INDEX
$DONE:
$ WRITE SYS$OUTPUT N," files made"
$ GOSUB FILES
$INDEX:
$ WRITE SYS$OUTPUT "the index file:"
$ F = D + "[000000]INDEXF.SYS"
$ GOSUB PLACE
$ DISMOUNT/NOUNLOAD 'D'
$ EXIT
$ !
$ ! MAKE makes the files FROM to TO, each as HOW says: C, a contiguous
$ ! copy of the template; B, a contiguous copy with 16 blocks; D, a
$ ! copy with no qualifier; P, CREATE/FDL, 8 blocks that needn't be
$ ! contiguous.
$MAKE:
$ N = FROM
$MAKE1:
$ NAME = D + "[F]F" + F$FAO("!4ZL",N) + ".DAT"
$ IF HOW .EQS. "C" THEN COPY/CONTIGUOUS 'D'[000000]H8.DAT 'NAME'
$ IF HOW .EQS. "B" THEN COPY/CONTIGUOUS/ALLOCATION=16 'D'[000000]H8.DAT 'NAME'
$ IF HOW .EQS. "D" THEN COPY 'D'[000000]H8.DAT 'NAME'
$ IF HOW .EQS. "P" THEN CREATE/FDL=F211W.FDL 'NAME'
$ IF N .GE. TO THEN RETURN
$ N = N + 1
$ GOTO MAKE1
$ !
$ ! FILES shows every file's place, and the volume's free blocks.
$FILES:
$ WRITE SYS$OUTPUT "the files:"
$ F = D + "[F]F*.DAT"
$ GOSUB PLACE
$ WRITE SYS$OUTPUT "end of the files; free: ",F$GETDVI(D,"FREEBLOCKS")
$ RETURN
$PLACE:
$ DUMP/HEADER/BLOCK=COUNT:0/OUTPUT=F211W.TMP 'F'
$ SEARCH/NOHEADING F211W.TMP;* "Dump of file","LBN:"
$ DELETE F211W.TMP;*
$ RETURN
