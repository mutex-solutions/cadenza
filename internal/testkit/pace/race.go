//go:build race

package pace

// A shared Mac needs up to six times as long as a computer of one's own. What
// these limits look for takes minutes, not seconds.
const factor = 12
