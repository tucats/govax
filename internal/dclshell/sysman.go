package dclshell

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/containerlist"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sysman"
)

// This file is how DCL runs SYSMAN (docs/planning/PHASE-164 - disk
// quotas.md, Decision 6): RUN SYS$SYSTEM:SYSMAN and MCR SYSMAN, which on
// VMS run SYSMAN.EXE. govax's SYSMAN is Go (internal/sysman), run for the
// process whose DCL this is, as AUTHORIZE is (authorize.go): its
// credentials, its SYS$OUTPUT, its commands read as HELP's responses
// are, and the process machinery DO, SPAWN, ATTACH, and @ need.

// Sysman runs SYSMAN with command, the rest of the line: one command, or
// a session at the SYSMAN> prompt. Its $STATUS is the one SYSMAN leaves.
func (c *Interpreter) Sysman(command string) error {
	u, ok := c.newSysman()
	if !ok {
		return c.machine.RequireInit()
	}

	defer c.EndHelpInput()

	c.SetCommandStatus(u.Run(command), nil)

	return nil
}

// Diskquota runs DISKQUOTA, the old disk quota utility (Decision 14):
// RUN SYS$SYSTEM:DISKQUOTA and MCR DISKQUOTA (no DCL verb, as on VMS
// 7.1), a session at the DISKQ> prompt.
func (c *Interpreter) Diskquota(command string) error {
	u, ok := c.newSysman()
	if !ok {
		return c.machine.RequireInit()
	}

	defer c.EndHelpInput()

	// DISKQUOTA's HELP shows the topic and goes back to its prompt, with
	// no "Topic?" (VMS 7.1); with no topic, its module HELP.
	u.Help = nil
	if c.DiskquotaHelp != nil {
		u.Help = func(topic string) error {
			topic = strings.TrimSpace("HELP " + topic)

			return c.utilityHelpPrompting(c.DiskquotaHelp, topic, false)
		}
	}

	c.SetCommandStatus(u.RunDiskquota(command), nil)

	return nil
}

// newSysman is a SYSMAN for the process whose DCL this is; false before
// INITIALIZE/MEMORY, when there's no process.
func (c *Interpreter) newSysman() (*sysman.Utility, bool) {
	if err := c.machine.RequireInit(); err != nil || c.RTL == nil {
		return nil, false
	}

	env := c.RTL
	session := c.ContainerSession

	u := &sysman.Utility{
		Mounts:      session.Mounts,
		Logicals:    session.Logicals,
		Credentials: env.Credentials(),
		Node:        env.NodeName,
		Out:         c.Out,
		Read:        c.ReadHelpResponse,
		Device: func(physical string) (bool, bool) {
			if session.DeviceFileStructured == nil {
				return true, true
			}

			disk, found := session.DeviceFileStructured(physical)

			return found, disk
		},
		IdentifierValue: func(name string) (uint32, bool) {
			v, status := env.IdentifierValue(name)

			return v, status == 0
		},
		IdentifierName:   env.IdentifierName,
		DefaultDirectory: c.defaultDirectoryText,
		Directory:        c.tryDefault,
		Do:               c.sysmanDo,
		Spawn:            func(command string) error { return c.Spawn(SpawnOptions{Command: command}) },
		Attach:           func(process string) error { return c.Attach(process, "") },
		ReadProcedure:    c.readUtilityProcedure,
		WriteListing:     c.writeListing,
		Shutdown:         c.startNodeShutdown,
	}

	if c.CommandContext != nil {
		u.ContainerAttach = c.sysmanAttach
		u.ContainerDetach = c.sysmanDetach
		u.ContainerName = c.containerListName
		u.HostAllowed = func() bool { return env.HostCommandAllowed() == 0 }
	}

	if p := env.Process; p != nil {
		u.Authorized = p.AuthorizedPrivileges
	}

	if c.SysmanHelp != nil {
		u.Help = func(topic string) error { return c.utilityHelp(c.SysmanHelp, topic) }
	}

	return u, true
}

