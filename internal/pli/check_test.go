package pli

import (
	"strings"
	"testing"
)

// TestCheckKeywords checks /CHECK's keywords: alone ALL, the last word
// winning, cut short, and the errors.
func TestCheckKeywords(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		words []string
		want  bool
	}{
		{nil, true},
		{[]string{"BOUNDS"}, true},
		{[]string{"bo"}, true},
		{[]string{"NONE"}, false},
		{[]string{"ALL", "NOBOUNDS"}, false},
		{[]string{"NOB", "ALL"}, true},
	} {
		if got, err := CheckKeywords(c.words); err != nil || got != c.want {
			t.Errorf("CheckKeywords(%q) = %v, %v; want %v", c.words, got, err, c.want)
		}
	}

	if _, err := CheckKeywords([]string{"OVERFLOW"}); err == nil || !strings.Contains(err.Error(), "no keyword OVERFLOW") {
		t.Errorf("OVERFLOW: %v", err)
	}

	if _, err := CheckKeywords([]string{"N"}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("N: %v", err)
	}
}
