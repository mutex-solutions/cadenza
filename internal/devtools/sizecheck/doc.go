// Package sizecheck enforces the size limits of the code guidelines: lines per
// file, lines per function and arguments per function, for Go and TypeScript.
//
// Files and functions that were already over a hard limit when the check was
// introduced sit in a baseline that can only shrink: a baselined entry may not
// grow, and an entry that shrank must be lowered in the same change. Generated
// files (marked "Code generated … DO NOT EDIT." or listed in the baseline) are
// skipped. The command is cmd/cadenza-check.
package sizecheck
