$ ! PLI135.COM - Phase 135's probe round (testdata/pli135/README.md):
$ ! P1, Phase 130's AST probe (PLI130.COM, run as it is); P2, complex
$ ! products and quotients; P3, the shared messages' texts. Run it with
$ ! the exchange volume's [000000] as the default directory:
$ !
$ !     @PLI135/OUTPUT=PLI135.LOG
$ !
$ SET NOON
$ SET VERIFY
$ WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("HW_NAME")
$ @PLI130/OUTPUT=PLI130.LOG
$ MACRO/NOLIST CMPLX135
$ LINK/NOMAP CMPLX135
$ DEFINE/USER SYS$OUTPUT CMPLX135-VAX.TXT
$ RUN CMPLX135
$ MACRO/NOLIST SHR135
$ LINK/NOMAP SHR135
$ DEFINE/USER SYS$OUTPUT SHR135-VAX.TXT
$ RUN SHR135
$ DIRECTORY/SIZE *.TXT
$ EXIT
