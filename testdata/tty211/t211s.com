$ ! T211S.COM - Phase 211's terminal probe (README.md): a session's
$ ! start. H211 runs it after each login: the probe's directory, the
$ ! symbol ST, and the foreign commands T2 and T2D.
$ SET DEFAULT T211$DIR
$ ST == "SHOW SYMBOL $STATUS"
$ T2 :== $T211$DIR:T211
$ T2D :== $T211$DIR:T211D
$ EXIT
