package caller

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// mostAbove is how many programs may only pass a command on.
const mostAbove = 16

// Look finds the programs above this one, stopping at a shell leading
// a terminal session or a program that does not just pass the command on.
// It finds nothing where neither is visible.
func Look() Above {
	above := climb(os.Getpid(), stat, func(pid int) kind { return kindOf("/proc/"+strconv.Itoa(pid), os.Args[1:]) }, hold)
	if len(above.Steps) != len(above.holds) {
		above.Close()
		return Above{}
	}
	return above
}

// climb gives more holds than steps where it finds no agent.
func climb(pid int, stat func(int) place, kindOf func(int) kind, hold func(int) *os.File) (a Above) {
	none := func() Above { a.Steps = nil; return a }
	own := hold(pid)
	if own == nil {
		return a
	}
	a.holds = append(a.holds, own)
	for len(a.holds) <= mostAbove+1 {
		at := stat(pid)
		// Of a session that isn't its parent's, and not its first: the program
		// that started it is gone, and another one took it in.
		if !at.hasParent(pid, stat) {
			return none()
		}
		up := hold(at.parent)
		if up == nil {
			return none()
		}
		a.holds = append(a.holds, up)
		what := kindOf(at.parent)
		// Both there after all of that: the numbers were theirs the whole time.
		if stat(pid).parent != at.parent || ended(a.holds[len(a.holds)-2]) || ended(up) || what == collector {
			return none()
		}
		pid = at.parent
		passing := what == wrapper || what == shell
		if what == shell {
			at := stat(pid)
			passing = at.session != pid || at.terminal == 0
		}
		a.Steps = append(a.Steps, Step{PID: pid, Passing: passing})
		if !passing {
			_ = own.Close()
			a.holds = a.holds[1:]
			return a
		}
	}
	return none()
}

func hold(pid int) *os.File {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil
	}
	return os.NewFile(uintptr(fd), "program above")
}

// place is where a program stands among the others.
type place struct{ parent, session, terminal int }

func (p place) hasParent(pid int, stat func(int) place) bool {
	return p.parent > 1 && (p.session == pid || stat(p.parent).session == p.session)
}

func stat(pid int) (p place) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return p
	}
	// The name before it may hold anything, also brackets.
	text := string(raw)
	fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
	if len(fields) < 5 {
		return p
	}
	for i, to := range map[int]*int{1: &p.parent, 3: &p.session, 4: &p.terminal} {
		*to, _ = strconv.Atoi(fields[i])
	}
	return p
}

type kind int

const (
	program   kind = iota
	shell          // or a script of one
	wrapper        // was given the command to run, as timeout is
	collector      // the system's own, which takes in what lost its parent
)

// kindOf the program with this folder in /proc, for a command with these
// arguments. One that lets nobody see its file is no shell: those don't.
func kindOf(dir string, args []string) kind {
	comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
	name := strings.TrimSuffix(string(comm), "\n")
	if name == "systemd" || name == "init" {
		return collector
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
	line := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	exe, err := os.Readlink(filepath.Join(dir, "exe"))
	if err == nil {
		file := filepath.Base(strings.TrimSuffix(exe, " (deleted)"))
		if file == "busybox" || file == "toybox" {
			// One file does many jobs: its name says which, or its first argument.
			file = name
			if (file == "busybox" || file == "toybox") && len(line) > 1 {
				file = line[1]
			}
		}
		if isShell(file) {
			return shell
		}
	}
	if len(args) > 0 && len(line) > len(args)+1 && slices.Equal(line[len(line)-len(args):], args) {
		return wrapper
	}
	return program
}

func isShell(name string) bool {
	switch name {
	case "sh", "ash", "bash", "dash", "zsh", "ksh", "ksh93", "mksh", "csh", "tcsh", "fish", "nu", "pwsh":
		return true
	}
	return false
}
