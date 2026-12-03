$ ! CLI142B.COM - Phase 142's probe: the batch job CLI142.COM submits,
$ ! for a qualifier's BATCH clause. Written by testdata/cli142/gen.go. P1
$ ! is the exchange volume's device.
$ SET NOON
$ SET VERIFY
$ DEFINE CLI142$DIR 'P1'[CLI142]
$ DEFINE CLI142$LOG 'P1'[CLI142LOG]
$ WRITE SYS$OUTPUT "MODE ", F$MODE()
$ SET COMMAND CLI142$DIR:CLI142A
$ !
$ WRITE SYS$OUTPUT "######## BATCH"
$ WRITE SYS$OUTPUT "#### CASE B01: a BATCH qualifier, in a batch job"
$ CLIQ_ITEMS == "@BQ,@DQ"
$ CLIQ_LOCAL == ""
$ QA
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "#### CASE B02: a BATCH qualifier negated"
$ CLIQ_ITEMS == "@BQ"
$ CLIQ_LOCAL == ""
$ QA/NOBQ
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "#### CASE B03: a BATCH qualifier given"
$ CLIQ_ITEMS == "@BQ"
$ CLIQ_LOCAL == ""
$ QA/BQ
$ S = $STATUS
$ WRITE SYS$OUTPUT "STATUS ", S, " ", F$MESSAGE(S)
$ WRITE SYS$OUTPUT "CLI142B FINISHED"
$ EXIT
