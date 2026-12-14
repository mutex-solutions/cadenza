// Package licensecheck checks that every dependency shipped in Cadenza's
// binaries and apps has a licence compatible with Apache-2.0. Go modules are
// classified from their licence file; npm packages by their SPDX expression.
// The policy (allowed licences and hand-reviewed exceptions) is a committed
// text file; the command is cmd/cadenza-check.
package licensecheck
