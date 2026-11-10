package buffer

import "unicode"

// IsWordRune reports whether r is a word character: a letter, a digit or an
// underscore. Word motions, whole-word search and the prompt fields share it.
func IsWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}
