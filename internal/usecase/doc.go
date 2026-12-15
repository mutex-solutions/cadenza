// Package usecase wires the bounded contexts' services. Each sub-package is
// one context's use cases; contexts call each other only through these
// services or events, never through each other's repositories.
package usecase
