package buffer

import "testing"

func TestIsWordRune(t *testing.T) {
	for _, r := range []rune{'a', 'Z', '9', '_', 'é', '日'} {
		if !IsWordRune(r) {
			t.Errorf("IsWordRune(%q) = false", r)
		}
	}
	for _, r := range []rune{' ', '.', '-', '\t'} {
		if IsWordRune(r) {
			t.Errorf("IsWordRune(%q) = true", r)
		}
	}
}
