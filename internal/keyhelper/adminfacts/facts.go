package adminfacts

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// job is root's side. Everything it looks at stands here, so that tests can
// put their own in place. root is who counts as root beside 0.
type job struct {
	places    keyhelper.Places
	system    string
	root      uint32
	rootGroup uint32 // of the folders root makes
	program   string // this one
	sudos     []string
	doasFiles []string
	sockets   []string
	runtimes  string // holds a folder for each user who is logged in
	run       runner
	lookup    func(uid string) (*user.User, error)
}

func newJob(system, program string) (job, bool) {
	places, ok := keyhelper.PlacesOn(system)
	return job{places: places, system: system, program: program, sudos: sudoPrograms(), run: run, lookup: user.LookupId,
		runtimes:  "/run/user",
		doasFiles: []string{"/etc/doas.conf", "/etc/doas.d/*.conf", "/usr/local/etc/doas.conf"},
		sockets: []string{"/var/run/docker.sock", "/run/podman/podman.sock", "/run/containerd/containerd.sock", "/run/crio/crio.sock",
			"/run/k3s/containerd/containerd.sock", "/var/lib/lxd/unix.socket", "/var/snap/lxd/common/lxd/unix.socket", "/var/lib/incus/unix.socket"},
	}, ok
}

// person is the user whose programs may ask.
type person struct {
	name   string
	home   string
	uid    uint32
	gids   []uint32
	groups []string
}

// judge looks at everything, now. The strongest finding counts.
func (j job) judge(ctx context.Context) keywire.Admin {
	uid, err := readAllowed(j.places.Allowed, j.root)
	if err != nil {
		return keywire.AdminUnknown
	}
	if uid == 0 {
		return keywire.AdminYes
	}
	who, err := j.person(ctx, uid)
	if err != nil {
		return keywire.AdminUnknown
	}
	return keywire.Strongest(powerful(who), j.sudo(ctx, who), j.doas(who), j.containers(ctx, who), j.helpersFiles(ctx, who))
}

// person asks id for the groups: unlike Go it also knows those that come from
// a directory service.
func (j job) person(ctx context.Context, uid uint32) (person, error) {
	u, err := j.lookup(number(uid))
	if err != nil {
		return person{}, err
	}
	who := person{name: u.Username, home: u.HomeDir, uid: uid}
	if who.name == "" || strings.ContainsFunc(who.name, func(r rune) bool { return r <= ' ' }) {
		return person{}, errors.New("a user name that can't be read back")
	}
	program := "/usr/bin/id"
	if !j.onlyRoots(program) {
		return person{}, errNotRoots
	}
	numbers, err := j.id(ctx, program, "-G", who.name)
	if err != nil {
		return person{}, err
	}
	for _, n := range numbers {
		gid, err := strconv.ParseUint(n, 10, 32)
		if err != nil {
			return person{}, err
		}
		who.gids = append(who.gids, uint32(gid))
	}
	who.groups, err = j.id(ctx, program, "-Gn", who.name)
	return who, err
}

func (j job) id(ctx context.Context, program, what, name string) ([]string, error) {
	s, err := j.run(ctx, program, what, "--", name)
	if err != nil {
		return nil, err
	}
	words := strings.Fields(s.out)
	if s.exit != 0 || s.errs != "" || len(words) == 0 {
		return nil, errors.New("id doesn't know every group")
	}
	return words, nil
}

// powerful is yes for a member of a group that is as good as root.
func powerful(who person) keywire.Admin {
	for _, group := range []string{"docker", "lxd", "incus-admin", "disk"} {
		if slices.Contains(who.groups, group) {
			return keywire.AdminYes
		}
	}
	return keywire.AdminNo
}

// containers is yes for a person who can write the socket of a container
// service that runs as root. Who owns the socket says nothing about that:
// root's may have been given to the person. Where it really lies does.
func (j job) containers(ctx context.Context, who person) keywire.Admin {
	answer := keywire.AdminNo
	for _, socket := range j.sockets {
		at, err := filepath.EvalSymlinks(socket)
		if errors.Is(err, fs.ErrNotExist) || err == nil && j.ownService(who, at) {
			continue
		}
		about, failed := os.Lstat(at)
		if err != nil || failed != nil {
			answer = keywire.Strongest(answer, keywire.AdminUnknown)
			continue
		}
		answer = keywire.Strongest(answer, j.mayWrite(ctx, who, at, about, false))
	}
	return answer
}

// ownService is whether a socket lies where a container service of the
// person's own puts it: in their runtime folder, on a Mac in their home. There
// every such service runs in a virtual machine, as the person.
func (j job) ownService(who person, socket string) bool {
	dir := path.Join(j.runtimes, number(who.uid))
	if j.system == "darwin" {
		dir = who.home
	}
	return dir != "" && strings.HasPrefix(socket, dir+"/")
}

// helpersFiles is yes when the person can change what the helper is made of.
func (j job) helpersFiles(ctx context.Context, who person) keywire.Admin {
	p := j.places
	files := append([]string{j.program, p.Allowed, p.Asked, p.Answered, path.Join(p.State, keyhelper.IdentityFile),
		path.Join(p.State, keyhelper.AdminFile), path.Join(p.State, keyhelper.PairingFile)}, unitFiles(j.system, p)...)
	answer := keywire.AdminNo
	for _, file := range files {
		answer = keywire.Strongest(answer, j.canWrite(ctx, who, file))
	}
	return answer
}

// unitFiles are where the service manager may read how to start the helper.
func unitFiles(system string, p keyhelper.Places) []string {
	if system == "darwin" {
		return []string{"/Library/LaunchDaemons/" + p.Service + ".plist", "/Library/LaunchDaemons/" + p.RecheckUnit + ".plist"}
	}
	var out []string
	for _, dir := range []string{"/etc/systemd/system", "/usr/local/lib/systemd/system", "/usr/lib/systemd/system"} {
		for _, unit := range []string{p.Service, p.SocketUnit, p.RecheckUnit, strings.TrimSuffix(p.RecheckUnit, ".service") + ".path"} {
			out = append(out, path.Join(dir, unit), path.Join(dir, unit+".d", "x.conf"))
		}
	}
	return out
}
