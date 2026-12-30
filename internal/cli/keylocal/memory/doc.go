// Package memory keeps a person's key in the helper's memory: outside Go's
// own memory, which copies and never wipes, locked so that it is not swapped
// to disk, left out of core files, and overwritten when it is done with.
// What net/http copies while it sends a request is not covered.
package memory
