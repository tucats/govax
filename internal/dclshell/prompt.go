package dclshell

import "github.com/tucats/gopackages/app-cli/settings"

// PromptSetting is the configuration key holding the console's prompt,
// which SET PROMPT changes.
const PromptSetting = "vax.console.prompt"

// DefaultPrompt is the console's prompt when vax.console.prompt isn't set.
const DefaultPrompt = "$ "

// Prompt returns the console's prompt: the vax.console.prompt setting, or
// DefaultPrompt when it isn't set. The run loop (cmd/govax) asks for it
// before each line it reads, so a SET PROMPT takes effect at once.
func (c *Interpreter) Prompt() string {
	// A subprocess's or a job's DCL has its own ("$ ").
	if cli := c.subCLI; cli != nil {
		return cli.prompt
	}

	if s := settings.Get(PromptSetting); s != "" {
		return s
	}

	return DefaultPrompt
}

// SetPrompt implements SET PROMPT="text": text becomes the console's
// prompt and the vax.console.prompt setting, which govax writes back to
// its configuration when it exits, so later sessions keep it. An empty
// text ("") returns to the default prompt.
//
// In any other process's DCL (a session's, a subprocess's, a batch
// job's) it is that DCL's prompt alone, and no setting changes
// (docs/planning/PHASE-144 - interactive processes.md, Decision 5).
func (c *Interpreter) SetPrompt(text string) error {
	if cli := c.subCLI; cli != nil {
		if text == "" {
			text = DefaultPrompt
		}

		cli.prompt = text

		return nil
	}

	if text == "" {
		_ = settings.Delete(PromptSetting)

		return nil
	}

	settings.Set(PromptSetting, text)

	return nil
}
