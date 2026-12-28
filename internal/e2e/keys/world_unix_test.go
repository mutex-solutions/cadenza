//go:build unix

package keys

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
)

const (
	// theKey is looked for everywhere at the end of every test. It opens nothing.
	theKey   = "npm_MADEUP0marker0of0a0key0that0opens0nothing"
	password = "correct horse battery"
	patience = 40 * time.Second // for anything that is to happen; far more than it takes
)

// always goes on while a test cleans up.
var always = context.Background()

// tools are the built programs. Every test shares them.
type tools struct {
	dir                            string
	server, cli, helper            string
	node, bundle, device, npm, web string
}

var built = struct {
	sync.Once
	tools
	skip string
	err  error
}{}

func TestMain(m *testing.M) {
	if probe := os.Getenv(probeVar); probe != "" {
		os.Exit(runProbe(probe))
	}
	code := m.Run()
	if built.dir != "" {
		_ = os.RemoveAll(built.dir)
	}
	os.Exit(code)
}

// programs builds everything once.
func programs(t *testing.T) tools {
	t.Helper()
	built.Do(build)
	if built.skip != "" {
		if os.Getenv("CADENZA_E2E_KEYS") == "1" {
			t.Fatal(built.skip)
		}
		t.Skip(built.skip)
	}
	if built.err != nil {
		t.Fatal(built.err)
	}
	return built.tools
}

func build() {
	root, err := filepath.Abs("../../..")
	if err != nil {
		built.err = err
		return
	}
	b := &built.tools
	b.web = filepath.Join(root, "client", "apps", "web")
	if _, err := os.Stat(filepath.Join(b.web, "node_modules", "vite")); err != nil {
		built.skip = "the client's packages are not installed: run pnpm install in client/"
		return
	}
	for name, path := range map[string]*string{"node": &b.node, "npm": &b.npm} {
		if *path, err = exec.LookPath(name); err != nil {
			built.skip = name + " is not on this computer"
			return
		}
	}
	if b.dir, err = os.MkdirTemp("", "e2e-keys-*"); err != nil {
		built.err = err
		return
	}
	b.server, b.cli, b.helper = filepath.Join(b.dir, "cadenza-server"), filepath.Join(b.dir, "cadenza"), filepath.Join(b.dir, "cadenza-keyhelper")
	b.bundle, b.device = filepath.Join(b.dir, "device.js"), filepath.Join(root, "internal/e2e/keys/testdata/device.mjs")
	var all sync.WaitGroup
	errs := make([]error, 4)
	run := func(i int, dir, name string, args ...string) {
		all.Go(func() {
			cmd := exec.Command(name, args...) //nolint:noctx // a build ends by itself
			cmd.Dir = dir
			if said, err := cmd.CombinedOutput(); err != nil {
				errs[i] = fmt.Errorf("%s %q: %w\n%s", name, args, err, said)
			}
		})
	}
	goBuild := func(i int, tags, out, pkg string) {
		args := []string{"build", "-tags", tags, "-o", out}
		if raced {
			args = append(args, "-race")
		}
		run(i, root, "go", append(args, pkg)...)
	}
	goBuild(0, "nodynamic,nopgxregisterdefaulttypes", b.server, "./cmd/cadenza-server")
	goBuild(1, "nodynamic,keyhelpertrial", b.cli, "./cmd/cadenza")
	goBuild(2, "keyhelpertrial", b.helper, "./cmd/cadenza-keyhelper")
	run(3, b.web, b.node, filepath.Join(filepath.Dir(b.device), "bundle.mjs"), b.dir)
	all.Wait()
	built.err = errors.Join(errs...)
}

// proc is a running program. What it says lies in a file.
type proc struct {
	cmd  *exec.Cmd
	said string // the file
	done chan struct{}
}

func (w *world) start(cmd *exec.Cmd, name string) *proc {
	w.Helper()
	f := w.said(name)
	defer f.Close()
	if cmd.Stdout == nil {
		cmd.Stdout = f
	}
	cmd.Stderr = f
	if err := cmd.Start(); err != nil {
		w.Fatal(err)
	}
	p := &proc{cmd: cmd, said: f.Name(), done: make(chan struct{})}
	go func() {
		defer close(p.done)
		_ = cmd.Wait() // the exit code says how it ended
	}()
	w.Cleanup(p.kill)
	return p
}

// kill ends it at once, as a crash or a power cut does.
func (p *proc) kill() {
	_ = p.cmd.Process.Kill()
	<-p.done
}

