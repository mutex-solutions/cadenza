package caller

import (
	"net"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
)

func TestStatusIsReadOrRefused(t *testing.T) {
	var p process
	if err := p.read("Umask:\t0027\nNSpid:\t812\t3\nNoNewPrivs:\t1\nSeccomp:\t2\nSeccomp_filters:\t3\n"); err != nil {
		t.Fatal(err)
	}
	if p.umask != 0o27 || p.depth != 2 || p.noNewPrivs != 1 || p.seccomp != 2 || p.filters != 3 {
		t.Errorf("%+v", p)
	}
	if err := new(process).read("Umask:\t0022\nNSpid:\t1\nNoNewPrivs:\t0\nSeccomp:\t0\n"); err != nil {
		t.Errorf("a kernel that doesn't count filters: %v", err)
	}
	for _, text := range []string{"", "Umask:\t0022\n", "Umask:\t0022\nNSpid:\t1\nNoNewPrivs:\t0\n", "Umask:\t0022\nNSpid:\t1\nSeccomp:\t0\n", "NSpid:\t1\nNoNewPrivs:\t0\nSeccomp:\t0\n"} {
		if new(process).read(text) == nil {
			t.Errorf("%q says enough", text)
		}
	}
}

// Each difference by itself is enough: rules of Landlock or seccomp come
// without a namespace, and one kind of namespace without the others.
func TestOnlyACallerThatMayDoAsMuchIsAsFree(t *testing.T) {
	base := process{inTree: true, mounts: "28", users: "0 0", groups: "0 0", network: "7", depth: 1}
	free, marked := base, base
	marked.noNewPrivs, marked.seccomp, marked.filters = 1, 2, 1
	for name, change := range map[string]func(*process){
		"mounts": func(p *process) { p.mounts = "29" }, "users": func(p *process) { p.users = "0 1000" }, "groups": func(p *process) { p.groups = "0 1000" },
		"network": func(p *process) { p.network = "8" }, "processes": func(p *process) { p.depth = 2 },
		"a label": func(p *process) { p.label = "browser (enforce)" }, "another label": func(p *process) { p.label += ":s0" },
		"no new rights": func(p *process) { p.noNewPrivs++ }, "seccomp": func(p *process) { p.seccomp++ }, "one more filter": func(p *process) { p.filters++ },
	} {
		for _, own := range []process{free, marked} {
			p := own
			if !p.asFree(own) {
				t.Error("one like the helper is refused")
			}
			if change(&p); p.asFree(own) {
				t.Errorf("%s: as free as %+v", name, own)
			}
		}
	}
	shut, open := base, base
	shut.label, open.label = "editor (enforce)", "unconfined"
	if !open.asFree(shut) || shut.asFree(open) {
		t.Error("the labels are compared the wrong way round")
	}
	sameMode := marked
	sameMode.noNewPrivs, sameMode.filters = 0, 0
	if !sameMode.asFree(marked) {
		t.Error("a caller with fewer filters and the same mode was refused")
	}
	if free.asFree(marked) || marked.asFree(free) {
		t.Error("different seccomp modes were accepted")
	}
}

func TestARoomTakesTheStricterLimits(t *testing.T) {
	own := process{umask: 0o22}
	for i := range own.limits {
		own.limits[i] = unix.Rlimit{Cur: 50, Max: 100}
	}
	same := own
	if r := same.room(own); r != nil {
		t.Errorf("nothing differs: %+v", r)
	}
	p := own
	p.umask = 0o77
	p.limits[0] = unix.Rlimit{Cur: 10, Max: 20}
	p.limits[1] = unix.Rlimit{Cur: 500, Max: 1000}
	r := p.room(own)
	if r == nil || r.Umask != 0o77 || len(r.Limits) != 2 || r.Limits[0] != (launch.Limit{What: limited[0], Soft: 10, Hard: 20}) || r.Limits[1] != (launch.Limit{What: limited[1], Soft: 100, Hard: 100}) {
		t.Errorf("%+v", r)
	}
}

// The other end of the connection is found, and one that has ended isn't
// taken for the program that has its number now.
func TestRoomLooksAtTheOtherEnd(t *testing.T) {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: "@cadenza-caller-test-" + t.Name(), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.DialUnix("unix", nil, l.Addr().(*net.UnixAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	got, err := l.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer got.Close()
	pid, hold, err := peer(got)
	if err != nil || pid != os.Getpid() {
		t.Fatalf("found %d, %v", pid, err)
	}
	_ = unix.Close(hold)
	if room, ok := (Tree{}).Room(got); !ok || room != nil {
		t.Errorf("this program itself: %+v, %t", room, ok)
	}
	_ = got.Close()
	if _, ok := (Tree{}).Room(got); ok {
		t.Error("nobody at the other end is let through")
	}
}

func TestFilteredHelperNeedsTheAskingTree(t *testing.T) {
	for _, own := range []process{{noNewPrivs: 1}, {seccomp: 2, filters: 1}} {
		if own.asFree(own) {
			t.Error("accepted equal marks without knowing the asking tree")
		}
	}
}

func TestAskingTree(t *testing.T) {
	above := func(pid int) int { return map[int]int{9: 8, 8: 7, 7: 2, 6: 2}[pid] }
	for pid, want := range map[int]bool{9: true, 8: true, 6: false, 2: false, 12: false} {
		if descends(pid, 7, above) != want {
			t.Errorf("wrong tree for %d", pid)
		}
	}
}

// An agent (7) starts sh (8) for ask (9), then a different sh (10) for run
// (11). The agent's own parent also starts an unrelated program (6).
func TestAskingShellCanEnd(t *testing.T) {
	parents := map[int]int{9: 8, 8: 7, 7: 2, 11: 10, 10: 7, 6: 2}
	above := func(pid int) int { return parents[pid] }
	programs := map[int]string{}
	for pid, name := range map[int]string{7: "agent", 8: "sh", 10: "bash"} {
		dir := t.TempDir()
		if err := os.Symlink("/bin/"+name, dir+"/exe"); err != nil {
			t.Fatal(err)
		}
		programs[pid] = dir
	}
	step := func(pid int) (Tree, bool) {
		root := above(pid)
		if root <= 1 {
			return Tree{root: root}, false
		}
		shell, known := shellOf(programs[root])
		if !known {
			return Tree{}, false
		}
		return Tree{root: root}, shell
	}
	tree := askingRoot(9, step)
	delete(parents, 8)
	if tree.root != 7 || askingRoot(11, step).root != 7 || !descends(11, tree.root, above) || descends(6, tree.root, above) {
		t.Errorf("root %d, want the agent", tree.root)
	}
	parents[8] = 1
	if got := askingRoot(9, step).root; got != 8 {
		t.Errorf("root %d, want the last shell before process 1", got)
	}
	parents[9] = 1
	if askingRoot(9, step).root != 0 {
		t.Error("process 1 was taken for an agent")
	}
}
