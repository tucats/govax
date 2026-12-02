package pli

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/diag"
)

// checkKeywords are /CHECK's keywords (the 1983 manual's 3.2: ALL, NONE,
// [NO]BOUNDS), each what it makes of BOUNDS.
var checkKeywords = map[string]bool{
	"ALL":      true,
	"NONE":     false,
	"BOUNDS":   true,
	"NOBOUNDS": false,
}

// CheckKeywords is whether /CHECK's keywords, applied in order, ask for
// BOUNDS. No keywords is /CHECK alone, ALL. A keyword may be cut short
// while it stays one keyword's start.
func CheckKeywords(words []string) (bool, error) {
	if len(words) == 0 {
		return true, nil
	}

	bounds := false

	for _, word := range words {
		on, matches := diag.FindKeyword(checkKeywords, word)

		switch matches {
		case 0:
			return false, fmt.Errorf("/CHECK has no keyword %s; give ALL, NONE, or [NO]BOUNDS", strings.ToUpper(word))
		case 1:
			bounds = on
		default:
			return false, fmt.Errorf("/CHECK's keyword %s is ambiguous; give ALL, NONE, or [NO]BOUNDS", strings.ToUpper(word))
		}
	}

	return bounds, nil
}
