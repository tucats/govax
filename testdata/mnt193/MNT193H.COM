$ ! MNT193H.COM - mnt193's holder (README.md): a batch job, run as
$ ! SYSTEM, that holds a file on DUA2: open until it is stopped, so that
$ ! case I can dismount a volume with a file open on it. The volume is
$ ! mounted /SYSTEM, so the job sees it.
$ SET NOON
$ OPEN/READ H DUA2:[000000]MN193.DAT
$ WRITE SYS$OUTPUT "#HOLD ", $STATUS
$ WAIT 00:05:00
$ CLOSE H
$ WRITE SYS$OUTPUT "#RELEASED"
$ EXIT
