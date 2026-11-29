$ ! FOR114.COM - the Phase 114 probe: FORRTL's CONVERT= and CVT$CONVERT_FLOAT.
$ ! Written by testdata/for114/gen.go. Run it with the exchange volume's [000000]
$ ! as the default directory:
$ !
$ !     @FOR114/OUTPUT=FOR114.LOG
$ !
$ SET NOON
$ SET VERIFY
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME")
$ ! $CVTDEF's values (may fail if VMS 7.1 has no such macro).
$ MACRO/NOLIST DEF_CVT
$ ! The CVT$_ condition values and their texts (LINK may warn of names it lacks).
$ MACRO/NOLIST FOR114M
$ LINK/NOMAP FOR114M
$ RUN FOR114M
$ MACRO/NOLIST FOR114
$ LINK/NOMAP FOR114,FOR114/OPTIONS
$ ! Through a procedure with /OUTPUT, so that SYS$OUTPUT is a process-permanent file.
$ @FOR114B/OUTPUT=FOR114-VAX.TXT
$ SHOW SYMBOL $STATUS
$ SHOW LOGICAL FOR$CONVERT*
$ DIRECTORY/SIZE=ALL/DATE *.DAT,*.IDX
$ EXIT
