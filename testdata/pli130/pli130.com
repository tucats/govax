$ ! PLI130.COM - Phase 130's probe: a condition signaled in an AST routine
$ ! (testdata/pli130/README.md). Run it with the exchange volume's
$ ! [000000] as the default directory:
$ !
$ !     @PLI130/OUTPUT=PLI130.LOG
$ !
$ SET NOON
$ SET VERIFY
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME")
$ MACRO/NOLIST PLI130
$ LINK/NOMAP PLI130
$ DEFINE/USER SYS$OUTPUT PLI130-VAX.TXT
$ RUN PLI130
$ TYPE PLI130-VAX.TXT
$ EXIT
