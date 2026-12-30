// Package keydomain holds the rules of letting an agent's program use a key
// without giving the agent the key: which computer may ask, how a request
// goes from asked to over, and how long a computer waits before it asks again.
//
// The server never sees the key. What it keeps of an answer is sealed for the
// computer that asked, and only until that computer fetched it.
package keydomain
