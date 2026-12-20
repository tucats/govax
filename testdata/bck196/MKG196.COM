$ ! MKG196.COM - makes G196.BCK, the save set govax writes of U196's
$ ! tree, which bck196.probe sends to VMS (README.md). Run at govax,
$ ! not at VMS, from govax's source tree:
$ !
$ !   govax '@"testdata/bck196/MKG196.COM" "testdata/bck196"'
$ !
$ ! P1 is the host directory U196.COM is in and G196.BCK goes to. The
$ ! tree is made in SYS$SYSDEVICE:[BCK196], so that the save set names
$ ! its files [BCK196.T196...], as the probe's directory at VMS has
$ ! them, then deleted.
$ SET NOON
$ CREATE/DIRECTORY SYS$SYSDEVICE:[BCK196]
$ SET DEFAULT SYS$SYSDEVICE:[BCK196]
$ @"''P1'/U196.COM" TREE
$ BACKUP [.T196...]*.*;* G196.BCK/SAVE_SET/BLOCK_SIZE=8192/GROUP_SIZE=10
$ BACKUP/LIST G196.BCK/SAVE_SET
$ COPY/BINARY G196.BCK "''P1'/G196.BCK"
$ DELETE G196.BCK;*
$ SET DEFAULT SYS$SYSDEVICE:[000000]
$ @"''P1'/U196.COM" ZAP BCK196
$ EXIT
