$ ! QU212X.COM - the limits in a process with small quotas, for Phase
$ ! 212's quota probe (README.md). quo212.script runs it as the input of
$ ! a detached LOGINOUT that RUN gives small quotas. It shows the
$ ! process's counts, then runs QU212's limit cases, each of which runs
$ ! a service until it is refused.
$ SET NOON
$ WRITE SYS$OUTPUT "QU212X START"
$ QU := $QU212_DIR:QU212
$ @QU212_DIR:QU212J
$ QU AA
$ QU LA
$ QU LT
$ QU LW
$ QU LM
$ QU LB
$ QU LQ
$ QU LF
$ QU FI
$ WRITE SYS$OUTPUT "QU212X END"
