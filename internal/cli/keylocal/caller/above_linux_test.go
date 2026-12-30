package caller

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// running is a program that goes on until the test ends it, and a hold on it.
func running(t *testing.T) (*os.File, func()) {
	t.Helper()
	cmd := exec.Command("cat")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	h := hold(cmd.Process.Pid)
	if h == nil {
		t.Fatal("no hold")
	}
	end := func() { _ = in.Close(); _ = cmd.Wait() }
	t.Cleanup(end)
	return h, end
}

// An agent (7) starts a shell (8) for ask (9). The agent's own parent (2) also
// starts others.
func TestTheAgentIsFoundAboveItsShells(t *testing.T) {
	type world struct {
		at    map[int]place
		kinds map[int]kind
	}
	plain := func() world {
		return world{
			map[int]place{9: {parent: 8, session: 2}, 8: {parent: 7, session: 2}, 7: {parent: 2, session: 2}, 2: {parent: 1, session: 2}},
			map[int]kind{8: shell},
		}
	}
	for name, c := range map[string]struct {
		change func(world)
		want   []Step
	}{
		"a shell in the agent's session":   {func(world) {}, []Step{{8, true}, {7, false}}},
		"the agent itself":                 {func(w world) { w.kinds[8] = program }, []Step{{8, false}}},
		"timeout":                          {func(w world) { w.kinds[8] = wrapper }, []Step{{8, true}, {7, false}}},
		"the agent is a script":            {func(w world) { w.kinds[7] = shell }, []Step{{8, true}, {7, true}, {2, false}}},
		"a launcher without a terminal":    {func(w world) { w.at[8], w.at[9] = place{7, 8, 0}, place{8, 8, 0} }, []Step{{8, true}, {7, false}}},
		"a session leader with a terminal": {func(w world) { w.at[8], w.at[9] = place{7, 8, 1}, place{8, 8, 1} }, []Step{{8, false}}},
		"a script leading its session": {func(w world) {
			w.kinds[7] = shell
			w.at[7], w.at[8], w.at[9] = place{2, 7, 1}, place{7, 7, 1}, place{8, 7, 1}
		}, []Step{{8, true}, {7, false}}},
		"a terminal's shell at the top of a container": {func(w world) { w.at[8], w.at[9] = place{0, 8, 1}, place{8, 8, 1} }, []Step{{8, false}}},
		"the same below a small first program":         {func(w world) { w.at[8], w.at[9] = place{1, 8, 1}, place{8, 8, 1} }, []Step{{8, false}}},
		"only a shell":                                 {func(w world) { w.at[8] = place{1, 2, 0} }, nil},
		"only a session-leading shell":                 {func(w world) { w.at[8], w.at[9] = place{1, 8, 0}, place{8, 8, 0} }, nil},
		"nothing":                                      {func(w world) { w.at[9] = place{1, 9, 0} }, nil},
		"taken in by another":                          {func(w world) { w.at[9] = place{7, 8, 0} }, nil},
		"its shell taken in":                           {func(w world) { w.at[8] = place{7, 6, 0}; w.at[9] = place{8, 6, 0} }, nil},
		"taken in by the system":                       {func(w world) { w.kinds[7] = collector }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := plain()
			c.change(w)
			a := climb(9, func(pid int) place { return w.at[pid] }, func(pid int) kind { return w.kinds[pid] },
				func(int) *os.File { return hold(os.Getpid()) })
			defer a.Close()
			if !slices.Equal(a.Steps, c.want) || c.want != nil && len(a.holds) != len(a.Steps) {
				t.Errorf("%+v with %d holds, want %+v", a.Steps, len(a.holds), c.want)
			}
		})
	}
}

// treeOf holds a shell or two and the agent above them, and the asking command.
func treeOf(t *testing.T, above ...*os.File) *Tree {
	t.Helper()
	tree := &Tree{}
	for i, h := range above {
		tree.above.Steps = append(tree.above.Steps, Step{PID: i + 1, Passing: i < len(above)-1})
		tree.above.holds = append(tree.above.holds, h)
	}
	t.Cleanup(tree.Close)
	return tree
}

// clock starts the while of a tree when the tree does, and ends it when a test
// says so.
type clock struct {
	began chan time.Duration
	over  chan time.Time
}

func (tree *Tree) by(t *testing.T, asker *os.File) clock {
	t.Helper()
	c := clock{make(chan time.Duration, 1), make(chan time.Time)}
	tree.asker = asker
	if err := tree.settle(func(d time.Duration) <-chan time.Time { c.began <- d; return c.over }); err != nil {
		t.Fatal(err)
	}
	return c
}

