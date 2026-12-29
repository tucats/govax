package console

import (
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/machine"
)

// cmd returns the context for a utility command run by the DCL running
// now.
func (c *Console) cmd() *dclcmd.Context {
	ctx := &dclcmd.Context{
		Out:              c.Out,
		ContainerSession: c.ContainerSession,
		Logicals:         c.Logicals,
		RTL:              c.RTL,
		Mounts:           c.Mounts,
		Devices:          c.Devices,
		Paths:            c.Paths,
		HostLibrary:      c.HostLibrary,
		HostRoot:         c.HostRoot,
		ShimLinks:        machine.ShimTable,
		ScreenSize:       c.screenSize(),
		Verbose:          c.CommandVerbose(),
		Running:          c.Running,
		SetStatus:        func(status uint32) { c.SetCommandStatus(status, nil) },
		ReadReply:        c.ReadReply,
		ReadInput:        c.InputReader(),
		CommandIO:        c.CommandIO(),
		AskReply:         c.ReplyPrompter(),
		AskParameter:     c.ParameterPrompter(),
		AskConfirm:       c.ConfirmPrompter(),
		TypeDCL:          c.TypeDCL,
		InputStream:      c.IsInputStream,
		VerifyImage:      c.VerifyImage,
		ParseTime:        c.ParseTime,
		LendTerminal:     c.TerminalLender(),
		Remote:           c.Remote(),
		Yield:            c.CommandYield,
		Wait:             c.CommandWait,
		ForcedExit:       c.TakeCommandForcedExit,
		KeepStatus:       c.KeepCommandStatus,
		Offload:          c.CommandOffload,
	}

	// The utilities' tape functions wait for a volume of a set as this
	// command waits (dclcmd's tapevolume.go).
	if ctx.ContainerSession != nil {
		ctx.ContainerSession.AwaitTapeVolume = ctx.AwaitTapeVolume
	}

	return ctx
}

// Commands returns the context the utility commands work on, for the DCL
// running now: tests call the commands through it.
func (c *Console) Commands() *dclcmd.Context { return c.cmd() }

// screenSize is the screen size a command pages by: the one a test set
// (ScreenSize), or a session's terminal's, or nil, which asks the host's
// terminal (dclcmd.Context.TerminalSize).
func (c *Console) screenSize() func() (height, width int) {
	if c.ScreenSize != nil {
		return c.ScreenSize
	}

	return c.SessionScreen()
}

// setEntrySymbol defines the local symbol $ENTRY as entry, the entry
// number of the job that SUBMIT or PRINT has just queued: "The value of
// $ENTRY is a string that identifies the entry number of the most
// recently queued job" (DCL Dictionary, PRINT and SUBMIT).
func (c *Console) setEntrySymbol(entry string) {
	_ = c.AssignSymbol("$ENTRY", "=", `"`+entry+`"`)
}
