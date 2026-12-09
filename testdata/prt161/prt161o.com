$ ! PRT161O.COM - its output, @PRT161O/OUTPUT=..., is the probe's VFC file.
$ ! Written by testdata/prt161/gen.go.
$ WRITE SYS$OUTPUT "PRT161 VFC line 1"
$ WRITE SYS$OUTPUT "PRT161 VFC line 2, Mixed Case"
$ WRITE SYS$OUTPUT ""
$ WRITE SYS$OUTPUT "PRT161 VFC line 4, after an empty line"
$ EXIT 1
