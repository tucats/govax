$ ! S155.COM - Phase 155's second probe: its directory and files.
$ ! Run at the console, from the exchange volume:
$ !
$ !     $ @DUA1:[000000]S155
$ !
$ ! It makes SYS$SYSDEVICE:[S155], copies the probe's files there,
$ ! assembles and links S155M, makes the files the cases hold (S155L.OBJ
$ ! and S155X.EXE, copies of S155M's), the text library S155.TLB, and
$ ! the symbol TS, and leaves the default there
$ ! (testdata/shr155/README.md).
$ !
$ SET NOON
$ CREATE/DIRECTORY SYS$SYSDEVICE:[S155]
$ SET DEFAULT SYS$SYSDEVICE:[S155]
$ DELETE *.*;*
$ COPY DUA1:[000000]S155H.COM,S155M.MAR,S155C.COM,ONE.TXT,RD.TXT,UPD.TXT []
$ MACRO S155M
$ LINK S155M
$ COPY S155M.OBJ S155L.OBJ
$ COPY S155M.EXE S155X.EXE
$ LIBRARY/CREATE/TEXT S155 ONE.TXT
$ TS :== WRITE SYS$OUTPUT F$TIME(),$STATUS
$ DIRECTORY
$ SHOW TIME
