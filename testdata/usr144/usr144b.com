$ ! USR144B.COM - the batch job USR144.COM submits: it only waits, so
$ ! that SHOW USERS has a batch user to count. USR144.COM deletes it.
$ WAIT 00:03:00
$ EXIT
