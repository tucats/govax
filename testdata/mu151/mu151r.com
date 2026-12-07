$ ! MU151R.COM - Phase 151's probe: a batch job, as SYSTEM, that asks the
$ ! operator for a reply (cases O05 and O07). In O05 the console answers
$ ! it; in O07 no terminal is an operator's. This job's log shows what
$ ! the requester sees. P1 is the case's id, in the request's text.
$ SET VERIFY
$ REQUEST/REPLY "''P1' please answer"
$ WRITE SYS$OUTPUT F$FAO("STATUS %X!XL", $STATUS)
$ EXIT
