package diag

import "strings"

// FindKeyword finds the keyword word is in a qualifier's table of keywords
// (/SHOW's, /CHECK's, ...), ignoring case, whole or cut short, and says how
// many it could be: 1 if the result is good, 0 if none, and more if it's
// ambiguous. A whole keyword is itself, even if it starts another, as
// DCL's keywords are.
//
// It's a generic function: [T any] is a type parameter, so one function
// serves any table, whatever type its values are; the caller's map fixes
// what T is.
func FindKeyword[T any](keywords map[string]T, word string) (T, int) {
	word = strings.ToUpper(word)

	if found, ok := keywords[word]; ok {
		return found, 1
	}

	// found starts as T's zero value, which the caller gets back if
	// nothing matches; the count tells it not to use it then.
	var found T

	matches := 0

	for name, value := range keywords {
		if word != "" && strings.HasPrefix(name, word) {
			found = value
			matches++
		}
	}

	return found, matches
}
