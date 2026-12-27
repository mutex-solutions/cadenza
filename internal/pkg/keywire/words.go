package keywire

import (
	"crypto/sha256"
	_ "embed"
	"strings"
)

// The BIP-39 English list, unchanged; its licence is in words.LICENSE.
//
//go:embed words.txt
var wordList string

// Words are what a person compares on two screens to know that both talk about
// the same helper: 88 bits of what it is and where it belongs.
func Words(p Pair) [8]string {
	list := strings.Fields(wordList)
	sum := sha256.Sum256(append([]byte("cadenza key words v1\n"+p.Server+"\n"+p.Account+"\n"+p.Machine+"\n"+p.User+"\n"), p.Public...))
	var out [8]string
	for i := range out {
		at := 0
		for bit := i * 11; bit < (i+1)*11; bit++ {
			at = at<<1 | int(sum[bit/8]>>(7-bit%8)&1)
		}
		out[i] = list[at]
	}
	return out
}
