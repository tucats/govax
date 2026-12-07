$ ! REPLIER.COM - Phase 150's probe: a subprocess that broadcasts to its
$ ! own user while the parent's line is half typed (case B09).
$ WAIT 00:00:04
$ REPLY/USERNAME=SYSTEM "b09 from the subprocess"
$ EXIT
