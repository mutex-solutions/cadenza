package adminfacts

import (
	"context"
	"errors"
	"net"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// computer is a small computer in a folder: its root is whoever runs the test,
// and dana may ask for keys.
type computer struct {
	sudoErr error
	t       *testing.T
	dir     string
	job     job
	sudo    said
	answers atomic.Pointer[said] // of sudo, while the job runs beside the test
	groups  string
	idErr   string
	acl     string
}

func newComputer(t *testing.T) *computer {
	t.Helper()
	// Short, for the name of a socket, and without a link: /var is one on a Mac.
	dir, err := os.MkdirTemp("", "kh")
	must(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	dir, err = filepath.EvalSymlinks(dir)
	must(t, err)
	c := &computer{t: t, dir: dir, groups: "dana trusted", sudo: said{out: withAll}}
	me, group := uint32(os.Geteuid()), uint32(os.Getegid()) //nolint:gosec // never negative on these systems
	c.job = job{system: runtime.GOOS, root: me, rootGroup: group, program: path.Join(dir, "bin/helper"), sudos: []string{path.Join(dir, "none"), path.Join(dir, "bin/sudo")},
		doasFiles: []string{path.Join(dir, "etc/doas.conf"), path.Join(dir, "etc/doas.d/*.conf")}, sockets: []string{path.Join(dir, "run/docker.sock")},
		run: c.run, lookup: func(uid string) (*user.User, error) {
			if uid != "4242" {
				return nil, errors.New("nobody")
			}
			return &user.User{Uid: uid, Username: "dana", HomeDir: path.Join(dir, "home/dana")}, nil
		},
		places: keyhelper.Places{State: path.Join(dir, "state"), Allowed: path.Join(dir, "etc/allowed"), Socket: path.Join(dir, "run/kh/control.sock"),
			Asked: path.Join(dir, "run/kh/recheck.d"), Answered: path.Join(dir, "run/kh/checked.d"), Service: "x.service", SocketUnit: "x.socket", RecheckUnit: "x-recheck.service"}}
	for _, d := range []string{"", "bin", "etc", "etc/doas.d", "run", "state"} {
		must(t, os.MkdirAll(path.Join(dir, d), 0o700))
		must(t, os.Chmod(path.Join(dir, d), 0o755)) //nolint:gosec // as on a real computer
	}
	if me == 0 {
		must(t, os.Chown(path.Join(dir, "state"), 4243, 4243))
	}
	c.write("etc/allowed", "4242\n")
	c.write("state/identity.key", "x")
	c.write("bin/helper", "x")
	c.write("bin/sudo", "x")
	must(t, os.Chmod(path.Join(dir, "bin/sudo"), 0o755|os.ModeSetuid))
	return c
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (c *computer) write(file, body string) {
	c.t.Helper()
	must(c.t, os.WriteFile(path.Join(c.dir, file), []byte(body), 0o600))
	must(c.t, os.Chmod(path.Join(c.dir, file), 0o644)) //nolint:gosec // as on a real computer
}

func (c *computer) run(ctx context.Context, program string, args ...string) (said, error) {
	switch call := program + " " + strings.Join(args, " "); call {
	case "/usr/bin/id -G -- dana":
		return said{out: "4242 4300\n", errs: c.idErr}, ctx.Err()
	case "/usr/bin/id -Gn -- dana":
		return said{out: c.groups + "\n", errs: c.idErr}, ctx.Err()
	case path.Join(c.dir, "bin/sudo") + " -n -l -U dana":
		if s := c.answers.Load(); s != nil {
			return *s, ctx.Err()
		}
		return c.sudo, errors.Join(c.sudoErr, ctx.Err())
	default:
		if program == "/bin/ls" && len(args) == 2 && args[0] == "-lde" {
			return said{out: "drwxr-xr-x  2 root  wheel  64 Jan  1 00:00 " + args[1] + "\n" + c.acl}, nil
		}
		c.t.Errorf("it ran %s", call)
		return said{}, errors.New("unknown")
	}
}

func (c *computer) judge() keywire.Admin { return c.job.judge(context.Background()) }

// Every way to be an administrator without a password warns, and a computer
// without one doesn't.
func TestJudge(t *testing.T) {
	socket := func(mode os.FileMode) func(*testing.T, *computer) {
		return func(t *testing.T, c *computer) {
			at := path.Join(c.dir, "run/docker.sock")
			l, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", at)
			must(t, err)
			t.Cleanup(func() { l.Close() })
			must(t, os.Chmod(at, mode))
		}
	}
	chmod := func(file string, mode os.FileMode) func(*testing.T, *computer) {
		return func(t *testing.T, c *computer) { must(t, os.Chmod(path.Join(c.dir, file), mode)) }
	}
	for name, c := range map[string]struct {
		change func(*testing.T, *computer)
		want   keywire.Admin
	}{
		"nothing":               {func(*testing.T, *computer) {}, no},
		"no sudo at all":        {func(_ *testing.T, c *computer) { c.job.sudos = c.job.sudos[:1]; c.sudo = said{} }, no},
		"user 0":                {func(_ *testing.T, c *computer) { c.write("etc/allowed", "0\n") }, yes},
		"nobody allowed":        {func(t *testing.T, c *computer) { must(t, os.Remove(c.job.places.Allowed)) }, unknown},
		"allowed user is gone":  {func(_ *testing.T, c *computer) { c.write("etc/allowed", "4249\n") }, unknown},
		"sudo without password": {func(_ *testing.T, c *computer) { c.sudo.out = "x NOPASSWD: ALL" }, yes},
		"sudo doesn't answer":   {func(_ *testing.T, c *computer) { c.sudoErr = errors.New("killed") }, unknown},
		"an odd user name": {func(_ *testing.T, c *computer) {
			c.job.lookup = func(string) (*user.User, error) { return &user.User{Username: "da\nna"}, nil }
			c.job.run = func(context.Context, string, ...string) (said, error) { return said{out: "4242"}, nil }
			c.job.sudos = nil
		}, unknown},
		"a sudo others write":   {chmod("bin/sudo", 0o777|os.ModeSetuid), unknown},
		"a sudo that isn't one": {func(t *testing.T, c *computer) { chmod("bin/sudo", 0o755)(t, c); c.sudo.out = "x NOPASSWD" }, no},
		"doas":                  {func(_ *testing.T, c *computer) { c.write("etc/doas.conf", "permit nopass dana") }, yes},
		"doas, another file":    {func(_ *testing.T, c *computer) { c.write("etc/doas.d/a.conf", "permit nopass dana") }, yes},
		"doas, a folder":        {func(t *testing.T, c *computer) { must(t, os.Mkdir(path.Join(c.dir, "etc/doas.conf"), 0o700)) }, unknown},
		"doas, endless":         {func(_ *testing.T, c *computer) { c.write("etc/doas.conf", strings.Repeat("#\n", maxSaid)) }, unknown},
		"doas, a pipe":          {func(t *testing.T, c *computer) { must(t, syscall.Mkfifo(path.Join(c.dir, "etc/doas.conf"), 0o600)) }, unknown},
		"docker":                {func(_ *testing.T, c *computer) { c.groups = "dana docker" }, yes},
		"lxd":                   {func(_ *testing.T, c *computer) { c.groups = "dana lxd" }, yes},
		"incus":                 {func(_ *testing.T, c *computer) { c.groups = "dana incus-admin" }, yes},
		"disk":                  {func(_ *testing.T, c *computer) { c.groups = "dana disk" }, yes},
		"id complains":          {func(_ *testing.T, c *computer) { c.idErr = "cannot find name for group" }, unknown},
		"id says nothing":       {func(_ *testing.T, c *computer) { c.groups = "" }, unknown},
		"an open socket":        {socket(0o666), yes},
		"a closed socket":       {socket(0o600), no},
		"can write the program": {chmod("bin/helper", 0o777), yes},
		"can write its folder":  {chmod("bin", 0o777), yes},
		"can write the state":   {chmod("state", 0o777), yes},
		"can write the key":     {chmod("state/identity.key", 0o666), yes},
		"can write who may ask": {chmod("etc", 0o777), yes},
		"can make the folders":  {chmod("run", 0o777), yes},
	} {
		t.Run(name, func(t *testing.T) {
			at := newComputer(t)
			c.change(t, at)
			if got := at.judge(); got != c.want {
				t.Errorf("%s, want %s", got, c.want)
			}
		})
	}
}

// A container service of the person's own is no way to become root. Its socket
// lies in their own folder, and the system's place may lead there.
func TestRootlessSocket(t *testing.T) {
	c := newComputer(t)
	me := c.job.root
	c.job.root = 4244 // the socket belongs to me, and I am not root now
	c.job.runtimes = path.Join(c.dir, "run/user")
	who := dana
	who.uid, who.home = me, path.Join(c.dir, "home/dana")
	link := path.Join(c.dir, "run/docker.sock")
	for _, w := range []struct {
		system, dir string
		want        keywire.Admin
	}{
		{"linux", "run/user/" + number(me), no},
		{"linux", "run/user/" + number(me) + "0", yes}, // another user's
		{"linux", "home/dana", yes},                    // root's service may have been told to listen there
		{"darwin", "home/dana", no},
		{"darwin", "home/dana2", yes},
		{"darwin", "run/user/" + number(me), yes},
	} {
		at := path.Join(c.dir, w.dir, "docker.sock")
		must(t, os.MkdirAll(path.Dir(at), 0o700))
		must(t, os.WriteFile(at, nil, 0o600)) // a socket's name may not be this long
		must(t, os.RemoveAll(link))
		must(t, os.Symlink(at, link))
		c.job.system = w.system
		if got := c.job.containers(context.Background(), who); got != w.want {
			t.Errorf("%s, in %s: %s, want %s", w.system, w.dir, got, w.want)
		}
	}
	c.job.system, who.home = "darwin", ""
	if c.job.ownService(who, "/run/docker.sock") {
		t.Error("everything lies in the home of somebody without one")
	}
	must(t, os.Remove(link))
	must(t, os.Symlink(link, link))
	if got := c.job.containers(context.Background(), who); got != unknown {
		t.Errorf("a loop: %s", got)
	}
}

func TestMayWrite(t *testing.T) {
	c := newComputer(t)
	file := path.Join(c.dir, "f")
	c.write("f", "x")
	about, err := os.Lstat(file)
	must(t, err)
	uid, gid, _ := owner(about)
	member, owns := dana, dana
	member.gids, owns.uid = append([]uint32{gid}, dana.gids...), uid
	for name, w := range map[string]struct {
		who    person
		mode   os.FileMode
		inside bool
		want   keywire.Admin
	}{
		"others read":          {dana, 0o644, false, no},
		"owner":                {owns, 0o400, false, yes}, // and could change the mode
		"group":                {member, 0o664, false, yes},
		"another group":        {dana, 0o664, false, no},
		"others write":         {dana, 0o646, false, yes},
		"sticky, new files":    {dana, 0o777 | os.ModeSticky, false, yes},
		"sticky, what's there": {dana, 0o777 | os.ModeSticky, true, no},
		"sticky, own":          {owns, 0o777 | os.ModeSticky, true, yes},
	} {
		must(t, os.Chmod(file, w.mode))
		about, err := os.Lstat(file)
		must(t, err)
		if got := c.job.mayWrite(context.Background(), w.who, file, about, w.inside); got != w.want {
			t.Errorf("%s: %s, want %s", name, got, w.want)
		}
	}
	// macOS shows an access list with ls.
	c.job.system = "darwin"
	must(t, os.Chmod(file, 0o600))
	about, err = os.Lstat(file)
	must(t, err)
	if got := c.job.mayWrite(context.Background(), dana, file, about, false); got != no {
		t.Errorf("no access list: %s", got)
	}
	c.acl = " 0: user:dana allow write\n"
	if got := c.job.mayWrite(context.Background(), dana, file, about, false); got != unknown {
		t.Errorf("an access list: %s", got)
	}
	// As every Mac has it on /Library.
	c.acl = " 0: group:everyone deny delete\n"
	if got := c.job.mayWrite(context.Background(), dana, file, about, false); got != no {
		t.Errorf("a list that only denies: %s", got)
	}
}

// Apple's ls writes " number: who[ inherited] allow|deny rights". Only a list
// that was read whole and only denies gives nobody a right.
func TestMayAllow(t *testing.T) {
	const plain, marked = "drwxr-xr-x  68 root  wheel  2176 Jan  1 00:00 /Library\n", "drwxr-xr-x+ 68 root  wheel  2176 Jan  1 00:00 /Library\n"
	const deny = " 0: group:everyone deny delete\n"
	for name, c := range map[string]struct {
		out  string
		want bool
	}{
		"no list":                {plain, false},
		"other attributes":       {strings.Replace(marked, "+", "@", 1), false},
		"every Mac's /Library":   {marked + deny, false},
		"several rights":         {marked + " 0: user:dana deny write,delete,file_inherit,directory_inherit\n", false},
		"inherited":              {marked + " 0: group:everyone inherited deny delete\n", false},
		"two that deny":          {marked + deny + " 1: user:dana deny write\n", false},
		"allows":                 {marked + " 0: user:dana allow write\n", true},
		"allows after a denial":  {marked + deny + " 1: user:dana allow write\n", true},
		"allows before a denial": {marked + " 0: user:dana inherited allow write\n 1: group:everyone deny delete\n", true},
		"another kind":           {marked + " 0: user:dana unknown write\n", true},
		"a name that says deny":  {marked + " 0: group:we deny write allow write\n", true},
		"a name of two words":    {marked + " 0: group:Domain Users deny write\n", true},
		"no rights":              {marked + " 0: group:everyone deny \n", true},
		"the first left out":     {marked + " 1: group:everyone deny delete\n", true},
		"one left out between":   {marked + deny + " 2: user:dana deny write\n", true},
		"all left out":           {marked, true},
		"broken off":             {marked + " 0: group:everyone deny delete", true},
		"something else":         {marked + "ls: what\n", true},
		"an empty line":          {marked + deny + "\n", true},
		"nothing":                {"", true},
	} {
		if got := mayAllow(c.out); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// A link on the way counts, and so does the folder it leads through.
func TestWalkFollowsLinks(t *testing.T) {
	c := newComputer(t)
	must(t, os.MkdirAll(path.Join(c.dir, "open/real"), 0o700))
	must(t, os.Symlink("../open/real", path.Join(c.dir, "bin/relative")))
	must(t, os.Symlink(path.Join(c.dir, "open/real"), path.Join(c.dir, "bin/absolute")))
	for _, link := range []string{"relative", "absolute"} {
		file := path.Join(c.dir, "bin", link, "f")
		must(t, os.Chmod(path.Join(c.dir, "open"), 0o755)) //nolint:gosec // as on a real computer
		if got := c.job.canWrite(context.Background(), dana, file); got != no {
			t.Errorf("%s: %s", link, got)
		}
		must(t, os.Chmod(path.Join(c.dir, "open"), 0o777)) //nolint:gosec // what is looked for
		if got := c.job.canWrite(context.Background(), dana, file); got != yes {
			t.Errorf("%s through an open folder: %s", link, got)
		}
		if c.job.onlyRoots(path.Join(c.dir, "bin", link)) {
			t.Errorf("%s: a program there would be run as root", link)
		}
	}
	loop := path.Join(c.dir, "bin/loop")
	must(t, os.Symlink(loop, loop))
	if got := c.job.canWrite(context.Background(), dana, loop); got != unknown {
		t.Errorf("a loop: %s", got)
	}
	if other := c.job; other.root != 0 {
		other.root++
		if other.onlyRoots(path.Join(c.dir, "bin/sudo")) {
			t.Error("somebody else's program would be run as root")
		}
	}
	if !c.job.onlyRoots("/usr/bin/id") {
		t.Error("the system's own id isn't trusted")
	}
}

func TestRun(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	t.Setenv("SECRET", "x")
	s, err := run(ctx, "/bin/sh", "-c", `echo "out$SECRET$LC_ALL"; echo bad >&2; exit 3`)
	if err != nil || s != (said{"outC\n", "bad\n", 3}) {
		t.Errorf("%+v, %v", s, err)
	}
	if _, err := run(ctx, "/bin/sh", "-c", "head -c 70000 /dev/zero 2>/dev/null; exit 3"); err == nil {
		t.Error("an answer without end")
	}
	if _, err := run(ctx, "/bin/sh", "-c", "kill -9 $$"); err == nil {
		t.Error("a program that was killed has answered")
	}
	stop()
	if _, err := run(ctx, "/bin/sh", "-c", "exit 0"); err == nil {
		t.Error("it ran after its time")
	}
}

func TestUnitFiles(t *testing.T) {
	for _, system := range []string{"linux", "darwin"} {
		j, ok := newJob(system, "/x")
		if !ok || len(j.sudos) == 0 || len(j.doasFiles) == 0 || len(j.sockets) == 0 || j.runtimes != "/run/user" {
			t.Fatalf("%s: %+v", system, j)
		}
		all := strings.Join(unitFiles(system, j.places), "\n")
		for _, unit := range []string{j.places.Service, j.places.SocketUnit, j.places.RecheckUnit} {
			if !strings.Contains(all, unit) {
				t.Errorf("%s: nobody looks at %s", system, unit)
			}
		}
	}
	if _, ok := newJob("windows", "/x"); ok {
		t.Error("windows")
	}
}
