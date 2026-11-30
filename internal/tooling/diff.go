package tooling

import "unicode/utf8"

// EditSpan represents a minimal UTF-8-safe byte range [Start, End) to replace with Text.
type EditSpan struct {
	Start int
	End   int
	Text  string
}

// ComputeMinimalEdit computes a single UTF-8-safe replacement span between oldText and newText.
// Returns changed=false when the two strings are identical.
func ComputeMinimalEdit(oldText, newText string) (EditSpan, bool) {
	if oldText == newText {
		return EditSpan{}, false
	}
	minLen := len(oldText)
	if len(newText) < minLen {
		minLen = len(newText)
	}

	prefix := 0
	for prefix < minLen && oldText[prefix] == newText[prefix] {
		prefix++
	}
	// Back up to a valid UTF-8 rune boundary so we never split a multi-byte character.
	for prefix > 0 && !utf8.RuneStart(oldText[prefix]) {
		prefix--
	}

	oldRem := len(oldText) - prefix
	newRem := len(newText) - prefix
	maxSuffix := oldRem
	if newRem < maxSuffix {
		maxSuffix = newRem
	}

	suffix := 0
	for suffix < maxSuffix && oldText[len(oldText)-1-suffix] == newText[len(newText)-1-suffix] {
		suffix++
	}
	// Ensure suffix starts on a valid UTF-8 rune boundary in both strings.
	for suffix > 0 && (!utf8.RuneStart(oldText[len(oldText)-suffix]) || !utf8.RuneStart(newText[len(newText)-suffix])) {
		suffix--
	}

	return EditSpan{
		Start: prefix,
		End:   len(oldText) - suffix,
		Text:  newText[prefix : len(newText)-suffix],
	}, true
}
