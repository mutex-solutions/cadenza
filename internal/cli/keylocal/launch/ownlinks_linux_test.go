package launch

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A link into /proc/self leads the one who looks to a file of its own, and the program
// to another: such a script or program is refused, and an argument isn't taken for known.
func TestALinkToWhatEachProcessHasIsRefused(t *testing.T) {
	dir := wholeDir(t)
	from, work, bin := folder(t, dir, "from"), folder(t, dir, "work"), folder(t, dir, "bin")
	node, sh := file(t, bin, "node", "fixture"), file(t, bin, "sh", "fixture")
	for _, in := range []string{from, work} {
		file(t, in, "x", "#!"+sh+"\n")
	}
	t.Chdir(from)
	for name, to := range map[string]string{
		"whole": "/proc/self/cwd/x", "thread": "/proc/thread-self/cwd/x", "folder": "/proc/self/cwd", "twice": "whole", "open": "/dev/fd/0", "own": "x",
		"relative": filepath.Join("../../../../../../../../../../../../../../..", "proc/self/cwd/x"),
	} {
		if err := os.Symlink(to, filepath.Join(work, name)); err != nil {
			t.Fatal(err)
		}
	}
	for name, clear := range map[string]bool{"whole": false, "thread": false, "folder/x": false, "twice": false, "open": false, "relative": false, "own": true, "x": true} {
		for _, plan := range []keywire.Request{
			{Program: node, Argv: []string{"node", "./" + name}},
			{Program: sh, Argv: []string{"sh", "./" + name}},
			{Program: "/usr/bin/env", Argv: []string{"env", "./" + name}},
			{Program: filepath.Join(work, name), Argv: []string{"./" + name}},
		} {
			plan.Folder = work
			files, err := Look(plan)
			files.Close()
			var unsure *UnsureStartError
			if (err == nil) != clear || err != nil && !errors.As(err, &unsure) && !errors.Is(err, errNoProgram) {
				t.Errorf("%q: %v, want it clear: %t", plan.Argv, err, clear)
			}
		}
	}
}

// An argument that says where it is goes through, and isn't compared. One that is a link
// there on a disk of ours doesn't say it, nor does a setting.
func TestAnArgumentSaysThatItIsTheSystems(t *testing.T) {
	dir := wholeDir(t)
	home := folder(t, dir, "home")
	before := owner
	owner = func() (*user.User, error) { return &user.User{HomeDir: home, Username: "dana"}, nil }
	t.Cleanup(func() { owner = before })
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	cmdline := "/proc/" + strconv.Itoa(os.Getppid()) + "/cmdline"
	link(cmdline, "words")
	link("/dev/null", "empty")
	link("/dev/null", ".npmrc")
	look := func(argv ...string) (same bool, err error) {
		files, err := Look(keywire.Request{Program: "/bin/sh", Argv: append([]string{"sh"}, argv...), Folder: dir})
		same = err == nil && files.Same()
		files.Close()
		return same, err
	}
	for _, argv := range [][]string{{"-c", "cat /proc/meminfo " + cmdline}, {"-c", "cat /dev/null /dev/stdin"}, {"-c", "cat ./empty"}} {
		if same, err := look(argv...); !same {
			t.Errorf("%q: %v, the same: %t", argv, err, same)
		}
	}
	var unsure *UnsureStartError
	for _, argv := range [][]string{{"-c", ". ./words"}, {"-c", "cat words"}, {"-c", "true", "sh", "--file=words"}} {
		if _, err := look(argv...); !errors.As(err, &unsure) || unsure.Why != BySystem {
			t.Errorf("%q: %v, want it refused", argv, err)
		}
	}
	link(cmdline, "home/.gitconfig")
	if _, err := look("-c", "true"); !errors.As(err, &unsure) || unsure.Why != BySystem {
		t.Errorf("a setting of the home: %v, want it refused", err)
	}
}

