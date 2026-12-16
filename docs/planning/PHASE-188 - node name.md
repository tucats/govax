# Phase 188 — The node name: `vax.node.name`

## Goal

The author's request (2026-12-16): a configuration key, `vax.node.name`,
that names the node. Without it the node is the host's short TCP/IP
name; with it, the key's name. The node name is what LIB$GET_HOSTNAME
gives, what SHOW SYSTEM shows, and what every full device name and
message that names the node carries, so that an administrator can give a
server deployment a meaningful name without showing the host's — most
of all behind a reverse proxy, where the host's name may mean nothing
to the users or may change. The name is in upper case everywhere: a host
`mymac.local` is MYMAC, and `vax.node.name` Dev1 is DEV1
(`F$GETDVI("DUA0","FULLDEVNAM")` is `_DEV1$DUA0:`). The documents
describe how it works, with no history (the author: no deployments
outside the development team yet).

## The survey (2026-12-16)

govax kept two names. `corevms.System.NodeName`, the SCSNODE name
(SYI$_NODENAME, F$GETSYI("NODENAME")), was GOVAX always
(`nominalNodeName`), and every place that names the node reads it:
full device names (`_GOVAX$DUA1:`: F$GETDVI's FULLDEVNAM, DCL's OPEN,
process-permanent files, a queued job's files), OPCOM's and REPLY's
messages, SHUTDOWN NODE's, SYSMAN's "on node", the queues' "on
GOVAX::", BACKUP's save set attribute, LIB$EXPAND_NODENAME and the other
node name routines. `System.HostName`, the TCP/IP name
LIB$GET_HOSTNAME gives (and WHAT's heading), was the host's name up to
its first dot, in its own case (Phase 159). SHOW SYSTEM's title and SHOW
PROCESS's "Node:" read the host's name themselves (`dclcmd`'s
`hostNode`), not the System's.

What a node name may be: SYI$_NODENAME "can include up to 15
characters" (VSI's system services manual). The name is the prefix of a
full device name, `_NODE$DEV:`, so it may not hold a `$`, and a `-` or a
`.` would not parse as a device name. RMS's `normalizeDeviceName` drops
any node's prefix, so a queued job's files named with an earlier node
name still open.

## Decisions

1. **One name for both.** `System.SetNodeName` makes NodeName and
   HostName the same name in upper case: LIB$GET_HOSTNAME, $GETSYI,
   full device names, and every report say the same.
2. **The key.** `vax.node.name`: 1 to 15 letters, digits, and
   underscores, at least one a letter, any case
   (`corevms.ParseNodeName`, the audit's validator, so `config set`
   refuses another). A value that isn't one, written into a profile
   some other way, is ignored (the startup's audit reports it).
3. **The default.** The host's short name (`corevms.HostNodeName`), in
   upper case, a `-` made `_`, any other character a node name can't
   have left out, cut to 15; GOVAX when nothing is left. cmd/govax
   gives it to the console (`Machine.NodeName`); `Machine.nameNode`
   applies the key or that default to each System it builds.
4. **Tests keep GOVAX.** A console no one names (every test's) keeps
   NewSystem's GOVAX and its host name, so the oracles and their
   captures are unchanged.
5. **SHOW SYSTEM and SHOW PROCESS** show `System.NodeName`, in upper
   case like VMS's, in place of the host's name in its own case.
6. **The web certificate unchanged.** A certificate govax makes for
   itself, and the Host checks, still name the host
   (`cmd/govax/webtls.go`'s `webHostNames`): it is the name a browser
   connects to. Behind a reverse proxy only the proxy sees it;
   SECURITY.md says so.

## Subtasks

1. `vax.node.name`, its parsing and the host's default, the System and
   the machine, SHOW SYSTEM and SHOW PROCESS, tests, HELP
   CONFIGURATION KEYS, USERS-GUIDE.md, SECURITY.md. (done 2026-12-16)

## Progress log

**2026-12-16.** Planned and done. `internal/corevms/hostname.go`:
`NodeNameSetting`, `MaxNodeName`, `ParseNodeName`, `HostNodeName`
(`nodeNameFromHost`), `System.SetNodeName`. `internal/machine`:
`Machine.NodeName` and `nameNode`, called by `newRTL`. `cmd/govax`:
`main.go` sets the console's NodeName to the host's; `audit.go`'s key.
`dclcmd/showsys.go`: `hostNode` gone, SHOW SYSTEM and SHOW PROCESS read
the System's name. Tests: corevms's `TestParseNodeName`,
`TestNodeNameFromHost`, `TestSetNodeName`; machine's `TestNodeName`.
cmd/govax's tests run the real program, so its SHOW QUEUE lines name
the host's node: `TestRun_batchEndToEnd` and
`TestRun_endWithJobsAutostart` expect `HostNodeName()`, and
`TestRun_endWithJobs` sets `vax.node.name` Dev1 for both its sessions
and expects "on DEV1::". A queue's node is the node it was last started
on, kept in the queue database, so a stopped queue shows the node it
ran on until it is started again under the new name (as a VMS queue
names its node). By
hand at a scratch govax on the author's Mac (BabyGrand): with no key,
FULLDEVNAM `_BABYGRAND$DUA0:` and SHOW SYSTEM "on node BABYGRAND"; with
`vax.node.name` Dev1, `_DEV1$DUA0:`, F$GETSYI("NODENAME") DEV1, SHOW
SYSTEM and SHOW PROCESS DEV1; `config set vax.node.name=my-node`
refused. Docs: HELP CONFIGURATION KEYS' "The node name",
USERS-GUIDE.md's "The node name" key table (and its examples' node
names upper case), SECURITY.md's practice 6 and checklist, WHAT's
sample heading.

## Where things stand

Done. Unconfirmed against VMS: none of it is a VMS rule but the length
(15) and upper case; VMS's SCSNODE parameter itself is at most 6
characters, which govax doesn't hold a configured name to.
