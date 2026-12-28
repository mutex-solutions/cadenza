// Package filenames finds paths that differ only by capitals. They clash on
// case-insensitive disks, the default on a Mac.
//
// The phone app also imports code without extensions. Steps.tsx and steps.ts
// can coexist on disk, but an import of ./Steps can resolve to steps.ts.
//
// The command is `cadenza-check names`.
package filenames
