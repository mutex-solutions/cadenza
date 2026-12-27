// Package pairing keeps who the key helper is: its key pair, the server it
// belongs to, and the strongest warning about its computer. All of it is in
// three files of one folder that only the helper's own account may change.
// When something about a file is not as this package writes it, nothing is
// guessed or repaired: the helper refuses, and an administrator resets it.
package pairing
