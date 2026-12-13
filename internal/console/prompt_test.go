package console

import (
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"

	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/testproc"
)

// TestSetPrompt checks SET PROMPT="text": the process's prompt changes,
// case and blanks kept, and the vax.console.prompt setting doesn't;
// /PERMANENT changes the setting too, with SYSPRV, and without it is
// %SYSTEM-F-NOPRIV, changing nothing; "", or no text at all, returns to
// the configured prompt; and a name that only abbreviates PROMPT is still a symbol
// assignment.
func TestSetPrompt(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	saved, had := settings.Get(dclshell.PromptSetting), settings.Exists(dclshell.PromptSetting)

	t.Cleanup(func() {
		if had {
			settings.Set(dclshell.PromptSetting, saved)
		} else {
			_ = settings.Delete(dclshell.PromptSetting)
		}
	})

	d, c, _ := newCommandDispatcher(t)

	_ = settings.Delete(dclshell.PromptSetting)

	if got := c.Prompt(); got != dclshell.DefaultPrompt {
		t.Fatalf("Prompt() = %q unset, want %q", got, dclshell.DefaultPrompt)
	}

	// The process's prompt alone: a LOGIN.COM's SET PROMPT leaves the
	// configuration as it was.
	for _, line := range []string{`SET PROMPT="vax$ "`, `set prompt = "vax$ "`, `SET PROMPT "vax$ "`, `SET PROMPT/NOPERMANENT "vax$ "`} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if got := c.Prompt(); got != "vax$ " {
			t.Errorf("%s: Prompt() = %q, want %q", line, got, "vax$ ")
		}

		if settings.Exists(dclshell.PromptSetting) {
			t.Errorf("%s set %s to %q", line, dclshell.PromptSetting, settings.Get(dclshell.PromptSetting))
		}
	}

	// /PERMANENT, with SYSPRV (the console's SYSTEM has it): the
	// configuration too.
	if err := d.Dispatch(`SET PROMPT="perm> "/PERMANENT`); err != nil {
		t.Fatalf(`SET PROMPT="perm> "/PERMANENT: %v`, err)
	}

	if got, set := c.Prompt(), settings.Get(dclshell.PromptSetting); got != "perm> " || set != "perm> " {
		t.Errorf(`after /PERMANENT: Prompt() = %q, %s = %q; want "perm> " for both`, got, dclshell.PromptSetting, set)
	}

	// "" returns the process to the configured prompt.
	if err := d.Dispatch(`SET PROMPT="mine> "`); err != nil {
		t.Fatal(err)
	}

	if err := d.Dispatch(`SET PROMPT=""`); err != nil {
		t.Fatalf(`SET PROMPT="": %v`, err)
	}

	if got := c.Prompt(); got != "perm> " {
		t.Errorf(`Prompt() = %q after SET PROMPT="", want the configured "perm> "`, got)
	}

	// So does SET PROMPT with no text at all: "If you do not specify the
	// string parameter with the SET PROMPT command, the default DCL prompt
	// ( $ ) is restored" (the DCL Dictionary), with no prompt for it.
	if err := d.Dispatch(`SET PROMPT="mine> "`); err != nil {
		t.Fatal(err)
	}

	if err := d.Dispatch(`SET PROMPT`); err != nil {
		t.Fatalf(`SET PROMPT: %v`, err)
	}

	if got := c.Prompt(); got != "perm> " {
		t.Errorf(`Prompt() = %q after SET PROMPT, want the configured "perm> "`, got)
	}

	// Without SYSPRV, /PERMANENT changes nothing.
	if err := d.Dispatch("SET PROCESS/PRIVILEGES=NOSYSPRV"); err != nil {
		t.Fatal(err)
	}

	err := d.Dispatch(`SET PROMPT/PERMANENT "no> "`)
	if err == nil || !strings.Contains(err.Error(), "NOPRIV") {
		t.Errorf(`SET PROMPT/PERMANENT without SYSPRV: %v, want NOPRIV`, err)
	}

	if got, set := c.Prompt(), settings.Get(dclshell.PromptSetting); got != "perm> " || set != "perm> " {
		t.Errorf(`after a refused /PERMANENT: Prompt() = %q, %s = %q; want "perm> " for both`, got, dclshell.PromptSetting, set)
	}

	if err := d.Dispatch("SET PROCESS/PRIVILEGES=SYSPRV"); err != nil {
		t.Fatal(err)
	}

	// /PERMANENT "" deletes the setting.
	if err := d.Dispatch(`SET PROMPT=""/PERMANENT`); err != nil {
		t.Fatal(err)
	}

	if settings.Exists(dclshell.PromptSetting) || c.Prompt() != dclshell.DefaultPrompt {
		t.Errorf(`SET PROMPT=""/PERMANENT left %s = %q, Prompt() = %q`, dclshell.PromptSetting, settings.Get(dclshell.PromptSetting), c.Prompt())
	}

	if err := d.Dispatch(`SET PROM="X> "`); err != nil {
		t.Fatalf(`SET PROM="X> ": %v`, err)
	}

	if got := c.Prompt(); got != "X> " {
		t.Errorf(`Prompt() = %q after SET PROM="X> ", want "X> "`, got)
	}
}
