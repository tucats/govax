$ ! INC202V.COM - inc202's look at a volume (README.md), P1 its device
$ ! ("DUA3:"): SHOW DEVICE/FULL, then every file with its file ID,
$ ! sizes, owner, and protection, then their revision and backup dates.
$ SHOW DEVICE/FULL 'P1'
$ DIRECTORY/FILE_ID/SIZE=ALL/OWNER/PROTECTION 'P1'[000000...]*.*;*
$ DIRECTORY/DATE=(MODIFIED,BACKUP) 'P1'[000000...]*.*;*
$ EXIT
