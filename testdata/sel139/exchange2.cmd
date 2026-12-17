! EXCHANGE2.CMD - adds round 2's procedure to Phase 139's exchange volume.
! Written by testdata/sel139/gen.go. Run from the repository root, after
! exchange.cmd has made the volume (round 1's, or a new one):
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/exchange2.cmd
!
MOUNT/CONTAINER="testdata/disks/sel139-exchange.dsk"/WRITE DUA5
COPY "testdata/sel139/sel139.com"/HOST DUA5:[000000]SEL139.COM
COPY "testdata/sel139/sel139b.com"/HOST DUA5:[000000]SEL139B.COM
COPY "testdata/sel139/sel139t.com"/HOST DUA5:[000000]SEL139T.COM
COPY "testdata/sel139/sel139c.com"/HOST DUA5:[000000]SEL139C.COM
DIRECTORY/OWNER/PROTECTION DUA5:[000000]*.COM
DISMOUNT DUA5
