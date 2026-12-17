! EXCHANGE.CMD - builds Phase 161's probe exchange volume with govax.
! Written by testdata/prt161/gen.go. Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/prt161/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/prt161-exchange.dsk" /DEVICE=RD53 PRT161
MOUNT/CONTAINER="testdata/disks/prt161-exchange.dsk"/WRITE DUA5
CREATE/DIRECTORY DUA5:[PRT161LOG]/PROTECTION=(S:RWE,O:RWE,G:RWE,W:RWE)
CREATE/DIRECTORY DUA5:[PRT161SCR]/PROTECTION=(S:RWE,O:RWE,G:RWE,W:RWE)
COPY "testdata/prt161/prt161.com"/HOST DUA5:[000000]PRT161.COM
COPY "testdata/prt161/prt161z.com"/HOST DUA5:[000000]PRT161Z.COM
COPY "testdata/prt161/prt161j.com"/HOST DUA5:[000000]PRT161J.COM
COPY "testdata/prt161/prt161o.com"/HOST DUA5:[000000]PRT161O.COM
COPY "testdata/prt161/prt161w.com"/HOST DUA5:[000000]PRT161W.COM
COPY "testdata/prt161/prt161q.mar"/HOST DUA5:[000000]PRT161Q.MAR
COPY "testdata/prt161/prt161r.mar"/HOST DUA5:[000000]PRT161R.MAR
COPY "testdata/prt161/def_lp.mar"/HOST DUA5:[000000]DEF_LP.MAR
COPY "testdata/prt161/def_psm.mar"/HOST DUA5:[000000]DEF_PSM.MAR
COPY "testdata/prt161/def_qman.mar"/HOST DUA5:[000000]DEF_QMAN.MAR
COPY "testdata/prt161/def_smb.mar"/HOST DUA5:[000000]DEF_SMB.MAR
DIRECTORY/OWNER/PROTECTION DUA5:[000000...]
DISMOUNT DUA5