// over waits for the end and gives the exit code.
func (p *proc) over(t *testing.T) int {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(patience):
		t.Fatalf("%s doesn't end; it said %s", p.cmd.Args[0], p.text())
	}
	return p.cmd.ProcessState.ExitCode()
}

func (p *proc) text() string {
	b, _ := os.ReadFile(p.said) //nolint:gosec // the test's own folder
	return string(b)
}

// world is one Cadenza with everything around it. All of it writes only below dir.
type world struct {
	*testing.T
	tools
	dir      string
	postgres string // the admin's address; empty on SQLite
	database string
	ca       *authority
	front    *front
	server   *proc
	registry *registry
	owner    string // the owner's first sign-in

	mu    sync.Mutex
	files int
	db    *sql.DB // the test's own connection
}

// onDatabases runs the test once for each database.
func onDatabases(t *testing.T, test func(t *testing.T, w *world)) {
	t.Helper()
	t.Parallel()
	programs(t)
	t.Run("sqlite", func(t *testing.T) {
		t.Parallel()
		test(t, newWorld(t, ""))
	})
	if admin := os.Getenv("CADENZA_TEST_POSTGRES"); admin != "" {
		t.Run("postgres", func(t *testing.T) {
			t.Parallel()
			test(t, newWorld(t, admin))
		})
	}
}

// onSQLite is for what the server's database has no part in.
func onSQLite(t *testing.T) *world {
	t.Helper()
	t.Parallel()
	programs(t)
	return newWorld(t, "")
}

// atOnce limits the worlds: each is several programs.
var atOnce = make(chan struct{}, max(4, runtime.GOMAXPROCS(0)))

func newWorld(t *testing.T, postgres string) *world {
	t.Helper()
	atOnce <- struct{}{}
	t.Cleanup(func() { <-atOnce })
	dir, err := os.MkdirTemp("", "kw-*") // a socket's path has to be short
	if err != nil {
		t.Fatal(err)
	}
	w := &world{T: t, tools: built.tools, dir: dir, postgres: postgres, ca: newAuthority(t)}
	t.Cleanup(func() {
		w.forgetDatabase()
		_ = os.RemoveAll(dir)
	})
	w.write("authority.pem", string(w.ca.pem))
	if err := os.Mkdir(w.at("said"), 0o700); err != nil {
		t.Fatal(err)
	}
	w.database = w.newDatabase("data")
	w.front = newFront(w)
	w.registry = newRegistry(w)
	w.serve("on")
	var login spec.LoginOutput
	w.must(http.MethodPost, "/api/v1/auth/setup", "", spec.SetupInput{Password: password, SetupToken: w.setupToken()}, &login)
	w.owner = login.Token
	t.Cleanup(w.lookForTheKey)
	return w
}

func (w *world) at(name ...string) string {
	return filepath.Join(append([]string{w.dir}, name...)...)
}

func (w *world) write(name, text string) {
	w.Helper()
	if err := os.WriteFile(w.at(name), []byte(text), 0o600); err != nil { //nolint:gosec // the test's own folder
		w.Fatal(err)
	}
}

// said is a new file for what a program says.
func (w *world) said(name string) *os.File {
	w.Helper()
	w.mu.Lock()
	w.files++
	n := w.files
	w.mu.Unlock()
	f, err := os.Create(w.at("said", fmt.Sprintf("%02d-%s", n, name))) //nolint:gosec // the test's own folder
	if err != nil {
		w.Fatal(err)
	}
	return f
}

// newDatabase is an empty database with today's tables; name is its folder on SQLite.
func (w *world) newDatabase(name string) string {
	w.Helper()
	if w.postgres != "" {
		return storetest.PostgresDB(w, w.postgres, "").String()
	}
	migrated.File(w, w.at(name, "cadenza.db"))
	return "sqlite:" + w.at(name, "cadenza.db")
}

// serverEnv are the settings of the server and of its console commands.
func (w *world) serverEnv(keys, addr string) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + w.dir, "TMPDIR=" + w.dir,
		"CADENZA_DATA_DIR=" + w.at("data"), "CADENZA_DATABASE=" + w.database, "CADENZA_ADDR=" + addr, "CADENZA_PUBLIC_URL=" + w.front.URL,
		"CADENZA_DISCOVERY=off", "CADENZA_UPDATE_CHECK=off", "CADENZA_PUSH_RELAY=http://127.0.0.1:1", "CADENZA_LOG_LEVEL=debug",
		"CADENZA_AGENT_KEYS=" + keys}
}

