# Running govax as a service

This document describes how to run a multiuser govax as a service: a
program that the host starts by itself when it boots, with no one logged
in. It covers macOS (launchd), Ubuntu Linux (systemd), and Windows (a
service wrapper).

The macOS setup was tested on macOS. The Ubuntu and Windows setups were
written from the documentation of systemd and WinSW and from what govax
does with their signals. They haven't been run yet.

## Contents

1. [Before you start](#1-before-you-start)
2. [macOS](#2-macos)
3. [Ubuntu Linux](#3-ubuntu-linux)
4. [Windows](#4-windows)
5. [Working with a system that is a service](#5-working-with-a-system-that-is-a-service)
6. [Problems](#6-problems)

## 1. Before you start

The service runs this command:

```text
govax --multiuser --headless
```

`--headless` gives the system no console. Its standard output is a log,
which the service manager writes to `govax.log`. SIGTERM shuts it down as
an operator would: users are logged out, batch jobs are ended,
SYSHUTDWN.COM runs, and govax exits with status 0. See [A system with no
console](USERS-GUIDE.md#a-system-with-no-console).

**Choose the account.** govax finds its configuration and its system in
the home directory of the account that runs it, in `~/.govax`. Run the
service as the account that you set govax up with, and it uses the same
profile, accounts, and disks. Don't run it as root or as an elevated
administrator: a multiuser govax refuses to start that way. On a system
that is open to the Internet, use an account made only for govax, so that
a fault in govax can't expose your own files (see [Running govax
safely](SECURITY.md)).

**Set a listener.** With no console, users can log in only over the
network, so govax won't start without a listener. Set one or both of
these keys, as the account that will run the service:

```text
govax config set vax.multiuser.ssh=0.0.0.0:2222
govax config set vax.multiuser.web=0.0.0.0:8443
```

An address of `0.0.0.0` accepts connections from the whole network.
`127.0.0.1` accepts them only from the same computer.

**Set up the VMS accounts.** The service can't ask for passwords. Create
the accounts and give them passwords first (see [Running a multiuser
system](USERS-GUIDE.md#running-a-multiuser-system)). Include an account
with the OPER privilege, so that someone can manage the system remotely.

**Try it at a terminal.** Run `govax --multiuser --headless`, log in from
another window, and then stop it with Ctrl/C. Fix any problem here, where
the messages are easy to see. Leave no other govax running with the same
profile when you start the service.

In the examples below, replace `tom`, and the directories, with your own.
`govax.log` goes in the working directory of the service.

## 2. macOS

launchd starts the service. Use a *LaunchDaemon* that names your account.
It starts at boot and keeps running when you log out. (A *LaunchAgent*,
in `~/Library/LaunchAgents`, needs no `sudo`, but it starts only when you
log in and ends when you log out.)

**Keep the program and its directory out of `~/Documents`, `~/Desktop`,
and `~/Downloads`.** macOS protects those directories, and can refuse them
to a background service.

### Install

1. Create a file named `com.tucats.govax.plist`:

   ```xml
   <?xml version="1.0" encoding="UTF-8"?>
   <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
   <plist version="1.0">
   <dict>
       <key>Label</key>
       <string>com.tucats.govax</string>

       <key>UserName</key>
       <string>tom</string>

       <key>ProgramArguments</key>
       <array>
           <string>/Users/tom/Go/src/github.com/tucats/govax/govax</string>
           <string>--multiuser</string>
           <string>--headless</string>
       </array>

       <key>WorkingDirectory</key>
       <string>/Users/tom/Go/src/github.com/tucats/govax</string>

       <key>EnvironmentVariables</key>
       <dict>
           <key>HOME</key>
           <string>/Users/tom</string>
           <key>PATH</key>
           <string>/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
       </dict>

       <key>StandardOutPath</key>
       <string>/Users/tom/Go/src/github.com/tucats/govax/govax.log</string>
       <key>StandardErrorPath</key>
       <string>/Users/tom/Go/src/github.com/tucats/govax/govax.log</string>

       <key>RunAtLoad</key>
       <true/>
       <key>KeepAlive</key>
       <dict>
           <key>SuccessfulExit</key>
           <false/>
       </dict>
       <key>ThrottleInterval</key>
       <integer>30</integer>
       <key>ExitTimeOut</key>
       <integer>60</integer>
   </dict>
   </plist>
   ```

   `KeepAlive` restarts govax if it fails, but not after a normal
   shutdown. `ThrottleInterval` keeps 30 seconds between starts.
   `ExitTimeOut` gives govax 60 seconds to shut down before it is killed.

2. Create the log, readable only by you, since it names users and their
   addresses:

   ```sh
   cd /Users/tom/Go/src/github.com/tucats/govax
   touch govax.log && chmod 600 govax.log
   ```

3. Install the file and start the service:

   ```sh
   plutil -lint com.tucats.govax.plist
   sudo install -o root -g wheel -m 644 com.tucats.govax.plist /Library/LaunchDaemons/
   sudo launchctl bootstrap system /Library/LaunchDaemons/com.tucats.govax.plist
   ```

4. Look for `the system is up` in the log:

   ```sh
   tail -f govax.log
   ```

### Manage

| Task | Command |
|---|---|
| Show its state | `sudo launchctl print system/com.tucats.govax` |
| Shut it down until the next boot | `sudo launchctl kill SIGTERM system/com.tucats.govax` |
| Start it again | `sudo launchctl kickstart system/com.tucats.govax` |
| Restart it, with a clean shutdown | `sudo launchctl kickstart -k system/com.tucats.govax` |
| Remove it | `sudo launchctl bootout system/com.tucats.govax`, then `sudo rm /Library/LaunchDaemons/com.tucats.govax.plist` |

After you change the plist, `bootout` and `bootstrap` it again.

### Notes

- **FileVault.** When FileVault is on, the disk stays locked after a
  restart until someone enters a password at the startup screen. The
  service starts only after that. For a planned restart, `sudo fdesetup
  authrestart` unlocks the disk once, on Macs that support it.
- **Sleep.** A Mac that is asleep serves no one. `sudo pmset -a sleep 0`
  keeps it awake, and `sudo pmset -a autorestart 1` starts it again after
  a power failure, on Macs that support it.
- **Firewall.** If the macOS firewall is on, allow incoming connections
  to the govax program. A new build may need to be allowed again.

## 3. Ubuntu Linux

systemd starts the service. The example uses a program in
`/usr/local/bin` and a directory for the log in the account's home.

### Install

1. Install the program and create the directory:

   ```sh
   sudo install -m 755 govax /usr/local/bin/govax
   mkdir -p /home/tom/govax
   touch /home/tom/govax/govax.log && chmod 600 /home/tom/govax/govax.log
   ```

2. Create `/etc/systemd/system/govax.service`, with `sudo`:

   ```ini
   [Unit]
   Description=govax multiuser VAX/VMS system
   Wants=network-online.target
   After=network-online.target

   [Service]
   Type=simple
   User=tom
   WorkingDirectory=/home/tom/govax
   ExecStart=/usr/local/bin/govax --multiuser --headless
   StandardOutput=append:/home/tom/govax/govax.log
   StandardError=append:/home/tom/govax/govax.log
   Restart=on-failure
   RestartSec=30
   KillMode=mixed
   TimeoutStopSec=60

   [Install]
   WantedBy=multi-user.target
   ```

   systemd sets `HOME` from `User=`. `KillMode=mixed` sends SIGTERM only
   to govax, which then ends what it started. `Restart=on-failure`
   doesn't restart it after a normal shutdown.

3. Start it now and at each boot:

   ```sh
   sudo systemctl daemon-reload
   sudo systemctl enable --now govax
   tail -f /home/tom/govax/govax.log
   ```

### Manage

| Task | Command |
|---|---|
| Show its state | `systemctl status govax` |
| Shut it down until the next boot | `sudo systemctl stop govax` |
| Start it again | `sudo systemctl start govax` |
| Restart it | `sudo systemctl restart govax` |
| Show why it won't start | `journalctl -u govax`, and `govax.log` |
| Remove it | `sudo systemctl disable --now govax`, then `sudo rm /etc/systemd/system/govax.service` and `sudo systemctl daemon-reload` |

If `ufw` is on, open the ports of your listeners, for example `sudo ufw
allow 2222/tcp`.

## 4. Windows

This is possible, with a wrapper. govax isn't a Windows service program,
so the Service Control Manager can't run it directly (`sc.exe create` on
`govax.exe` fails when the service starts).
[WinSW](https://github.com/winsw/winsw) is a small program that is a
service and runs another program for it. To stop govax, it sends Ctrl/C,
which a headless govax takes as a request to shut down.

**Use a standard account, not an administrator.** A service's process has
the full rights of its account, so govax under LocalSystem or an
administrator's account counts as elevated, and refuses to start. The
example uses a standard local account named `govax`, with a password.

### Install

1. Create the account. Log in to Windows as `govax` once, and set up
   govax there as in [section 1](#1-before-you-start). Its system is in
   `C:\Users\govax\.govax`.

2. Create `C:\govax`. Put `govax.exe` in it, and a WinSW 2 executable from
   its releases page, renamed to `govax-service.exe`. Give the `govax`
   account Modify permission on the directory, for the log. In an
   administrator's PowerShell:

   ```powershell
   icacls C:\govax /grant "govax:(OI)(CI)M"
   ```

3. Create `C:\govax\govax-service.xml`:

   ```xml
   <service>
     <id>govax</id>
     <name>govax</name>
     <description>govax multiuser VAX/VMS system</description>
     <executable>C:\govax\govax.exe</executable>
     <arguments>--multiuser --headless</arguments>
     <workingdirectory>C:\govax</workingdirectory>
     <env name="USERPROFILE" value="C:\Users\govax"/>
     <env name="HOME" value="C:\Users\govax"/>
     <startmode>Automatic</startmode>
     <stoptimeout>60 sec</stoptimeout>
     <onfailure action="restart" delay="30 sec"/>
     <logpath>C:\govax</logpath>
     <log mode="append"/>
   </service>
   ```

4. In the administrator's PowerShell, install the service:

   ```powershell
   cd C:\govax
   .\govax-service.exe install
   ```

5. Give it its account. Open `services.msc`, open the properties of
   **govax**, and on the **Log On** tab choose **This account**, `.\govax`,
   and its password. Windows gives the account the right to log on as a
   service. This way the password is never in the XML file.

6. Start it, and look at its log:

   ```powershell
   Start-Service govax
   Get-Content C:\govax\govax-service.out.log -Wait
   ```

WinSW names the logs after itself: `govax-service.out.log` is what the
other systems call `govax.log`, `govax-service.err.log` has the errors,
and `govax-service.wrapper.log` has WinSW's own messages.

### Manage

| Task | Command (administrator's PowerShell) |
|---|---|
| Show its state | `Get-Service govax` |
| Shut it down until the next boot | `Stop-Service govax` |
| Start it again | `Start-Service govax` |
| Restart it | `Restart-Service govax` |
| Remove it | `Stop-Service govax`, then `.\govax-service.exe uninstall` |

The first time you stop the service, check that the log ends with `the
system is down`. If it doesn't, govax was killed instead of shut down:
stop it with SYSMAN's `SHUTDOWN NODE` from a login instead.

If Windows Defender Firewall is on, allow the listeners' ports:

```powershell
New-NetFirewallRule -DisplayName govax -Direction Inbound -Protocol TCP -LocalPort 2222,8443 -Action Allow
```

## 5. Working with a system that is a service

**Use the system by logging in to it.** For example, `ssh -p 2222
SYSTEM@localhost`. If you run `govax` at a terminal with the same
profile while the service runs, that second govax has the system volume
read-only, and it can't use other disks that the service has mounted. For
a separate system to experiment with, give it a profile of its own:
`govax --profile test`.

**Host files.** A user of the service is a remote user, so they can't
use host files or host programs, whatever their privileges, unless
`vax.multiuser.host` is true. For work that needs host files, stop the
service and run govax at a terminal.

**Shutting down from VMS.** A privileged user can shut down the system
with a warning to its users:

```text
$ MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=10/REASON="Maintenance"
```

That is a normal exit, so the service manager doesn't restart it. Start
it again with the host's command.

**A new build.** The running service keeps the program that it started
with. Restart the service to use a new one. If the service runs the
program in your source directory, as in the macOS example, the next
restart or boot runs whatever you last built there. To avoid that, copy
the program somewhere else and name the copy in the service's file.

**Backups.** Shut the service down before you copy the files in
`~/.govax` or any container. A copy of a disk in use may be damaged.

**The log.** `govax.log` grows without limit. launchd and systemd append
to it, so you can empty it while govax runs, with `: > govax.log`.

## 6. Problems

| Symptom | Cause |
|---|---|
| The log says that a system with no listener would have no users | Neither `vax.multiuser.ssh` nor `vax.multiuser.web` is set in the profile of the service's account, or `HOME` is wrong, so that govax reads another profile. The `%GOVAX-I-ROOT` or `%MOUNT-I-CREATED` line in the log shows a new root being made. |
| `%GOVAX-W-NOREMOTE` | No account that may log in remotely has a password. Stop the service and set one. |
| govax refuses to run as root, or elevated | Name an ordinary account in the service's file. |
| An address is already in use | Another program, or another govax, has the listener's port. |
| `%MOUNT-I-SYSREADONLY` | Another govax has the profile's system volume. Stop it, and restart the service. |
| macOS: `Operation not permitted`, or it never starts | The program, working directory, or a disk is in a protected directory, such as `~/Documents`. |
| macOS: nothing after a restart | FileVault is waiting for a password at the startup screen. |

`govax-host.log`, in the root directory of the profile, names the process
that holds a locked file.
