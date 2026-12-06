package dclshell

import (
	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/vmserrors"
)

// PromptSetting is the configuration key holding the console's prompt,
// which SET PROMPT/PERMANENT changes.
const PromptSetting = "vax.console.prompt"

// DefaultPrompt is the console's prompt when vax.console.prompt isn't set.
const DefaultPrompt = "$ "

// Prompt returns the process's prompt: the one its SET PROMPT gave it, or
// else, for the console's own DCL (process 1), the vax.console.prompt
// setting, or DefaultPrompt when that isn't set. The run loop (cmd/govax)
// asks for it before each line it reads, so a SET PROMPT takes effect at
// once.
func (c *Interpreter) Prompt() string {
	// A subprocess's or a job's DCL has its own ("$ ").
	if cli := c.subCLI; cli != nil {
		return cli.prompt
	}

	if c.homePrompt != "" {
		return c.homePrompt
	}

	if s := settings.Get(PromptSetting); s != "" {
		return s
	}

	return DefaultPrompt
}

// SetPrompt is SET PROMPT="text" for the process alone, as SET PROMPT
// without /PERMANENT does it.
func (c *Interpreter) SetPrompt(text string) error {
	return c.SetPromptCommand(text, false)
}

// SetPromptCommand implements SET PROMPT="text" [/[NO]PERMANENT]: text
// becomes the process's prompt, and no other process's. An empty text
// ("") returns the process to the prompt it started with: the configured
// one for the console's own DCL, DefaultPrompt for any other.
//
// /PERMANENT, govax's own qualifier, also makes text the configuration
// value vax.console.prompt (or, for "", deletes it), which govax writes
// back to its configuration when it exits, so that later sessions start
// with it at the console. Changing the configuration needs SYSPRV, in a
// single-user session as in a multiuser one (%SYSTEM-F-NOPRIV, and the
// prompt is left as it was). Without /PERMANENT, a LOGIN.COM's SET PROMPT
// changes only the session it runs in (the author's request, Phase 148;
// a multiuser session's never changed the configuration: docs/planning/
// PHASE-144 - interactive processes.md, Decision 5).
func (c *Interpreter) SetPromptCommand(text string, permanent bool) error {
	if permanent {
		if c.RTL != nil {
			if st := c.RTL.CommandPrivilege("SET PROMPT/PERMANENT"); st != 0 {
				return vmserrors.New(st)
			}
		}

		if text == "" {
			_ = settings.Delete(PromptSetting)
		} else {
			settings.Set(PromptSetting, text)
		}
	}

	if cli := c.subCLI; cli != nil {
		if text == "" {
			text = DefaultPrompt
		}

		cli.prompt = text

		return nil
	}

	c.homePrompt = text

	return nil
}
