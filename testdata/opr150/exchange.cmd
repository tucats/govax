! EXCHANGE.CMD - builds Phase 150's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/opr150/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/opr150-exchange.dsk" /DEVICE=RD53 OPR150
MOUNT/CONTAINER="testdata/disks/opr150-exchange.dsk"/WRITE DUA5
COPY "testdata/opr150/opr150.com"/HOST DUA5:[000000]OPR150.COM
COPY "testdata/opr150/spin.mar"/HOST DUA5:[000000]SPIN.MAR
COPY "testdata/opr150/replier.com"/HOST DUA5:[000000]REPLIER.COM
COPY "testdata/opr150/requester.com"/HOST DUA5:[000000]REQUESTER.COM
COPY "testdata/opr150/opr150r.com"/HOST DUA5:[000000]OPR150R.COM
COPY "testdata/opr150/opr150bb.com"/HOST DUA5:[000000]OPR150BB.COM
COPY "testdata/opr150/opr150ok.com"/HOST DUA5:[000000]OPR150OK.COM
COPY "testdata/opr150/opr150er.com"/HOST DUA5:[000000]OPR150ER.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
