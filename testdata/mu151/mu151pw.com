$ ! MU151PW.COM - Phase 151's probe: SET PASSWORD in a batch job, which
$ ! has no terminal (case P07). No data lines follow it, so it can read
$ ! no password: what does it say?
$ SET VERIFY
$ SET NOON
$ SET PASSWORD
$ WRITE SYS$OUTPUT F$FAO("STATUS %X!XL", $STATUS)
$ EXIT
