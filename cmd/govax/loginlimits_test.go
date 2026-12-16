package main

import (
	"testing"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/sshline"
)

// setKeys sets the configuration keys in values for the test, each put
// back as it was when the test ends.
func setKeys(t *testing.T, values map[string]string) {
	t.Helper()

	for key, value := range values {
		old, had := settings.Get(key), settings.Exists(key)

		t.Cleanup(func() {
			if had {
				settings.Set(key, old)
			} else {
				_ = settings.Delete(key)
			}
		})

		settings.Set(key, value)
	}
}

// TestLoginLimits: the listeners' limits before login and the account
// limit come from their keys, a value out of bounds taken as unset
// (docs/SECURITY.md, findings S1-8 and S1-9). It sets the process's
// configuration, so it doesn't run in parallel.
func TestLoginLimits(t *testing.T) {
	setKeys(t, map[string]string{pendingKey: "", pendingAddressKey: "", graceKey: "", accountFailuresKey: ""})

	want := loginLimits{grace: sshline.DefaultLoginGrace, pending: sshline.DefaultMaxPending, perAddress: sshline.DefaultMaxPendingPerAddress}
	if got := configuredLoginLimits(); got != want || accountFailures() != 0 {
		t.Errorf("the defaults are %+v and %d, want %+v and 0", got, accountFailures(), want)
	}

	setKeys(t, map[string]string{pendingKey: "40", pendingAddressKey: "12", graceKey: "20", accountFailuresKey: "50"})

	want = loginLimits{grace: 20 * time.Second, pending: 40, perAddress: 12}
	if got := configuredLoginLimits(); got != want || accountFailures() != 50 {
		t.Errorf("the limits are %+v and %d, want %+v and 50", got, accountFailures(), want)
	}

	setKeys(t, map[string]string{graceKey: "5", pendingKey: "0"})

	if got := configuredLoginLimits(); got.grace != sshline.DefaultLoginGrace || got.pending != sshline.DefaultMaxPending {
		t.Errorf("out-of-bounds values gave %+v", got)
	}

	for key, bad := range map[string]string{pendingKey: "0", pendingAddressKey: "x", graceKey: "601", accountFailuresKey: "-1"} {
		if err := rangeValidatorFor(t, key)(bad); err == nil {
			t.Errorf("%s=%s was accepted", key, bad)
		}
	}
}

// rangeValidatorFor is key's validator among multiuserKeys.
func rangeValidatorFor(t *testing.T, key string) func(string) error {
	t.Helper()

	for _, k := range multiuserKeys() {
		if k.Name == key {
			return k.Validate
		}
	}

	t.Fatalf("no key %s", key)

	return nil
}