// decided waits until the while that ended has had its effect.
func (tree *Tree) decided(t *testing.T) {
	t.Helper()
	for range 5000 {
		tree.mu.Lock()
		ok := !slices.ContainsFunc(tree.above.Steps[:1], func(s Step) bool { return s.Passing })
		tree.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("never decided")
}

func (tree *Tree) agent() int {
	tree.mu.Lock()
	defer tree.mu.Unlock()
	if s := tree.root(); s != nil {
		return s.PID
	}
	return 0
}

// The while begins with the end of the asking command, though nothing else
// happens then: no tick of a clock and no later command.
func TestAShellThatStaysIsTheAgent(t *testing.T) {
	t.Run("ends with the asking", func(t *testing.T) {
		sh, shEnds := running(t)
		agent, _ := running(t)
		asker, askerEnds := running(t)
		tree := treeOf(t, sh, agent)
		c := tree.by(t, asker)
		if tree.agent() != 1 {
			t.Error("a shell that is there was passed over")
		}
		askerEnds()
		if d := <-c.began; d != 3*time.Second {
			t.Errorf("a while of %s", d)
		}
		shEnds()
		c.over <- time.Time{}
		if tree.agent() != 2 || tree.Gone() {
			t.Errorf("the agent is %d", tree.agent())
		}
	})
	t.Run("stays a little longer", func(t *testing.T) {
		sh, shEnds := running(t)
		agent, _ := running(t)
		asker, askerEnds := running(t)
		tree := treeOf(t, sh, agent)
		c := tree.by(t, asker)
		askerEnds()
		<-c.began
		if tree.Gone() {
			t.Error("gone while the shell is there")
		}
		c.over <- time.Time{}
		tree.decided(t)
		shEnds()
		if tree.agent() != 0 || !tree.Gone() {
			t.Errorf("the key of a script went to what started it: %d", tree.agent())
		}
	})
	t.Run("the agent is gone", func(t *testing.T) {
		agent, ends := running(t)
		other, _ := running(t)
		asker, askerEnds := running(t)
		tree := treeOf(t, agent, other)
		tree.above.Steps[0].Passing = false
		tree.by(t, asker)
		ends()
		if tree.agent() != 0 || tree.Gone() { // the first command may still run
			t.Errorf("the agent is %d, gone %t", tree.agent(), tree.Gone())
		}
		if askerEnds(); !tree.Gone() {
			t.Error("not gone")
		}
	})
}

func TestKindOfAProgram(t *testing.T) {
	args := []string{"key", "ask", "TOKEN"}
	for name, c := range map[string]struct {
		exe, comm, line string
		want            kind
	}{
		"bash":                    {"/usr/bin/bash", "bash", "bash\x00-c\x00x\x00", shell},
		"a script":                {"/usr/bin/bash", "agent.sh", "/bin/bash\x00agent.sh\x00", shell},
		"an upgraded shell":       {"/usr/bin/zsh (deleted)", "zsh", "zsh\x00", shell},
		"a program":               {"/usr/bin/node", "node", "node\x00agent.js\x00", program},
		"timeout":                 {"/usr/bin/timeout", "timeout", "timeout\x00100\x00cadenza\x00key\x00ask\x00TOKEN\x00", wrapper},
		"timeout of another name": {"/usr/bin/timeout", "timeout", "timeout\x00100\x00cadenza\x00key\x00ask\x00OTHER\x00", program},
		"one that isn't seen":     {"", "agent", "agent\x00", program},
		"sudo, not seen either":   {"", "sudo", "sudo\x00cadenza\x00key\x00ask\x00TOKEN\x00", wrapper},
		"the same command":        {"/usr/bin/cadenza", "cadenza", "cadenza\x00key\x00ask\x00TOKEN\x00", program},
		"sh is busybox":           {"/bin/busybox", "sh", "/bin/sh\x00-c\x00x\x00", shell},
		"busybox sh":              {"/bin/busybox", "busybox", "busybox\x00sh\x00-c\x00x\x00", shell},
		"busybox httpd":           {"/bin/busybox", "httpd", "httpd\x00-f\x00", program},
		"busybox by itself":       {"/bin/busybox", "busybox", "busybox\x00", program},
		"toybox":                  {"/bin/toybox", "toybox", "toybox\x00sh\x00", shell},
		"the user's systemd":      {"", "systemd", "/usr/lib/systemd/systemd\x00--user\x00", collector},
	} {
		dir := t.TempDir()
		for file, text := range map[string]string{"comm": c.comm + "\n", "cmdline": c.line} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if c.exe != "" {
			if err := os.Symlink(c.exe, filepath.Join(dir, "exe")); err != nil {
				t.Fatal(err)
			}
		}
		if got := kindOf(dir, args); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestStatIsRead(t *testing.T) {
	if p := stat(os.Getpid()); p.parent != os.Getppid() {
		t.Errorf("%+v", p)
	}
	if p := stat(-1); p != (place{}) {
		t.Errorf("%+v of nobody", p)
	}
}
