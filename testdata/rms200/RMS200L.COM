$ ! RMS200L.COM - rms200's look at files (README.md): P1 is a file
$ ! specification, wildcards allowed. Each file F$SEARCH finds, in its
$ ! order, then its F$FILE_ATTRIBUTES items, a line each ("?" where
$ ! F$FILE_ATTRIBUTES refuses one), then F$PARSE's fields of the name.
$ SET NOON
$ ITEMS = "ALQ,BDT,BKS,BLS,CBT,CDT,CTG,DEQ,DID,DVI,EDT,EOF,FFB,FID," + -
          "FSZ,GBC,GRP,KNOWN,LRL,MBM,MRN,MRS,NOA,NOK,ORG,PRO,PVN,RAT," + -
          "RCK,RDT,RFM,RVN,UIC,VERLIMIT,WCK,DIRECTORY,ERASE,NOBACKUP"
$ N = 0
$NEXT:
$ F = F$SEARCH(P1)
$ IF F .EQS. "" THEN GOTO DONE
$ N = N + 1
$ WRITE SYS$OUTPUT "#FILE ", F
$ I = 0
$LOOP:
$ ITEM = F$ELEMENT(I, ",", ITEMS)
$ IF ITEM .EQS. "," THEN GOTO PARSE
$ V = "?"
$ V = F$FILE_ATTRIBUTES(F, ITEM)
$ IF F$TYPE(V) .EQS. "INTEGER" THEN V = F$STRING(V)
$ WRITE SYS$OUTPUT "#  ", ITEM, " = ", V
$ I = I + 1
$ GOTO LOOP
$PARSE:
$ WRITE SYS$OUTPUT "#  PARSE = ", F$PARSE(F,,,"DEVICE"), " ", -
        F$PARSE(F,,,"DIRECTORY"), " ", F$PARSE(F,,,"NAME"), " ", -
        F$PARSE(F,,,"TYPE"), " ", F$PARSE(F,,,"VERSION")
$ GOTO NEXT
$DONE:
$ WRITE SYS$OUTPUT "#FILES ", N
