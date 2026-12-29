$ ! F211A.COM - Phase 211's files probe (README.md): a Stream_LF file
$ ! with no carriage control, after each command that copies it or
$ ! writes to it. Which one gives it carriage return carriage control?
$ ! F211S1.TXT to F211S5.TXT are five copies of one file, as "govax
$ ! probe" sent them. SHOW writes a file's record format, its record
$ ! attributes, its end of file, its longest record, and its revision
$ ! count.
$ SET NOON
$ F = "F211S1.TXT"
$ WHAT = "as it was sent"
$ GOSUB SHOW
$ COPY F211S1.TXT F211A1.TMP
$ F = "F211A1.TMP"
$ WHAT = "COPY's output"
$ GOSUB SHOW
$ F = "F211S1.TXT"
$ WHAT = "COPY's input, afterward"
$ GOSUB SHOW
$ OPEN/APPEND X F211S2.TXT
$ WRITE X "a line that DCL appended"
$ CLOSE X
$ F = "F211S2.TXT"
$ WHAT = "after OPEN/APPEND, WRITE, and CLOSE"
$ GOSUB SHOW
$ OPEN/APPEND X F211S3.TXT
$ CLOSE X
$ F = "F211S3.TXT"
$ WHAT = "after OPEN/APPEND and CLOSE, nothing written"
$ GOSUB SHOW
$ APPEND F211S1.TXT F211S4.TXT
$ F = "F211S4.TXT"
$ WHAT = "after APPEND to it"
$ GOSUB SHOW
$ OPEN/READ X F211S5.TXT
$ READ X LINE
$ CLOSE X
$ F = "F211S5.TXT"
$ WHAT = "after OPEN/READ, READ, and CLOSE"
$ GOSUB SHOW
$ OPEN/READ/WRITE X F211S5.TXT
$ CLOSE X
$ WHAT = "after OPEN/READ/WRITE and CLOSE"
$ GOSUB SHOW
$ ! The two together, as testdata/sum117's D01 did them.
$ OPEN/APPEND X F211A1.TMP
$ WRITE X "a line that DCL appended to the copy"
$ CLOSE X
$ F = "F211A1.TMP"
$ WHAT = "COPY's output after OPEN/APPEND, WRITE, and CLOSE"
$ GOSUB SHOW
$ COPY F211S1.TXT,F211S1.TXT F211A2.TMP
$ F = "F211A2.TMP"
$ WHAT = "COPY of two inputs into one output"
$ GOSUB SHOW
$ APPEND/NEW_VERSION F211S1.TXT F211A3.TMP
$ F = "F211A3.TMP"
$ WHAT = "APPEND/NEW_VERSION's new output"
$ GOSUB SHOW
$ EXIT
$SHOW:
$ WRITE SYS$OUTPUT F," (",WHAT,")"
$ WRITE SYS$OUTPUT "  RFM=",F$FILE_ATTRIBUTES(F,"RFM"), -
	" RAT=>",F$FILE_ATTRIBUTES(F,"RAT"),"<", -
	" EOF=",F$FILE_ATTRIBUTES(F,"EOF"), -
	" FFB=",F$FILE_ATTRIBUTES(F,"FFB"), -
	" LRL=",F$FILE_ATTRIBUTES(F,"LRL"), -
	" RVN=",F$FILE_ATTRIBUTES(F,"RVN")
$ RETURN
