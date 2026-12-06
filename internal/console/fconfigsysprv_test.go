package console_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestFConfigNeedsSYSPRV runs vax.sysprv.fconfig end to end (Phase 147,
// the author's answer to the security review): with the key on, F$CONFIG
// is refused to PRIV94, who doesn't hold SYSPRV, with SS$_NOPRIV, and
// answered once it turns SYSPRV on; with the key off, as before, it is
// answered without it. STARTUP.COM, which reads the memory sizes with
// F$CONFIG, runs as SYSTEM, who holds SYSPRV, so the key doesn't stop it.
func TestFConfigNeedsSYSPRV(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	t.Run("startup", func(t *testing.T) {
		setSetting(t, corevms.FConfigSYSPRVSetting, "true")

		c, buf := scheduledConsole(t, longQuantum, brbSelf)
		c.Paths = respath.New(nil, bootdata.FS)
		d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

		if err := c.RunStartup(d.Dispatch); err != nil && !vmserrors.MessageInhibited(err) {
			t.Fatalf("STARTUP.COM: %v\n%s", err, buf)
		}

		if strings.Contains(buf.String(), "NOPRIV") {
			t.Errorf("STARTUP.COM was refused:\n%s", buf)
		}
	})

	for _, on := range []bool{true, false} {
		name := "off"
		if on {
			name = "on"
		}

		t.Run(name, func(t *testing.T) {
			setSetting(t, corevms.FConfigSYSPRVSetting, map[bool]string{true: "true", false: "false"}[on])
			setSetting(t, "vax.language", "fconfig147")

			c, buf := scheduledConsole(t, longQuantum, brbSelf)
			d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
			dispatch := func(line string) string {
				t.Helper()
				buf.Reset()

				if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
					buf.WriteString("%" + err.Error() + "\n")
				}

				return strings.TrimSpace(strings.ReplaceAll(buf.String(), "\r", ""))
			}

			priv94Account.become(c)

			const read = `WRITE SYS$OUTPUT F$CONFIG("vax.language")`

			got := dispatch(read)
			t.Logf("without SYSPRV: %s", got)

			if on && (strings.Contains(got, "fconfig147") || !strings.Contains(got, "NOPRIV")) {
				t.Errorf("key on, without SYSPRV:\n%s", got)
			}

			if !on && got != "fconfig147" {
				t.Errorf("key off:\n%s", got)
			}

			if got := dispatch("SET PROCESS/PRIVILEGES=SYSPRV"); got != "" {
				t.Fatalf("SET PROCESS/PRIVILEGES=SYSPRV: %s", got)
			}

			if got := dispatch(read); got != "fconfig147" {
				t.Errorf("with SYSPRV:\n%s", got)
			}
		})
	}
}
