$ ! MNT193D.COM - mnt193's look at a drive (README.md): P1 is the
$ ! device. F$GETDVI's items for it, a line each ("?" where F$GETDVI
$ ! refuses one), and the VOLUMES the process running this counts.
$ SET NOON
$ D = P1
$ ITEMS = "EXISTS,MNT,DMT,ALL,AVL,SWL,MOUNTCNT,REFCNT,TRANSCNT,OWNUIC," + -
          "PID,VPROT,VOLNAM,LOGVOLNAM,DEVCHAR"
$ WRITE SYS$OUTPUT "#DVI ", D
$ I = 0
$LOOP:
$ ITEM = F$ELEMENT(I, ",", ITEMS)
$ IF ITEM .EQS. "," THEN GOTO JPI
$ V = "?"
$ V = F$GETDVI(D, ITEM)
$ IF F$TYPE(V) .EQS. "INTEGER" THEN V = F$FAO("%X!XL", V)
$ WRITE SYS$OUTPUT "#  ", ITEM, " = ", V
$ I = I + 1
$ GOTO LOOP
$JPI:
$ WRITE SYS$OUTPUT "#  VOLUMES = ", F$GETJPI("", "VOLUMES")
$ EXIT
