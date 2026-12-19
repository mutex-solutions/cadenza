// Package turnstile checks Cloudflare Turnstile tokens: the proof a person,
// not a script, filled in a public form (asking for a sign-in code, setting
// up the server, reporting content, accepting an invite). It is optional:
// without both keys it is off and checks nothing.
package turnstile