// serve starts the server on what is stored. Whoever calls meanwhile hears
// that it isn't there.
func (w *world) serve(keys string) {
	w.Helper()
	for try := range 3 {
		addr := freePort(w)
		cmd := exec.Command(w.tools.server) //nolint:noctx,gosec // the cleanup ends it
		cmd.Env, cmd.Dir = w.serverEnv(keys, addr), w.dir
		w.server = w.start(cmd, "server")
		if w.answers(addr) {
			w.front.to(addr)
			return
		}
		if try == 2 { // else somebody else took the port meanwhile
			w.Fatalf("the server doesn't start: %s", w.server.text())
		}
	}
}

// givenPorts are never given again in this run: between freePort and the start
// of its server, the server of another test could take the port and answer.
var givenPorts sync.Map

func freePort(w *world) string {
	w.Helper()
	for {
		l, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // closed at once
		if err != nil {
			w.Fatal(err)
		}
		addr := l.Addr().String()
		l.Close()
		if _, given := givenPorts.LoadOrStore(addr, true); !given {
			return addr
		}
	}
}

func (w *world) answers(addr string) bool {
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		select {
		case <-w.server.done:
			return false
		default:
		}
		if res, err := http.Get("http://" + addr + "/healthz"); err == nil { //nolint:noctx // it is there or not
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return true
			}
		}
	}
	return false
}

// restart kills the server and starts it on the same data.
func (w *world) restart(keys string) {
	w.Helper()
	w.front.to("")
	w.server.kill()
	w.serve(keys)
}

var tokenLine = regexp.MustCompile(`setup=([A-Za-z0-9_-]+)|[Ss]etup token:? +([A-Za-z0-9_-]+)`)

func (w *world) setupToken() string {
	if m := tokenLine.FindStringSubmatch(w.server.text()); m != nil {
		return m[1] + m[2]
	}
	return ""
}

// console runs one of the server's own commands.
func (w *world) console(args ...string) string {
	w.Helper()
	cmd := exec.Command(w.tools.server, args...) //nolint:noctx,gosec // it ends by itself
	cmd.Env, cmd.Dir = w.serverEnv("on", "127.0.0.1:0"), w.dir
	p := w.start(cmd, "console")
	if code := p.over(w.T); code != 0 {
		w.Fatalf("cadenza-server %q: exit %d, %s", args, code, p.text())
	}
	return p.text()
}

// call makes a call to the server as somebody, through the front.
func (w *world) call(method, path, token string, in any) (int, []byte) {
	w.Helper()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			w.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(w.Context(), method, w.front.URL+path, body) //nolint:gosec // the test's own server
	if err != nil {
		w.Fatal(err)
	}
	q.Header.Set("Content-Type", "application/json")
	if token != "" {
		q.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := w.front.Client().Do(q) //nolint:gosec // the test's own server
	if err != nil {
		w.Fatal(err)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		w.Fatal(err)
	}
	return res.StatusCode, answer
}

func (w *world) must(method, path, token string, in, out any) {
	w.Helper()
	code, body := w.call(method, path, token, in)
	if code >= 300 {
		w.Fatalf("%s %s: %d %s", method, path, code, body)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			w.Fatalf("%s %s: %v: %s", method, path, err, body)
		}
	}
}

// signIn is another device of the owner.
func (w *world) signIn() string {
	w.Helper()
	var login spec.LoginOutput
	w.must(http.MethodPost, "/api/v1/auth/login", "", spec.LoginInput{Password: password}, &login)
	return login.Token
}

// row is a request as the server has it for its owner.
func (w *world) row(id string) (r spec.KeyRequestRow) {
	w.Helper()
	w.must(http.MethodGet, "/api/v1/key-requests/"+id, w.owner, nil, &r)
	return r
}

// state is how the request is stored, also while no server runs.
func (w *world) state(id string) (state string) {
	w.Helper()
	if err := w.sql().QueryRowContext(always, `SELECT state FROM key_requests WHERE id = '`+id+`'`).Scan(&state); err != nil { //nolint:gosec // G202: the test's own id
		w.Fatal(err)
	}
	return state
}

func (w *world) closed(id, result string) spec.KeyRequestRow {
	w.Helper()
	var r spec.KeyRequestRow
	w.eventually("the request is over", func() bool {
		r = w.row(id)
		return r.State == "closed"
	})
	if r.Result != result {
		w.Errorf("the request ended as %q, want %q", r.Result, result)
	}
	return r
}

// sql is the test's own connection to the server's database.
func (w *world) sql() *sql.DB {
	w.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.db != nil {
		return w.db
	}
	driver, dsn := "pgx", w.database
	if w.postgres == "" {
		driver, dsn = "sqlite", "file:"+strings.TrimPrefix(w.database, "sqlite:")+"?_pragma=busy_timeout(10000)"
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		w.Fatal(err)
	}
	db.SetMaxOpenConns(2)
	w.db = db
	return db
}

