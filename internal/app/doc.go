// Package app is the composition root: it reads the configuration, builds
// every layer through wire (wire.go, generated into wire_gen.go), routes
// HTTP, and runs the background jobs. It is the only package that knows
// which implementation backs each port.
package app
