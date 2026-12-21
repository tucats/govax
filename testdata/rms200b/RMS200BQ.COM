$ ! RMS200BQ.COM - rms200b's queue cleaner (README.md): deletes every job
$ ! named RMS200BJ from the queue P1, running or not. A queue's jobs
$ ! outlive a shutdown, so a run that ended with jobs in its queue would
$ ! have them run again at the next boot, beside the next run's.
$ SET NOON
$ TEMP = F$GETQUI("CANCEL_OPERATION")
$ QNAME = F$GETQUI("DISPLAY_QUEUE","QUEUE_NAME",P1,"WILDCARD")
$ IF QNAME .EQS. "" THEN EXIT
$JOB:
$ JNAME = F$GETQUI("DISPLAY_JOB","JOB_NAME",,"ALL_JOBS")
$ IF JNAME .EQS. "" THEN EXIT
$ IF JNAME .NES. "RMS200BJ" THEN GOTO JOB
$ ENTRY = F$GETQUI("DISPLAY_JOB","ENTRY_NUMBER",,"FREEZE_CONTEXT,ALL_JOBS")
$ DELETE/ENTRY='ENTRY'/LOG 'QNAME'
$ GOTO JOB