// forgetDatabase drops the connection, which may be to a file that was replaced.
func (w *world) forgetDatabase() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.db != nil {
		_ = w.db.Close()
		w.db = nil
	}
}

func (w *world) count(from string) (n int) {
	w.Helper()
	if err := w.sql().QueryRowContext(always, `SELECT COUNT(*) FROM `+from).Scan(&n); err != nil {
		w.Fatal(err)
	}
	return n
}

func (w *world) exec(statement string) {
	w.Helper()
	if _, err := w.sql().ExecContext(always, statement); err != nil {
		w.Fatal(err)
	}
}

// nothingOpen: no request is open, and no sealed key is stored.
func (w *world) nothingOpen() {
	w.Helper()
	w.eventually("nothing is open", func() bool { return w.count(`key_requests WHERE state <> 'closed'`) == 0 })
	if n := w.count(`key_requests WHERE sealed IS NOT NULL`); n != 0 {
		w.Errorf("%d sealed keys are stored after all is over", n)
	}
}

// eventually waits for something another program does.
func (w *world) eventually(what string, is func() bool) {
	w.Helper()
	for end := time.Now().Add(patience); !is(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			w.Fatalf("it never happened: %s", what)
		}
	}
}

// computer is one with an agent and a key helper.
type computer struct {
	*world
	name, dir string
	socket    *net.UnixListener
	helper    *proc
	machine   string
}

// newComputer signs a computer in to the server and starts its helper.
func (w *world) newComputer(name string) *computer {
	w.Helper()
	c := &computer{world: w, name: name, dir: w.at(name)}
	for _, d := range []string{c.dir, c.in("state"), c.in("home"), c.in("work")} {
		if err := os.Mkdir(d, 0o755); err != nil { //nolint:gosec // G301: anybody may read the pairing in it
			w.Fatal(err)
		}
	}
	for file, text := range map[string]string{"authority.pem": string(w.ca.pem), "allowed": fmt.Sprintf("dana %d", os.Getuid()),
		"self": "65534", "admin": "no", "service": w.registry.at} {
		w.write(filepath.Join(name, file), text)
	}
	var err error
	if c.socket, err = net.ListenUnix("unix", &net.UnixAddr{Name: c.in("control.sock"), Net: "unix"}); err != nil {
		w.Fatal(err)
	}
	w.Cleanup(func() { c.socket.Close() })
	c.startHelper()
	c.login()
	return c
}

func (c *computer) in(name string) string { return filepath.Join(c.dir, name) }

// startHelper is what the service manager does; before is a line for the shell.
func (c *computer) startHelper(before ...string) {
	c.Helper()
	f, err := c.socket.File()
	if err != nil {
		c.Fatal(err)
	}
	defer f.Close()
	cmd := exec.Command("/bin/sh", "-c", strings.Join(append(before, `exec "$0" serve`), "\n"), c.tools.helper) //nolint:noctx,gosec // the cleanup ends it
	cmd.Dir, cmd.Env, cmd.ExtraFiles = c.dir, c.helperEnv(), []*os.File{f}
	c.helper = c.start(cmd, c.name+"-helper")
}

func (c *computer) helperEnv() []string {
	return []string{"CADENZA_KEYHELPER_TRIAL=" + c.dir, "TMPDIR=" + c.dir, "GODEBUG=x509usefallbackroots=1"}
}

// words are what the person reads on the computer.
func (c *computer) words() []string {
	c.Helper()
	cmd := exec.CommandContext(c.Context(), c.tools.helper, "words") //nolint:gosec // the test's own program
	cmd.Env = c.helperEnv()
	said, err := cmd.CombinedOutput()
	_, words, ok := strings.Cut(string(said), "Words:")
	if err != nil || !ok {
		c.Fatalf("the words: %v, %s", err, said)
	}
	return strings.Fields(words)
}

// command is `cadenza` as an agent runs it, in a shell that has more in its
// environment than is good.
func (c *computer) command(args ...string) *exec.Cmd {
	cmd := exec.Command(c.cli, args...) //nolint:noctx,gosec // the cleanup ends it
	cmd.Dir = c.in("work")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + c.in("home"), "TMPDIR=" + c.dir, "SSL_CERT_FILE=" + c.in("authority.pem"),
		"CADENZA_AGENT_KEYS=on", "CADENZA_KEYHELPER_TRIAL=" + c.dir, "CLAUDE_CODE_SESSION_ID=" + c.name, "CADENZA_NO_GUIDE_REFRESH=1",
		"NO_PROXY=*", "no_proxy=registry.npmjs.org", "npm_config_update_notifier=false", "npm_config_fetch_retries=0"}
	return cmd
}

