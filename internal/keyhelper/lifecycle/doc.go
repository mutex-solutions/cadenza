// Package lifecycle is what root does with the key helper once it is
// installed: say whose programs may ask it for a key, make it forget who it
// is, and take it off the computer.
//
// Each step stops the helper first and starts it last. A command that was
// killed half way leaves a helper that doesn't run, and running the command
// again finishes it.
package lifecycle
