package caller

import (
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Tree is what stood above the asking command. Later commands come from there
// too, also after the asking command has ended.
type Tree struct {
	mu    sync.Mutex
	above Above
	asker *os.File // held until it is known what ended with it
	quit  *os.File // its end tells settle to stop
	done  chan struct{}
}

// settling is how long after the asking command its shell may still go on and
// count as one that ended with it.
const settling = 3 * time.Second

// Asking takes over what the asking command found above itself, while that is
// still connected. An unrestricted helper does not need a tree.
func Asking(c *net.UnixConn, above Above) (*Tree, bool) {
	own, err := look(os.Getpid())
	if err != nil || !own.restricted() {
		above.Close()
		return &Tree{}, err == nil
	}
	tree := &Tree{above: above}
	pid, hold, err := peer(c)
	if err != nil {
		tree.Close()
		return nil, false
	}
	tree.asker = os.NewFile(uintptr(hold), "asking command")
	asker, err := look(pid)
	if err != nil || asker != own || ended(tree.asker) || tree.root() == nil {
		tree.Close()
		return nil, false
	}
	if tree.settle(time.After) != nil {
		tree.Close()
		return nil, false
	}
	return tree, true
}

// settle decides by itself who the agent is, once a while has passed since the
// asking command ended: what is still there then doesn't pass its place on any
// more. The while begins with that end, whenever anybody else looks here.
func (tree *Tree) settle(after func(time.Duration) <-chan time.Time) error {
	hear, quit, err := os.Pipe()
	if err != nil {
		return err
	}
	tree.quit, tree.done = quit, make(chan struct{})
	go func() {
		defer close(tree.done)
		defer hear.Close()
		if waitFor(tree.asker, hear) {
			return
		}
		while := after(settling)
		quitted := make(chan struct{})
		go func() { defer close(quitted); waitFor(hear) }()
		select {
		case <-while:
			tree.decide()
			<-quitted // hear is closed after that
		case <-quitted:
		}
	}()
	return nil
}

func (tree *Tree) decide() {
	tree.mu.Lock()
	defer tree.mu.Unlock()
	if root := tree.root(); root != nil {
		root.Passing = false
	}
}

// waitFor waits until one of them has something to say, as a program that ended
// has, and reports whether the last one did.
func waitFor(files ...*os.File) bool {
	poll := make([]unix.PollFd, len(files))
	for i, f := range files {
		poll[i] = unix.PollFd{Fd: int32(f.Fd()), Events: unix.POLLIN} //nolint:gosec // a file number
	}
	for {
		if _, err := unix.Poll(poll, -1); err != unix.EINTR {
			return err != nil || poll[len(poll)-1].Revents != 0
		}
	}
}

// root is the agent: the nearest program above the asking command that isn't
// gone, or nil. A shell that is still there may be the agent itself. The key
// isn't for what else the program above it started.
//
// The root only says whose commands these are. It may be less shut in than
// they are, as an agent that shuts in each command anew: Room compares every
// command itself.
func (tree *Tree) root() *Step {
	for i, step := range tree.above.Steps {
		if !ended(tree.above.holds[i]) {
			return &tree.above.Steps[i]
		}
		if !step.Passing {
			break
		}
	}
	return nil
}

// Gone reports that the asking command has ended and nobody is left whose later
// commands could use the key.
func (tree *Tree) Gone() bool {
	if tree == nil {
		return false
	}
	tree.mu.Lock()
	defer tree.mu.Unlock()
	return tree.asker != nil && ended(tree.asker) && tree.root() == nil
}

// Close releases the process references.
func (tree *Tree) Close() {
	if tree == nil {
		return
	}
	if tree.quit != nil {
		_ = tree.quit.Close()
		<-tree.done
	}
	tree.above.Close()
	if tree.asker != nil {
		_ = tree.asker.Close()
	}
}

func (tree *Tree) contains(pid int) bool {
	tree.mu.Lock()
	defer tree.mu.Unlock()
	root := tree.root()
	return root != nil && descends(pid, root.PID, func(pid int) int { return stat(pid).parent }) && tree.root() == root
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

// ended reports whether a held program is gone, also where nobody has asked yet
// how it ended.
func ended(hold *os.File) bool {
	poll := []unix.PollFd{{Fd: int32(hold.Fd()), Events: unix.POLLIN}} //nolint:gosec // a file number
	for {
		n, err := unix.Poll(poll, 0)
		if err != unix.EINTR {
			return err != nil || n > 0
		}
	}
}