// run runs `cadenza` to its end.
func (c *computer) run(args ...string) (code int, said string) {
	c.Helper()
	p := c.start(c.command(args...), c.name+"-"+args[0])
	return p.over(c.T), p.text()
}

var codeLine = regexp.MustCompile(`Pairing code: (\S+)`)

func (c *computer) login() {
	c.Helper()
	c.front.hold("pair-poll")
	p := c.start(c.command("login", c.front.URL, "--name", c.name, "--no-browser"), c.name+"-login")
	var code string
	c.eventually("a code to pair the computer", func() bool {
		if m := codeLine.FindStringSubmatch(p.text()); m != nil {
			code = m[1]
		}
		return code != ""
	})
	c.must(http.MethodPost, "/api/v1/pair/approve", c.owner, spec.PairApproveInput{Code: code, Name: c.name}, nil)
	c.front.release("pair-poll")
	if code := p.over(c.T); code != 0 {
		c.Fatalf("login: exit %d, %s", code, p.text())
	}
}

// pair ties the helper to the server, as the agent does.
func (c *computer) pair() {
	c.Helper()
	if code, said := c.run("key", "pair"); code != 0 || !strings.Contains(said, "pending") && !strings.Contains(said, "approved") {
		c.Fatalf("pairing: exit %d, %s", code, said)
	}
	statement, err := os.ReadFile(c.in("state/pairing.json")) //nolint:gosec // the test's own folder
	if err != nil {
		c.Fatal(err)
	}
	if m := regexp.MustCompile(`m_[A-Za-z0-9]+`).Find(statement); m != nil {
		c.machine = string(m)
	}
}

// allowed is a computer whose words the person compared on device.
func (w *world) allowed(name string, d *device) *computer {
	w.Helper()
	c := w.newComputer(name)
	c.pair()
	d.compare(c)
	return c
}

// use is one `cadenza key use npm`.
type use struct {
	*proc
	c      *computer
	id     string   // of its request
	before []string // requests that were open already
	stdout string   // the file with what the program printed
}

// use asks for a key and runs the program with it. It returns once the
// request is at the server.
func (c *computer) use(program ...string) *use {
	c.Helper()
	_ = os.Remove(c.in("work/" + probeSocket)) //nolint:gosec // the test's own folder; of a program before
	u := c.useWithout(program...)
	if !u.reaches() {
		c.Fatalf("the command ended: %s", u.text())
	}
	return u
}

// useWithout doesn't wait for the server.
func (c *computer) useWithout(program ...string) *use {
	c.Helper()
	cmd := c.command(append([]string{"key", "use", "npm", "--task", "install the parts", "--why", "read private packages", "--"}, program...)...)
	out := c.said(c.name + "-program")
	defer out.Close()
	cmd.Stdout = out
	u := &use{c: c, stdout: out.Name(), before: c.open()}
	u.proc = c.start(cmd, c.name+"-key")
	return u
}

// open are the computer's open requests.
func (c *computer) open() (ids []string) {
	c.Helper()
	rows, err := c.sql().QueryContext(always, `SELECT id FROM key_requests WHERE state <> 'closed' AND machine_id = '`+c.machine+`'`) //nolint:gosec // G202: the test's own id
	if err != nil {
		c.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			c.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		c.Fatal(err)
	}
	return ids
}

// reaches waits for the request at the server; false when the command ended
// without one.
func (u *use) reaches() (there bool) {
	u.c.Helper()
	u.c.eventually("the request reaches the server", func() bool {
		for _, id := range u.c.open() {
			if !slices.Contains(u.before, id) {
				u.id, there = id, true
				return true
			}
		}
		select {
		case <-u.done:
			return true
		default:
			return false
		}
	})
	return there
}

func (u *use) printed() string {
	b, _ := os.ReadFile(u.stdout) //nolint:gosec // the test's own folder
	return string(b)
}

// ends waits for the command's end, with its last line.
func (u *use) ends(code int, line string) {
	u.c.Helper()
	if got := u.over(u.c.T); got != code || !strings.HasSuffix(strings.TrimSpace(u.text()), line) {
		u.c.Errorf("the command: exit %d, want %d and %q; it said %s\nthe program: %s", got, code, line, u.text(), u.printed())
	}
}

func (p *proc) signal(t *testing.T, s syscall.Signal) {
	t.Helper()
	if err := p.cmd.Process.Signal(s); err != nil {
		t.Fatal(err)
	}
}
