$ ! OPR150R.COM - Phase 150's probe: a batch job, as SYSTEM, that asks the
$ ! operator for a reply (cases O08 and O09). The console answers it with
$ ! REPLY/PENDING and REPLY/TO, or with REPLY/ABORT; this job's log shows
$ ! what the requester sees. P1 is the case's id, in the request's text.
$ SET VERIFY
$ REQUEST/REPLY "''P1' please answer"
$ WRITE SYS$OUTPUT F$FAO("STATUS %X!XL", $STATUS)
$ EXIT
