# Phase 187 — Starting a multiuser system: one scheme for the options and keys

## Goal

The author's request (2026-12-16): revisit how a user starts govax as a
single-user or a multiuser system. The options and keys had grown one
at a time since Phase 145:

- `--multiuser [address:]port` made a multiuser system with an SSH
  listener at the port; `--multiuser 0` was the system with the console
  alone.
- `--webserver [address:]port` (Phase 179, Decision 7) started the web
  listener, and by itself made the system a multiuser one.
- `vax.multiuser.port` and `vax.web.port` each made a profile's system a
  multiuser one with no options ("a server profile"), and
  `vax.multiuser.address` and `vax.web.address` gave the listeners'
  addresses when the options gave only ports.
- `vax.multiuser.headless` gave a listening multiuser system no console
  session.

The request:

- No options and no keys stays single-user govax.
- `--multiuser` takes no value. Alone, it is a multiuser system with no
  remote logins (today's `--multiuser 0`).
- `--ssh PORT` and `--web [ADDRESS:]PORT` say where users log in.
- `vax.multiuser.ssh` and `vax.multiuser.web` supply them when
  `--multiuser` is given; a command line's `0` overrides a key
  (`govax --multiuser --ssh 0` uses the web key alone).
- Review the existing keys for those this supersedes. A breaking change
  is acceptable (few deployments), but a deleted key that govax finds
  at startup should be explained on the console.
- Later in the same session: a profile alone (`govax -p server`) must be
  able to run a headless server listening for SSH, the web, or both,
  with no other options.

## The survey (2026-12-16)

**The options.** `cmd/govax/multiuser.go` (`multiuserOption`,
`parseListenAddress`, `multiuserOptions`, `multiuserFromConfig`,
`checkMultiuser`) and `weblistener.go` (`webserverOption`, `webKeys`,
`webListenAddress`). `multiuserOptions` carried `set`, `host`, `port`,
`webSet`, `webHost`, `webPort`, `webOnly` (the web listener alone made
the system), `fromConfig` and `webFromConfig` (for refusals naming a
key), and the headless and verbose flags. `main.go`'s `run` applied the
checks; `grammar.go`'s `consoleCmd` applied the keys, ignoring them for
a one-shot run (a command, a subcommand, `--script`, a run limit).

**The keys.** `vax.multiuser.port`, `vax.multiuser.address`,
`vax.web.port`, `vax.web.address`, `vax.multiuser.headless`. The rest
of `vax.multiuser.*` (maxusers, hostkey, host, idle, pending, grace,
account.failures) and `vax.web.*` (certificate, key, insecure, hosts,
origins, proxy) configure the system and its listeners, not how it
starts, and are untouched.

**The options library.** gopackages' `BooleanType` takes `--multiuser`
alone or `--multiuser=VALUE` (true, false, 1, 0, yes, no, ...). An
undeclared option (`--webserver`) is a generic "unknown option" error,
and `--multiuser 2222` would parse as `--multiuser` and a DCL command,
`2222`.

**The keys' audit.** `auditConfig` (audit.go) lists, as govax exits,
every key in the profile that `configDomain` doesn't declare. `config
delete` deletes an undeclared key; `config set` refuses one.

**Where they appear.** The cmd/govax tests (`multiuser_test.go`,
`headless_e2e_test.go`, `listener_e2e_test.go`,
`notterminal_e2e_test.go`, `shutdown_e2e_test.go`, `webtls_test.go`),
`tools/look`, the `ssh-govax.connection` library file, the help files
(`govax.hlp`, `configuration.hlp`, `xfc.hlp`), USERS-GUIDE.md, SECURITY.md,
VAX-VMS-INTERNALS.md, README.md, RELEASE.md, webline's jstest README,
CLAUDE.md.

## Questions for the author, and the answers (2026-12-16)

1. **A server profile.** Your new keys apply "if --multiuser is given";
   today a profile can start a multiuser server with no options. Keep
   that? *Answer: yes, with a boolean key.*
2. **`--ssh` or `--web` without `--multiuser`**: imply it, or refuse?
   *Answer: refuse.*
3. **SSH's address.** The request gave `--ssh PORT` but `--web
   [ADDRESS:]PORT`. *Answer: both take `[address:]port`, and the
   address keys are retired.*

## Decisions

**D.1 `--multiuser` is a switch** (`cli.BooleanType`). `--multiuser`
alone is a multiuser system; `--multiuser=false` runs single-user
govax in a profile that would start a multiuser one. `given` records
that the command line said either.

**D.2 `vax.multiuser.default`** (the answer to question 1; the name
reads "multiuser by default"), a boolean, false by default: true makes
the profile's system a multiuser one with no `--multiuser`. Like the
old port keys, it is ignored for a one-shot run.

**D.3 The listeners: `--ssh` and `--web [address:]port`**, parsed by
`parseListenAddress` as `--multiuser` was, the port from 0 to 65535, 0
for none. `vax.multiuser.ssh` and `vax.multiuser.web` take the same
values. A key is read only in a multiuser system, and only when its
option wasn't given: `--ssh 0` turns off the key's SSH listener
(`sshGiven`), as the request's example asks. With no address, a
listener is at the loopback, as before. `--web 0`, unlike
`--webserver`'s port, is allowed: it is the override.

**D.4 Refusals.** `--ssh`, `--web`, `--headless`, and `--verbose` in a
system that isn't a multiuser one: "--web is for a multiuser system:
give --multiuser too" (the answer to question 2; `--headless` was so
refused already). A multiuser system keeps its refusals: a run limit, a
command; `--verbose` with no web listener; `--headless` with no
listener ("--headless needs a listener: give --ssh or --web a port");
a console with no terminal and no listener ("a multiuser system with no
listener would have no users ..."). A refusal of a system that
`vax.multiuser.default` made is prefixed with the key. `webOnly`,
`webSet`, `webFromConfig`, and `optionName` are gone: only
`--multiuser` makes a multiuser system now.

**D.5 `vax.multiuser.headless`** is unchanged in meaning: it makes a
multiuser system with a listener headless, unless `--headless` was
given; with no listener it is ignored, so `govax --profile server
--ssh 0 --web 0` reaches a server profile's system at its console, as
`--multiuser 0` did. With D.2 and a listener's key, `govax --profile
server` alone is a headless server (the author's later message), held
by `TestServerProfile` (SSH, web, and both) and
`TestMultiuserFromConfig`'s "a server profile" cases.

**D.6 Retired keys** (the answer to question 3): `vax.multiuser.port`,
`vax.multiuser.address`, `vax.web.port`, `vax.web.address`. They are no
longer declared, so `config set` refuses them and `config delete`
deletes them. At each console run's start, `writeRetiredKeys` tells of
each in the profile:

```text
%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.port is retired
-GOVAX-I-REASON, vax.multiuser.default and vax.multiuser.ssh replace it
%GOVAX-I-KEYSET, the same system needs vax.multiuser.default=true
%GOVAX-I-KEYSET, the same system needs vax.multiuser.ssh=2222
```

The KEYSET lines are what would start the system the old keys started
(a port key made the profile multiuser; a port other than 0, with its
address key's address, was the listener), leaving out a new key the
profile has already. The exit audit doesn't list such a key again; after
a run that isn't a console's (`config show`, a subcommand), it names it
as retired rather than unrecognized. Two new messages,
`GOVAX_KEYRETIRED` and `GOVAX_KEYSET`, each line within 80 columns.

**D.7 Retired options.** `retiredOptionError`, run on `os.Args` before
the options are parsed, refuses `--multiuser PORT`, `--multiuser=PORT`
(anything after `=` but true, false, t, f, yes, no, y, n: `--multiuser=0`
was the console alone, and would otherwise be single-user govax), and
`--webserver` in any form, each saying what replaced it:

```text
govax: --multiuser takes no value: for SSH logins at 2222, give --multiuser --ssh 2222
govax: --multiuser takes no value: --multiuser alone is the system with the console alone that --multiuser 0 was
govax: --webserver is now --web, for a multiuser system: give --multiuser --web 8080
```

`--multiuser` followed by a word that isn't a listen address (a DCL
command, another option) is left to the parser.

## Subtasks

1. The survey, the questions, and this plan. (done 2026-12-16)
2. The options and keys: `multiuser.go`, `weblistener.go`, `listener.go`,
   `main.go`, `grammar.go`, `warnings.go`, `headless.go`. (done
   2026-12-16)
3. The retirement: `retired.go`, the messages, `auditConfig`. (done
   2026-12-16)
4. Tests: `multiuser_test.go`'s rewritten tables (`TestCheckMultiuser`,
   `TestMultiuserKeys`, `TestMultiuserFromConfig`), `TestRetiredOptionError`,
   `TestRetiredKeyLines`, `TestListenAddress`; the end-to-end tests moved
   to the new options, and `TestServerProfile` and `TestRetiredOptions`
   new. (done 2026-12-16)
5. Documentation: `HELP GOVAX MULTIUSER`, `HELP CONFIGURATION KEYS`
   (each line within the help's width), USERS-GUIDE.md (the walkthrough,
   the options table, "A multiuser system", "A system with no console",
   "A server profile" with the retired keys, "The web server", the key
   table, the checklist), SECURITY.md, VAX-VMS-INTERNALS.md, README.md,
   RELEASE.md, CLAUDE.md, PLAN.md; Phases 145's and 179's decisions
   marked superseded. (done 2026-12-16)
6. The author's hands-on check (below). (done 2026-12-16)

## Checklist for the author's hands-on check

1. `govax` with the default profile: single-user, as before.
2. `govax --multiuser` at a terminal: the console's login dialog, no
   LISTENING line, nothing for anyone else.
3. `govax --multiuser --ssh 2222 --web 8080`: both LISTENING lines; log
   in by `ssh -p 2222` and in a browser at `http://127.0.0.1:8080/`.
4. `govax --multiuser 2222`, `govax --webserver 8080`, and `govax --ssh
   2222`: each refused with what to type instead.
5. The `server` profile as it is (`vax.multiuser.port=2222`,
   `vax.multiuser.headless=true`): `govax --profile server "SHOW TIME"`
   shows the KEYRETIRED and KEYSET lines. Then set what they say
   (`vax.multiuser.default=true`, `vax.multiuser.ssh=2222`), add
   `vax.multiuser.web=8080` if you like, delete `vax.multiuser.port`,
   and start `nohup govax --profile server > server.log &`: a headless
   server with both listeners and no options. SIGTERM shuts it down.
6. `govax --profile server --ssh 0 --web 0`: the server's system at its
   console, no one else able to log in.

## Progress log

- 2026-12-16: the survey, the author's answers, and the decisions.
  Subtasks 2 to 5 done: `go test ./cmd/govax ./internal/bootdata
  ./internal/vmserrors ./internal/termscript` passes. Checked by hand
  with a scratch profile copied from the author's `server` profile
  (`vax.multiuser.port=2222`): a one-shot run showed the KEYRETIRED and
  KEYSET lines; the old options were refused with their replacements;
  after the keys were set as the lines said and the old one deleted,
  `govax --profile p187` with no options and no terminal started a
  headless server listening for SSH (`SSH-2.0-govax` answered) and the
  web (the page served, 200), and SIGTERM shut it down; `--ssh 0 --web
  0 --headless` was refused for want of a listener, and
  `--multiuser=false` ran single-user. The scratch profile and its root
  were removed.
- 2026-12-16: the author's hands-on check, by the checklist below: it
  went well, with nothing to fix. The phase is done.

## Where things stand

Done 2026-12-16, with the author's hands-on check. No follow-ups
known. The retired keys' notice could be dropped in a later release,
once no profile is likely to hold them.
