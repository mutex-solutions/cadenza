//go:build linux || darwin

package memory

import (
	"fmt"
	"os"
	"syscall"
)

// Harden keeps the whole process out of core files. Call it before anything
// secret is read; on an error the program must not go on.
func Harden() error {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		return fmt.Errorf("forbid core files: %w", err)
	}
	return undumpable()
}

// take gets locked pages with room for n bytes from the system.
func take(n int) ([]byte, error) {
	whole := os.Getpagesize()
	page, err := syscall.Mmap(-1, 0, (n+whole-1)/whole*whole, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		return nil, fmt.Errorf("get memory for a secret: %w", err)
	}
	if err := protect(page); err != nil {
		give(page)
		return nil, err
	}
	return page, nil
}

func protect(page []byte) error {
	if err := leaveOut(page); err != nil {
		return fmt.Errorf("keep a secret out of core files: %w", err)
	}
	if err := syscall.Mlock(page); err != nil {
		return fmt.Errorf("lock the memory of a secret: %w", err)
	}
	return nil
}

// retire shuts wiped pages for good. Their address stays taken, so that no
// later secret comes to lie there; the memory behind it is free again. The
// pages hold nothing any more, so after an error a late reader finds zeros.
func retire(page []byte) {
	_ = syscall.Munlock(page)
	_ = syscall.Mprotect(page, syscall.PROT_NONE)
	drop(page)
}

// give hands back pages that never held a secret.
func give(page []byte) {
	_ = syscall.Munmap(page)
}

// ProtectCaller leaves the hard limit intact so the approved program can
// inherit the original soft limit. The caller remains undumpable on Linux.
func ProtectCaller() (func() error, error) {
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &old); err != nil {
		return nil, err
	}
	off := old
	off.Cur = 0
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &off); err != nil {
		return nil, err
	}
	restore := func() error { return syscall.Setrlimit(syscall.RLIMIT_CORE, &old) }
	if err := undumpable(); err != nil {
		_ = restore()
		return nil, err
	}
	return restore, nil
}
