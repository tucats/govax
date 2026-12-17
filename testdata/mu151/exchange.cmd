! EXCHANGE.CMD - builds Phase 151's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/mu151/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/mu151-exchange.dsk" /DEVICE=RD53 MU151
MOUNT/CONTAINER="testdata/disks/mu151-exchange.dsk"/WRITE DUA5
COPY "testdata/mu151/mu151.com"/HOST DUA5:[000000]MU151.COM
COPY "testdata/mu151/ttidle.mar"/HOST DUA5:[000000]TTIDLE.MAR
COPY "testdata/mu151/callme.mar"/HOST DUA5:[000000]CALLME.MAR
COPY "testdata/mu151/lspin.mar"/HOST DUA5:[000000]LSPIN.MAR
COPY "testdata/mu151/dbg151.com"/HOST DUA5:[000000]DBG151.COM
COPY "testdata/mu151/term151.com"/HOST DUA5:[000000]TERM151.COM
COPY "testdata/mu151/mu151r.com"/HOST DUA5:[000000]MU151R.COM
COPY "testdata/mu151/mu151pw.com"/HOST DUA5:[000000]MU151PW.COM
COPY "testdata/mu151/mu151pd.com"/HOST DUA5:[000000]MU151PD.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
