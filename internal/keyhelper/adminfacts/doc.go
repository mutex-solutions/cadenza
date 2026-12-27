// Package adminfacts answers one question: can agents on this computer become
// an administrator without a person, and so take a key from the helper?
//
// Only root can know. So there are two sides: Check runs in the helper, puts a
// file with a fresh random name into a folder and waits for the answer of that
// name; Write is root's job, which takes the file away, looks, and answers in
// a folder only root can write. Whatever isn't certain is "unknown".
package adminfacts
