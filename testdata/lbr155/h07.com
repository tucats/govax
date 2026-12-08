$ ! H07.COM - Phase 155's probe, case H07: DCL holds L155.TLB open with
$ ! no sharing (OPEN/READ/WRITE) for 30 seconds, in a subprocess.
$ OPEN/READ/WRITE LIB SYS$SYSDEVICE:[L155]L155.TLB
$ WRITE SYS$OUTPUT "H07: opened at ", F$TIME()
$ WAIT 00:00:30
$ CLOSE LIB
$ WRITE SYS$OUTPUT "H07: closed at ", F$TIME()
