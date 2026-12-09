$ ! MSG157B.COM - Phase 157's batch job (testdata/msg157/README.md, case
$ ! B01): commands missing a required parameter, which a batch job can't
$ ! be prompted for.
$ SET NOON
$ SET DEFAULT 'F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")''F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")'
$ SET VERIFY
$ STS = "WRITE SYS$OUTPUT F$FAO(""STATUS %X!XL "", F$INTEGER($STATUS)), F$MESSAGE($STATUS)"
$ COPY
$ 'STS'
$ COPY T.TXT
$ 'STS'
$ DEFINE
$ 'STS'
$ DIRECTORY/OUTPUT
$ 'STS'
$ LINK
$ 'STS'
$ MACRO
$ 'STS'
$ LIBRARY
$ 'STS'
$ RUN
$ 'STS'
$ TYPE
$ 'STS'
$ OPEN F
$ 'STS'
$ SET DEFAULT
$ 'STS'
$ X =
$ 'STS'
$ EXIT
