! EXCHANGE.CMD - builds Phase 139's probe exchange volume with govax.
! Written by testdata/sel139/gen.go. Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/sel139-exchange.dsk" /DEVICE=RD53 SEL139
MOUNT/CONTAINER="testdata/disks/sel139-exchange.dsk"/WRITE DUA5
CREATE/DIRECTORY DUA5:[SEL139LOG]
COPY "testdata/sel139/sel139.com"/HOST DUA5:[000000]SEL139.COM
COPY "testdata/sel139/sel139b.com"/HOST DUA5:[000000]SEL139B.COM
COPY "testdata/sel139/sel139t.com"/HOST DUA5:[000000]SEL139T.COM
DIRECTORY/OWNER/PROTECTION DUA5:[000000...]
DISMOUNT DUA5
