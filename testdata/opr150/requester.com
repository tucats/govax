$ ! REQUESTER.COM - Phase 150's probe: a subprocess that sends OPCOM a
$ ! message while the parent's line is half typed (case O11). The
$ ! console is an operator terminal, so OPCOM's message comes back to it.
$ WAIT 00:00:04
$ REQUEST "o11 from the subprocess"
$ EXIT
