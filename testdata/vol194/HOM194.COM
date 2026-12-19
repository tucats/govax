$ ! HOM194.COM - vol194's look at a volume (README.md). P1 is the
$ ! device (DUA2:). The home block, INDEXF.SYS's VBN 2, read as a
$ ! record and decoded a field at a time; any byte of its reserved
$ ! areas that isn't zero; then SECURITY.SYS's first record, the
$ ! volume's profile, as its header and its items. Each line starts
$ ! with "#HOM" or "#SEC". A file that can't be read says so.
$ SET NOON
$ D = P1
$ OPEN/READ/SHARE=WRITE/ERROR=NOIX IX 'D'[000000]INDEXF.SYS
$ READ/ERROR=NOREAD IX B
$ READ/ERROR=NOREAD IX H
$ CLOSE IX
$ WRITE SYS$OUTPUT "#HOM ", D, " length ", F$LENGTH(H)
$ IF F$LENGTH(H) .LT. 512 THEN GOTO SEC
$ CALL W STRUCLEV 12
$ CALL W CLUSTER 14
$ CALL W HOMEVBN 16
$ CALL W VOLCHAR 42
$ CALL L VOLOWNER 44
$ CALL W PROTECT 52
$ CALL W FILEPROT 54
$ CALL W RECPROT 56
$ CALL B WINDOW 68
$ CALL B LRU_LIM 69
$ CALL W EXTEND 70
$ CALL Q RETAINMIN 72
$ CALL Q RETAINMAX 80
$ CALL Q REVDATE 88
$ CALL Q CREDATE 60
$ CALL L SERIALNUM 456
$ CALL T STRUCNAME 460
$ CALL T VOLNAME 472
$ CALL T OWNERNAME 484
$ CALL T FORMAT 496
$ ! The reserved areas: 48 to 51, 96 to 455 (the security classes and
$ ! the reserved bytes after them), and 508 and 509.
$ CALL Z 48 51
$ CALL Z 96 455
$ CALL Z 508 509
$ GOTO SEC
$NOIX:
$ WRITE SYS$OUTPUT "#HOM ", D, " INDEXF.SYS not opened ", $STATUS
$ GOTO SEC
$NOREAD:
$ WRITE SYS$OUTPUT "#HOM ", D, " INDEXF.SYS not read ", $STATUS
$ CLOSE IX
$SEC:
$ OPEN/READ/SHARE=WRITE/ERROR=NOSEC SC 'D'[000000]SECURITY.SYS
$ READ/ERROR=NOSREAD SC S
$ CLOSE SC
$ N = F$LENGTH(S)
$ WRITE SYS$OUTPUT "#SEC ", D, " length ", N
$ IF N .LT. 24 THEN EXIT
$ HX = ""
$ I = 0
$HDR:
$ HX = HX + F$FAO("!XB", F$CVUI(I*8, 8, S))
$ I = I + 1
$ IF I .LT. 24 THEN GOTO HDR
$ WRITE SYS$OUTPUT "#SEC header ", HX
$ TOTAL = F$CVUI(64, 32, S)
$ IF TOTAL .GT. N THEN TOTAL = N
$ OFF = 24
$ITEM:
$ IF OFF + 4 .GT. TOTAL THEN EXIT
$ TYP = F$CVUI(OFF*8, 16, S)
$ LEN = F$CVUI(OFF*8+16, 16, S)
$ IF LEN .LT. 4 .OR. OFF + LEN .GT. TOTAL
$ THEN
$   WRITE SYS$OUTPUT "#SEC item at ", OFF, F$FAO(" type %X!XW length !UL", TYP, LEN), " ends the list"
$   EXIT
$ ENDIF
$ HX = ""
$ I = OFF + 4
$VAL:
$ IF I .GE. OFF + LEN THEN GOTO SHOWI
$ HX = HX + F$FAO("!XB", F$CVUI(I*8, 8, S))
$ I = I + 1
$ GOTO VAL
$SHOWI:
$ WRITE SYS$OUTPUT "#SEC item", F$FAO(" type %X!XW length !UL ", TYP, LEN), HX
$ OFF = OFF + LEN
$ GOTO ITEM
$NOSEC:
$ WRITE SYS$OUTPUT "#SEC ", D, " SECURITY.SYS not opened ", $STATUS
$ EXIT
$NOSREAD:
$ WRITE SYS$OUTPUT "#SEC ", D, " SECURITY.SYS not read ", $STATUS
$ CLOSE SC
$ EXIT
$ !
$ ! B, W, L: the byte, word, or longword at P2, named P1, in hex.
$B: SUBROUTINE
$ WRITE SYS$OUTPUT "#HOM ", P1, " = ", F$FAO("%X!XB", F$CVUI(P2*8, 8, H))
$ ENDSUBROUTINE
$W: SUBROUTINE
$ WRITE SYS$OUTPUT "#HOM ", P1, " = ", F$FAO("%X!XW", F$CVUI(P2*8, 16, H))
$ ENDSUBROUTINE
$L: SUBROUTINE
$ WRITE SYS$OUTPUT "#HOM ", P1, " = ", F$FAO("%X!XL", F$CVUI(P2*8, 32, H))
$ ENDSUBROUTINE
$ ! Q: the quadword at P2, its high longword first.
$Q: SUBROUTINE
$ WRITE SYS$OUTPUT "#HOM ", P1, " = ", F$FAO("%X!XL!XL", F$CVUI(P2*8+32, 32, H), F$CVUI(P2*8, 32, H))
$ ENDSUBROUTINE
$ ! T: the 12 bytes of text at P2, in quotes.
$T: SUBROUTINE
$ WRITE SYS$OUTPUT "#HOM ", P1, " = """, F$EXTRACT(P2, 12, H), """"
$ ENDSUBROUTINE
$ ! Z: each byte from P1 to P2 that isn't zero.
$Z: SUBROUTINE
$ I = P1
$ZL:
$ V = F$CVUI(I*8, 8, H)
$ IF V .NE. 0 THEN WRITE SYS$OUTPUT "#HOM byte ", I, F$FAO(" = %X!XB", V)
$ I = I + 1
$ IF I .LE. P2 THEN GOTO ZL
$ ENDSUBROUTINE
