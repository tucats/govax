package edt

import "testing"

// TestPromptAt finds a definition's prompts (prompts.go): `?` and a
// quoted text, either quote, FIND's between its NUL quotes.
func TestPromptAt(t *testing.T) {
	t.Parallel()

	cases := []struct {
		def        string
		start, end int
		text       string
		ok         bool
	}{
		{"EXT ?'Command: '", 4, 16, "Command: ", true},
		{findDefinition, 1, 16, "Search for: ", true},
		{`S/?'Find: '/?" Substitute: "/`, 2, 11, "Find: ", true},
		{"?'open", 0, 6, "open", true},
		{"W D+C", 0, 0, "", false},
		{"?", 0, 0, "", false},
	}

	for _, c := range cases {
		start, text, end, ok := promptAt(c.def)
		if ok != c.ok || ok && (start != c.start || end != c.end || text != c.text) {
			t.Errorf("promptAt(%q) = %d, %q, %d, %v, want %d, %q, %d, %v",
				c.def, start, text, end, ok, c.start, c.text, c.end, c.ok)
		}
	}
}
