$ ! DVI191.COM - mnt191's $GETDVI items of a drive (README.md): P1 is
$ ! the device. A line for each item, "?" where F$GETDVI refuses it.
$ SET NOON
$ D = P1
$ ITEMS = "EXISTS,AVL,MNT,ALL,SWL,DEVSTS,STS,DEVCHAR,VOLNAM,MAXBLOCK," + -
          "MEDIA_NAME,DEVTYPE,DEVCLASS"
$ WRITE SYS$OUTPUT "#DVI ", D
$ I = 0
$LOOP:
$ ITEM = F$ELEMENT(I, ",", ITEMS)
$ IF ITEM .EQS. "," THEN EXIT
$ V = "?"
$ V = F$GETDVI(D, ITEM)
$ IF F$TYPE(V) .EQS. "INTEGER" THEN V = F$FAO("%X!XL", V)
$ WRITE SYS$OUTPUT "#  ", ITEM, " = ", V
$ I = I + 1
$ GOTO LOOP
