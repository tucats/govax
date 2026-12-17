$ ! DEV192S.COM - dev192's look at one device (README.md): P1 is the
$ ! device, or a logical name for it. Its profile (SHOW SECURITY), its
$ ! $GETDVI items, a line each ("?" where F$GETDVI refuses one), and SHOW
$ ! DEVICE/FULL. A device the system hasn't is "#NODEV".
$ SET NOON
$ D = P1
$ IF .NOT. F$GETDVI(D, "EXISTS")
$ THEN
$   WRITE SYS$OUTPUT "#NODEV ", D
$   EXIT
$ ENDIF
$ WRITE SYS$OUTPUT "#DEV ", D
$ SHOW SECURITY/CLASS=DEVICE 'D'
$ ITEMS = "FULLDEVNAM,DEVCLASS,DEVTYPE,DEVCHAR,DEVCHAR2,SHR,SPL,ALL,MNT," + -
          "AVL,OWNUIC,PID,VPROT,REFCNT"
$ I = 0
$LOOP:
$ ITEM = F$ELEMENT(I, ",", ITEMS)
$ IF ITEM .EQS. "," THEN GOTO FULL
$ V = "?"
$ V = F$GETDVI(D, ITEM)
$ IF F$TYPE(V) .EQS. "INTEGER" THEN V = F$FAO("%X!XL", V)
$ WRITE SYS$OUTPUT "#  ", ITEM, " = ", V
$ I = I + 1
$ GOTO LOOP
$FULL:
$ SHOW DEVICE/FULL 'D'
$ EXIT