// defaultDirectoryText is the process's default directory as SHOW
// DEFAULT's first line gives it.
func (c *Interpreter) defaultDirectoryText() string {
	first, _, _ := strings.Cut(c.ContainerSession.DefaultString(), "\n")

	return strings.TrimSpace(first)
}

// tryDefault checks text as a default directory, as SET DEFAULT would
// take it, and returns it as SHOW DEFAULT would show it; the process's
// own default is left as it was.
func (c *Interpreter) tryDefault(text string) (string, error) {
	restore := c.ContainerSession.SaveDefault()
	defer restore()

	if err := c.setDefault(text); err != nil {
		return "", err
	}

	return c.defaultDirectoryText(), nil
}

// setDefault is SET DEFAULT text, with its messages.
func (c *Interpreter) setDefault(text string) error {
	return (&dclcmd.Context{ContainerSession: c.ContainerSession}).SetDefault(text)
}

// sysmanDo is SYSMAN's DO: the command run in a subprocess, as SPAWN/WAIT
// /NOLOG runs it, its default directory directory ("" for the
// process's).
func (c *Interpreter) sysmanDo(command, directory string) error {
	if directory != "" {
		restore := c.ContainerSession.SaveDefault()
		defer restore()

		if err := c.setDefault(directory); err != nil {
			return err
		}
	}

	return c.Spawn(SpawnOptions{Command: command, NoLog: true})
}

// readUtilityProcedure reads a utility's command procedure, for its @:
// as DCL's @ finds it, .COM its default type.
func (c *Interpreter) readUtilityProcedure(spec string) ([]string, error) {
	src, err := c.openProcedure(spec, false)
	if err != nil {
		return nil, err
	}

	if src.file != nil && src.ownsFile {
		if err := src.file.Close(); err != nil {
			return nil, fmt.Errorf("closing %s: %w", src.name, err)
		}
	}

	return src.records, nil
}

// sysmanAttach is SYSMAN's CONTAINER ATTACH (docs/planning/PHASE-191 -
// containers and devices.md, Decision 8): a standing attachment, as
// dclcmd's rules allow.
//
// /CAPACITY=m gives a reel's capacity in millions of bytes, as simh's
// SET TQn CAPACITY=m counts them, 0 for none (docs/planning/PHASE-198 -
// magtape driver.md, Decision 6); a value that isn't one is SYSMAN's
// IVCAPACITY.
func (c *Interpreter) sysmanAttach(req sysman.AttachRequest) (rms.Attachment, error) {
	cmd := c.CommandContext()

	var capacity int64

	if req.Capacity != "" {
		n, ok := dclcmd.ParseTapeCapacity(req.Capacity)
		if !ok {
			return rms.Attachment{}, &sysman.ContainerFailure{Ident: "IVCAPACITY", Args: []string{req.Capacity}}
		}

		capacity = n
	}

	a, err := cmd.AttachContainer(dclcmd.ContainerRequest{Device: req.Device, Name: req.Name,
		WriteLocked: req.WriteLocked, Kind: rms.AttachStanding, Create: req.Create, Capacity: capacity, Step: req.Step})

	return a, sysmanContainerFailure(cmd, err)
}

// sysmanDetach is SYSMAN's CONTAINER DETACH.
func (c *Interpreter) sysmanDetach(device string) (rms.Attachment, error) {
	cmd := c.CommandContext()

	a, err := cmd.DetachContainer(device)

	return a, sysmanContainerFailure(cmd, err)
}

// sysmanContainerFailure is err, dclcmd's refusal, as SYSMAN shows one.
func sysmanContainerFailure(cmd *dclcmd.Context, err error) error {
	if err == nil {
		return nil
	}

	m, ok := cmd.ExplainContainer(err)
	if !ok {
		return err
	}

	return &sysman.ContainerFailure{Ident: m.Ident, Args: m.Args, Status: m.Status, Lines: m.Lines}
}

// containerListName is the name containers.json gives the host file
// path, for CONTAINER SHOW.
func (c *Interpreter) containerListName(path string) (string, bool) {
	list, err := containerlist.Load(c.CommandContext().HostRoot)
	if err != nil || list == nil {
		return "", false
	}

	return list.NameOf(path)
}
