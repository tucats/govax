$ ! S155H.COM - Phase 155's second probe: the holder. In a subprocess,
$ ! it opens file P2 in the way P1 names and keeps it open half an hour,
$ ! until the case STOPs it (testdata/shr155/README.md):
$ !
$ !     W    OPEN/WRITE, a new version, sharing nothing
$ !     WR   OPEN/WRITE/SHARE=READ
$ !     WW   OPEN/WRITE/SHARE=WRITE
$ !     RW   OPEN/READ/WRITE of the highest version, sharing nothing
$ !     R    OPEN/READ
$ !
$ ! A writer writes one record first. The log says when the file was
$ ! opened and with what $STATUS.
$ SET NOON
$ IF P1 .EQS. "W"  THEN OPEN/WRITE F 'P2'
$ IF P1 .EQS. "WR" THEN OPEN/WRITE/SHARE=READ F 'P2'
$ IF P1 .EQS. "WW" THEN OPEN/WRITE/SHARE=WRITE F 'P2'
$ IF P1 .EQS. "RW" THEN OPEN/READ/WRITE F 'P2'
$ IF P1 .EQS. "R"  THEN OPEN/READ F 'P2'
$ WRITE SYS$OUTPUT "S155H: ", P1, " ", P2, " opened at ", F$TIME(), " ", $STATUS
$ IF F$EXTRACT(0, 1, P1) .EQS. "W" THEN WRITE F "a record the holder wrote"
$ WAIT 00:30:00
$ CLOSE F
$ WRITE SYS$OUTPUT "S155H: closed at ", F$TIME()
