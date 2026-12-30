package caller

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Tree holds the agent above the asking command. Later commands
// can be its children too, even after the asking command has exited.
type Tree struct {
	root int
	hold *os.File
}

// Asking finds a root for later commands while the asker is still connected.
// An unrestricted helper does not need a tree.
func Asking(c *net.UnixConn) (Tree, bool) {
	own, err := look(os.Getpid())
	if err != nil {
		return Tree{}, false
	}
	if !own.restricted() {
		return Tree{}, true
	}
	pid, hold, err := peer(c)
	if err != nil {
		return Tree{}, false
	}
	defer unix.Close(hold)
	asker, err := look(pid)
	if err != nil || asker != own {
		return Tree{}, false
	}
	tree := askingRoot(pid, holdParent)
	if !tree.contains(pid) || unix.PidfdSendSignal(hold, 0, nil, 0) != nil {
		tree.Close()
		return Tree{}, false
	}
	return tree, true
}

// askingRoot is the nearest program above pid that isn't a shell: a shell can
// go away as soon as ask returns. Where no such program can be seen, as inside
// a sandbox of its own, it is the last shell below that, and later commands
// are taken while it lives. It is never process 1.
//
// The root only says whose commands these are. It may be less shut in than
// they are, as an agent that shuts in each command anew: Room compares every
// command itself.
func askingRoot(pid int, step func(int) (Tree, bool)) Tree {
	var last Tree
	for range 256 {
		tree, shell := step(pid)
		if tree.root <= 1 {
			tree.Close()
			return last
		}
		last.Close()
		if !shell {
			return tree
		}
		last, pid = tree, tree.root
	}
	last.Close()
	return Tree{}
}

func holdParent(pid int) (Tree, bool) {
	root := parent(pid)
	if root <= 1 {
		return Tree{}, false
	}
	fd, err := unix.PidfdOpen(root, 0)
	if err != nil {
		return Tree{}, false
	}
	shell, known := shellOf("/proc/" + strconv.Itoa(root))
	if !known || parent(pid) != root || unix.PidfdSendSignal(fd, 0, nil, 0) != nil {
		_ = unix.Close(fd)
		return Tree{}, false
	}
	return Tree{root, os.NewFile(uintptr(fd), "asking parent")}, shell
}

func shellOf(dir string) (shell, known bool) {
	exe, err := os.Readlink(dir + "/exe")
	if err != nil {
		return false, false
	}
	name := filepath.Base(strings.TrimSuffix(exe, " (deleted)"))
	if name == "busybox" || name == "toybox" {
		// One executable does many jobs. Only go past a known shell.
		comm, err := os.ReadFile(dir + "/comm")
		return true, err == nil && isShell(strings.TrimSuffix(string(comm), "\n"))
	}
	return isShell(name), true
}

func isShell(name string) bool {
	switch name {
	case "sh", "ash", "bash", "dash", "zsh", "ksh", "ksh93", "mksh", "csh", "tcsh", "fish", "nu", "pwsh":
		return true
	}
	return false
}

// Close releases the process reference.
func (tree Tree) Close() {
	if tree.hold != nil {
		_ = tree.hold.Close()
	}
}

func parent(pid int) int {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(raw)) {
		if value, ok := strings.CutPrefix(line, "PPid:"); ok {
			n, _ := strconv.Atoi(strings.TrimSpace(value))
			return n
		}
	}
	return 0
}

func (tree Tree) contains(pid int) bool {
	return tree.hold != nil && descends(pid, tree.root, parent) && unix.PidfdSendSignal(int(tree.hold.Fd()), 0, nil, 0) == nil
}

func descends(pid, root int, above func(int) int) bool {
	for depth := 0; pid > 1 && depth < 256; depth++ {
		if pid == root {
			return true
		}
		pid = above(pid)
	}
	return false
}
