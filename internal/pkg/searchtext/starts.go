package searchtext

import "strings"

// StartsWords is whether each of words starts a word of s, as the index of s
// would find it. A search asks it of many titles, so for the usual ones, all
// ASCII, it makes no index.
func StartsWords(s string, words []string) bool {
	index := ""
	for _, w := range words {
		if plainWord(w) && ascii(s) {
			if !startsWord(s, w) {
				return false
			}
			continue
		}
		if index == "" {
			index = " " + Index(s)
		}
		if !strings.Contains(index, " "+w) {
			return false
		}
	}
	return true
}

// startsWord is StartsWords for an ASCII s and one plainWord.
func startsWord(s, w string) bool {
	if len(w) > MaxWordRunes {
		return false
	}
	for i := 0; i+len(w) <= len(s); i++ {
		if (i == 0 || !inWord(s[i-1])) && strings.EqualFold(s[i:i+len(w)], w) {
			return true
		}
	}
	return false
}

// plainWord is whether w is a word of lowercase ASCII letters and digits.
func plainWord(w string) bool {
	for i := range len(w) {
		if !letterOrDigit(w[i]) {
			return false
		}
	}
	return w != ""
}

// letterOrDigit is whether c is a lowercase ASCII letter or a digit.
func letterOrDigit(c byte) bool { return 'a' <= c && c <= 'z' || '0' <= c && c <= '9' }

// inWord is whether c is part of an ASCII word, in either case.
func inWord(c byte) bool { return letterOrDigit(c) || 'A' <= c && c <= 'Z' }
