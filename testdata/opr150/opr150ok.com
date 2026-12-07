$ ! OPR150OK.COM - Phase 150's probe: a batch job that waits P1 (a delta
$ ! time) and succeeds, for SUBMIT/NOTIFY's notice (cases N01, N02, N04).
$ WAIT 'P1'
$ EXIT 1
