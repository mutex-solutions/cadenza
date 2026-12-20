// Package sizecheck enforces size limits for Go and TypeScript: lines per
// file, lines per function and arguments per function.
//
// Code already over a hard limit sits in a baseline that can only shrink: a
// baselined entry may not grow, and an entry that shrank must be lowered in
// the same change. Generated files (marked "Code generated … DO NOT EDIT." or
// listed in the baseline) are skipped.
package sizecheck
