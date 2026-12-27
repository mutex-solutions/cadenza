// Package grant keeps the one request for a key a helper has at a time: from
// the ask of an agent's program, through the person's answer, to its end. It
// alone opens the sealed answer, and it wipes the key before the next request
// gets the place.
package grant
