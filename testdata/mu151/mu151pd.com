$ ! MU151PD.COM - Phase 151's probe: SET PASSWORD in a batch job with
$ ! data lines after it (case P07). The old password given is not the
$ ! account's (NOTMYOLD1), so nothing can change: does SET PASSWORD read
$ ! the data lines at all, and what does it say?
$ SET VERIFY
$ SET NOON
$ SET PASSWORD
NOTMYOLD1
NOTMYNEW1
NOTMYNEW1
$ WRITE SYS$OUTPUT F$FAO("STATUS %X!XL", $STATUS)
$ EXIT
