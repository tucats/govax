$ ! L155.COM - Phase 155's probe: its directory, holder, and libraries.
$ ! Run at the console, from the exchange volume:
$ !
$ !     $ @DUA1:[000000]L155
$ !
$ ! It makes SYS$SYSDEVICE:[L155], copies the probe's files there,
$ ! assembles and links LBR155H (the holder) and the LINK case's
$ ! program, makes the text library L155.TLB (module ONE) and the object
$ ! library L155O.OLB (module SUB155), defines HOLD, and leaves the
$ ! default there (testdata/lbr155/README.md).
$ !
$ SET NOON
$ CREATE/DIRECTORY SYS$SYSDEVICE:[L155]
$ SET DEFAULT SYS$SYSDEVICE:[L155]
$ DELETE *.*;*
$ COPY DUA1:[000000]*.* []
$ MACRO LBR155H
$ LINK LBR155H
$ MACRO SUB155
$ MACRO MAIN155
$ LIBRARY/CREATE/TEXT L155 ONE.TXT
$ LIBRARY/CREATE/OBJECT L155O SUB155
$ HOLD :== $SYS$SYSDEVICE:[L155]LBR155H
$ DIRECTORY
$ LIBRARY/TEXT/LIST L155
$ LIBRARY/OBJECT/LIST L155O
$ SHOW TIME