// node 26 follows what is written in a link as the system does, earlier ones tidy it: a
// path that is another file for one of them is refused.
func TestNodeOfEachVersionComesToTheSameFile(t *testing.T) {
	dir := wholeDir(t)
	node := file(t, folder(t, dir, "bin"), "node", "fixture")
	folder(t, dir, "deep", "in")
	folder(t, dir, "far", "in")
	folder(t, dir, "far", "deep")
	file(t, dir, "deep/s", "fixture")
	file(t, dir, "far/deep/s", "another")
	for name, to := range map[string]string{"lnk": "deep/in", "q": "far/in", "s": "q/../deep/s"} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	var unsure *UnsureStartError
	files, err := Look(keywire.Request{Program: node, Argv: []string{"node", "lnk/../s"}, Folder: dir})
	files.Close()
	if !errors.As(err, &unsure) || unsure.Why != OddPath {
		t.Errorf("%v, want it refused", err)
	}
}

// What was looked at may become such a link before the start. An empty file has the
// same in it as one of /proc, which says of itself that it is empty.
func TestAFileThatBecomesSuchALinkIsNotTheSame(t *testing.T) {
	dir := wholeDir(t)
	work, sh := folder(t, dir, "work"), file(t, folder(t, dir, "bin"), "sh", "fixture")
	t.Chdir(work)
	for name, to := range map[string]string{"empty": "/proc/self/cmdline", "script": "/proc/self/cwd/other"} {
		text := ""
		if name == "script" {
			text = "one\n"
		}
		path := file(t, work, name, text)
		file(t, work, "other", text)
		files := looked(t, keywire.Request{Program: sh, Argv: []string{"sh", "./" + name}, Folder: work})
		if !files.Same() {
			t.Fatalf("%s isn't the same right away", name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, path); err != nil {
			t.Fatal(err)
		}
		if files.Same() {
			t.Errorf("%s became a link to %s, unseen", name, to)
		}
	}
}

// A script that is looked at twice, as the program and as a word, keeps what was
// found out by either.
func TestALookAtTheSamePathForgetsNothing(t *testing.T) {
	dir := wholeDir(t)
	node := file(t, folder(t, dir, "bin"), "node", "fixture")
	folder(t, dir, "real", "sub")
	folder(t, dir, "sub")
	for _, name := range []string{"real/sub/env", "sub/env"} {
		file(t, dir, name, "#!"+node+"\n")
	}
	link := func(to, name string) {
		t.Helper()
		_ = os.Remove(filepath.Join(dir, name))
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	link("real", "link")
	link("real/sub", "d")
	program := filepath.Join(dir, "link", "sub", "env")
	files := looked(t, keywire.Request{Program: program, Argv: []string{"env", "sub/env"}, Folder: filepath.Join(dir, "link")})
	tidied := false
	for _, f := range files {
		tidied = tidied || f.Path == program && f.Tidied
	}
	if !tidied || !files.Same() {
		t.Fatalf("the program isn't remembered as node reads it: %t", tidied)
	}
	link(filepath.Join(dir, "d")+"/..", "link")
	if files.Same() {
		t.Error("the folder leads node to another file now, unseen")
	}
}

// A pipe, and what /proc says of another process, have no size: in the place of an
// empty file they aren't the same, and at the look they are no script.
func TestAnEmptyFileDoesNotBecomeOneWithWords(t *testing.T) {
	dir := wholeDir(t)
	sh, other := file(t, folder(t, dir, "bin"), "sh", "fixture"), "/proc/"+strconv.Itoa(os.Getppid())+"/cmdline"
	for name, swap := range map[string]func(path string) error{
		"a pipe":        func(path string) error { return syscall.Mkfifo(path, 0o600) },
		"another's":     func(path string) error { return os.Symlink(other, path) },
		"a folder":      func(path string) error { return os.Mkdir(path, 0o700) },
		"another empty": func(path string) error { return os.WriteFile(path, nil, 0o600) },
	} {
		path := file(t, dir, "s", "")
		plan := keywire.Request{Program: sh, Argv: []string{"sh", "./s"}, Folder: dir}
		files := looked(t, plan)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := swap(path); err != nil {
			t.Fatal(err)
		}
		if files.Same() != (name == "another empty") {
			t.Errorf("an empty script became %s: the same: %t", name, files.Same())
		}
		if name == "another's" {
			again, err := Look(plan)
			again.Close()
			if err == nil {
				t.Error("what another process says of itself is taken for a script")
			}
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

// git's hooks and the settings of the home may become such links, too.
func TestHooksAndSettingsDoNotBecomeSuchLinks(t *testing.T) {
	dir := wholeDir(t)
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	mine, before := *me, owner
	mine.HomeDir = folder(t, dir, "home")
	owner = func() (*user.User, error) { return &mine, nil }
	t.Cleanup(func() { owner = before })
	git, top, sub := file(t, folder(t, dir, "bin"), "git", "fixture"), folder(t, dir, "r"), folder(t, dir, "r", "sub")
	folder(t, dir, "r", ".git", "hooks")
	file(t, top, ".git/HEAD", "ref")
	t.Chdir(sub)
	for _, in := range []string{top, sub} {
		file(t, in, "hook", "one")
	}
	hook, settings := file(t, top, ".git/hooks/pre-push", "one"), filepath.Join(mine.HomeDir, ".gitconfig")
	for path, to := range map[string]string{hook: "/proc/self/cwd/hook", settings: "/proc/self/cwd/no-such"} {
		files := looked(t, keywire.Request{Program: git, Argv: []string{"git", "push"}, Folder: sub})
		if !files.Same() {
			t.Fatal("not the same right away")
		}
		_ = os.Remove(path)
		if err := os.Symlink(to, path); err != nil {
			t.Fatal(err)
		}
		if files.Same() {
			t.Errorf("%s became a link to %s, unseen", path, to)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		file(t, top, ".git/hooks/pre-push", "one")
	}
}

// What Linux says of itself as a file has another text at each look, or a length that
// isn't true: it is no script, no program and no setting, by whatever path.
func TestWhatTheSystemSaysOfItselfIsNoScript(t *testing.T) {
	dir := wholeDir(t)
	sh := file(t, folder(t, dir, "bin"), "sh", "fixture")
	parent := "/proc/" + strconv.Itoa(os.Getppid())
	refused := map[string]bool{parent + "/comm": true, parent + "/cmdline": true, parent + "/cwd/go.mod": true, "/proc/version": true, "/sys/kernel/mm/transparent_hugepage/enabled": true, "/dev/null": true}
	if shm, err := os.MkdirTemp("/dev/shm", "launch-test"); err == nil {
		t.Cleanup(func() { _ = os.RemoveAll(shm) })
		refused[file(t, shm, "own", "one")] = false
	}
	for path, want := range refused {
		link := filepath.Join(dir, "link")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		for _, word := range []string{path, "./link"} {
			files, err := Look(keywire.Request{Program: sh, Argv: []string{"sh", word}, Folder: dir})
			files.Close()
			if (err != nil) != want {
				t.Errorf("sh %s (%s): %v, want it refused: %t", word, path, err, want)
			}
		}
		files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", path}, Folder: dir})
		if !files.Same() {
			t.Errorf("cat %s: an argument that can't be compared stops the command", path)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

// A folder in /dev/shm has nothing of the system's above it: what isn't there is no setting.
func TestAFolderInTheMemoryIsOneLikeOthers(t *testing.T) {
	shm, err := os.MkdirTemp("/dev/shm", "launch-test")
	if err != nil {
		t.Skip("no /dev/shm: ", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shm) })
	file(t, shm, "own", "one")
	for _, argv := range [][]string{{"sh", "./own"}, {"sh", "-c", "git status"}} {
		files, err := Look(keywire.Request{Program: "/bin/sh", Argv: argv, Folder: shm})
		if err != nil || !files.Same() {
			t.Errorf("%q in /dev/shm: %v, want it taken", argv, err)
		}
		files.Close()
	}
}

// /etc/mtab is such a link on many computers. An ordinary program gets it, as it gets
// /proc/self/mounts, while it leads there; an interpreter may run what it is given.
func TestAnOrdinaryProgramGetsALinkToTheSystems(t *testing.T) {
	dir := wholeDir(t)
	mtab := filepath.Join(dir, "mtab")
	if err := os.Symlink("/proc/self/mounts", mtab); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"cat", mtab}, {"cat", "mtab"}, {"env", "cat", "./mtab"}} {
		files := looked(t, keywire.Request{Program: "/bin/" + argv[0], Argv: argv, Folder: dir})
		if !files.Same() {
			t.Errorf("%q: not the same, and nothing has changed", argv)
		}
		if err := os.Remove(mtab); err != nil {
			t.Fatal(err)
		}
		file(t, dir, "mtab", "one")
		if files.Same() {
			t.Errorf("%q: a file of the agent's passes for the system's", argv)
		}
		if err := errors.Join(os.Remove(mtab), os.Symlink("/proc/self/mounts", mtab)); err != nil {
			t.Fatal(err)
		}
	}
	if files, err := Look(keywire.Request{Program: "/bin/sh", Argv: []string{"sh", "-c", ". ./mtab"}, Folder: dir}); err == nil {
		files.Close()
		t.Error("a shell is given it")
	}
}

// The system follows a link before the ".." behind it. So a word that reads like a path
// of the system's may be a file of the agent's, and that one is compared.
func TestAWordWithALinkBeforeItsDotsIsCompared(t *testing.T) {
	dir := wholeDir(t)
	folder(t, dir, "a/b/c")
	folder(t, dir, "a/proc")
	file(t, dir, "a/proc/s", "one")
	up := strings.Repeat("../", strings.Count(dir, "/"))
	deep := strings.Repeat("d/", strings.Count(up, "../"))
	folder(t, dir, "a/"+deep+"end")
	if err := os.Symlink(filepath.Join(dir, "a", deep, "end"), filepath.Join(dir, "l")); err != nil {
		t.Fatal(err)
	}
	word := "./l/../" + up + "proc/s"
	if text, err := os.ReadFile(dir + "/" + word); err != nil || string(text) != "one" {
		t.Fatalf("the path doesn't lead to the file: %q, %v", text, err)
	}
	if clean := filepath.Join(dir, word); clean != "/proc/s" {
		t.Fatalf("it reads like %s", clean)
	}
	files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh", file(t, dir, "own", "one"), word}, Folder: dir})
	if !files.Same() {
		t.Fatal("not the same, and nothing has changed")
	}
	file(t, dir, "a/proc/s", "two")
	if files.Same() {
		t.Error("another text passes as the same")
	}
}

func TestTheTextsThatAnOrdinaryProgramGetsByALink(t *testing.T) {
	dir := wholeDir(t)
	link := filepath.Join(dir, "l")
	for _, name := range strings.Fields("mounts self/mounts self/mountinfo meminfo cpuinfo version uptime loadavg stat filesystems") {
		if err := os.Symlink("/proc/"+name, link); err != nil {
			t.Fatal(err)
		}
		if files := looked(t, keywire.Request{Program: "/bin/cat", Argv: []string{"cat", "l"}, Folder: dir}); !files.Same() {
			t.Errorf("%s: not the same, and nothing has changed", name)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

// A link that only passes through there ends at a file of the agent's, and another
// process says what it likes. No program is given one: it may be awk's -f or make's.
func TestALinkThroughTheSystemsIsRefused(t *testing.T) {
	dir := wholeDir(t)
	file(t, dir, "own", "one")
	link := filepath.Join(dir, "l")
	parent := "/proc/" + strconv.Itoa(os.Getppid())
	for _, to := range []string{
		"/proc/self/cwd/own", "/proc/self/cwd", "/proc/self/exe", "/proc/self/fd/0", "/proc/thread-self/cwd/own", "/proc/self/root" + dir + "/own",
		"/proc/self/environ", "/proc/self/cmdline", "/proc/self/comm", "/proc/self", "/proc/self/status", "/proc/sys", "/proc/sys/kernel/hostname", "/proc/version/",
		"/sys", "/sys/kernel/mm/transparent_hugepage/enabled", "/dev/mem", "/dev/zero",
		"/proc/self/root" + parent + "/cmdline", "/proc/self/.." + "/" + strconv.Itoa(os.Getppid()) + "/cmdline", parent + "/cmdline", parent + "/comm", parent + "/cwd",
	} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
		for _, argv := range [][]string{{"cat", "l"}, {"cat", "-f", "./l"}, {"cat", "--file=l"}, {"env", "cat", "-fl"}} {
			var unsure *UnsureStartError
			files, err := Look(keywire.Request{Program: "/bin/" + argv[0], Argv: argv, Folder: dir})
			files.Close()
			if !errors.As(err, &unsure) || unsure.Why != BySystem {
				t.Errorf("%q, l to %s: %v, want it refused", argv, to, err)
			}
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

// What was noted as the system's doesn't stand for a file that is started, and leads to the
// same text until then.
func TestWhatIsTheSystemsStandsForNothingElse(t *testing.T) {
	dir := wholeDir(t)
	link := filepath.Join(dir, "l")
	if err := os.Symlink("/proc/self/mounts", link); err != nil {
		t.Fatal(err)
	}
	l := looking{folder: dir}
	l.compared(link)
	if len(l.files) != 1 || l.files[0].System == "" {
		t.Fatalf("noted: %+v", l.files)
	}
	if l.add(link, File{Started: true}) {
		t.Error("it is taken for a program that was looked at")
	}
	if err := errors.Join(os.Remove(link), os.Symlink("/proc/meminfo", link)); err != nil {
		t.Fatal(err)
	}
	if l.files.Same() {
		t.Error("a link to another text passes as the same")
	}
}

// The refusal says the true reason: git's hooks can be listed, but one is the system's. A
// link to itself leads nowhere, and not there.
func TestTheReasonIsTheTrueOne(t *testing.T) {
	dir := wholeDir(t)
	file(t, folder(t, dir, ".git"), "config", "")
	hook := filepath.Join(folder(t, dir, ".git/hooks"), "pre-push")
	if err := os.Symlink("/proc/self/environ", hook); err != nil {
		t.Fatal(err)
	}
	var unsure *UnsureStartError
	if _, err := Look(keywire.Request{Program: "/bin/sh", Argv: []string{"sh"}, Folder: dir}); !errors.As(err, &unsure) || unsure.Why != BySystem {
		t.Errorf("a hook: %v, want it said that it is the system's", err)
	}
	if err := errors.Join(os.Remove(hook), os.Symlink("round", filepath.Join(dir, "round"))); err != nil {
		t.Fatal(err)
	}
	if files := looked(t, keywire.Request{Program: "/bin/sh", Argv: []string{"sh", "-c", "cat round"}, Folder: dir}); !files.Same() {
		t.Error("a link to itself: not the same, and nothing has changed")
	}
}

// Mounted elsewhere, its links still lead each process to another file, though that one
// lies on a disk.
func TestALinkOfTheSystemsCountsWhereverItIsMounted(t *testing.T) {
	dir := wholeDir(t)
	mount := folder(t, dir, "mnt/proc")
	if err := os.Symlink(folder(t, dir, "work"), filepath.Join(mount, "cwd")); err != nil {
		t.Fatal(err)
	}
	file(t, dir, "work/s.sh", "one")
	plan := keywire.Request{Program: "/bin/sh", Argv: []string{"sh", mount + "/cwd/s.sh"}, Folder: dir}
	looked(t, plan) // a link on a disk
	isSystem = func(path string) bool { return path == mount }
	t.Cleanup(func() { isSystem = kindOfSystem })
	var unsure *UnsureStartError
	if _, err := Look(plan); !errors.As(err, &unsure) || unsure.Why != BySystem {
		t.Errorf("%v, want it refused", err)
	}
}
