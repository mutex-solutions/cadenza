package gate

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// An ordinary client reads through the gate, twice on one connection. The
// service gets the key and never the pass, each time on a new connection.
func TestOrdinaryClientReads(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1") // the gate has no proxy
		var l *line
		client := &http.Client{Transport: &http.Transport{
			Proxy:           http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:9"}),
			TLSClientConfig: &tls.Config{RootCAs: w.program},
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				l = w.open()
				return l.raw, nil
			},
		}}
		for range 2 {
			q, _ := http.NewRequestWithContext(t.Context(), "GET", "https://"+name+"/@acme%2fwidgets?write=true", nil)
			q.Header.Set("Authorization", "Bearer "+pass)
			resp, err := client.Do(q)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || resp.StatusCode != 200 || string(body) != "ok" {
				t.Errorf("%d %q %v", resp.StatusCode, body, err)
			}
		}
		w.want(2, 200, 2)
		client.CloseIdleConnections()
		if err := l.over(); err != nil {
			t.Error(err)
		}
		for i, head := range w.heads {
			if !strings.HasPrefix(head, "GET /@acme%2fwidgets?write=true HTTP/1.1\r\nHost: "+name+"\r\n") || !strings.Contains(head, "Bearer "+theKey) ||
				strings.Contains(head, pass) || !strings.Contains(head, "Connection: close") {
				t.Errorf("the service read %q", head)
			}
			if w.dials[i] != "tcp "+name+":443" {
				t.Errorf("connected to %s", w.dials[i])
			}
		}
	})
}

func TestOnlyTheServiceIsReached(t *testing.T) {
	connect := func(to, host string) string { return "CONNECT " + to + " HTTP/1.1\r\nHost: " + host + "\r\n\r\n" }
	each(t, map[string]struct {
		raw  string
		want int
	}{
		"the service":             {connect(name+":443", name+":443"), 200},
		"its name without a port": {connect(name+":443", name), 200},
		"another name":            {connect("evil.example:443", "evil.example:443"), 403},
		"a name below it":         {connect("a."+name+":443", "a."+name+":443"), 403},
		"a name it ends":          {connect("evil"+name+":443", "evil"+name+":443"), 403},
		"a dot at the end":        {connect(name+".:443", name+".:443"), 403},
		"capital letters":         {connect("Registry.npmjs.org:443", name), 403},
		"another port":            {connect(name+":80", name+":80"), 403},
		"no port":                 {connect(name, name), 403},
		"an IPv4 address":         {connect("104.16.0.35:443", "104.16.0.35:443"), 403},
		"an IPv6 address":         {connect("[2606:4700::1]:443", "[2606:4700::1]:443"), 403},
		"another host line":       {connect(name+":443", "evil.example"), 400},
		"no host line":            {"CONNECT " + name + ":443 HTTP/1.1\r\n\r\n", 400},
		"HTTP/1.0":                {"CONNECT " + name + ":443 HTTP/1.0\r\nHost: " + name + "\r\n\r\n", 400},
		"plain HTTP":              {"GET http://" + name + "/ HTTP/1.1\r\nHost: " + name + "\r\n\r\n", 400},
		"no tunnel first":         {get, 400},
		"a body":                  {"CONNECT " + name + ":443 HTTP/1.1\r\nHost: " + name + "\r\nContent-Length: 4\r\n\r\nbody", 400},
	}, func(t *testing.T, w *world, c struct {
		raw  string
		want int
	}) {
		l := w.open()
		if got := l.ask(c.raw); got != c.want {
			t.Errorf("%d, want %d", got, c.want)
		}
		if c.want != 200 {
			if err := l.over(); err != nil {
				t.Error(err)
			}
		}
		w.want(0, 0, 0)
	})
}

func TestTLSNamesTheService(t *testing.T) {
	each(t, map[string]struct {
		c    *tls.Config
		fine bool
	}{
		"the service":          {&tls.Config{ServerName: name}, true},
		"HTTP/1.1 and 2":       {&tls.Config{ServerName: name, NextProtos: []string{"h2", "http/1.1"}}, true},
		"another name":         {&tls.Config{ServerName: "evil.example"}, false},
		"a name below it":      {&tls.Config{ServerName: "a." + name}, false},
		"no name":              {&tls.Config{ServerName: "104.16.0.35"}, false},
		"only HTTP/2":          {&tls.Config{ServerName: name, NextProtos: []string{"h2"}}, false},
		"an old version of it": {&tls.Config{ServerName: name, MaxVersion: tls.VersionTLS11, MinVersion: tls.VersionTLS10}, false}, //nolint:gosec // the gate must refuse it
	}, func(t *testing.T, w *world, c struct {
		c    *tls.Config
		fine bool
	}) {
		c.c.InsecureSkipVerify = true // the gate must refuse, not this client
		l := w.open()
		err := l.secure(c.c)
		if err == nil && l.ask(get) != 200 {
			err = io.EOF
		}
		if (err == nil) != c.fine {
			t.Errorf("%v, want it to work: %v", err, c.fine)
		}
		if !c.fine {
			_ = l.over()
			w.want(0, 0, 0)
		}
	})
}

func TestOnlyPlainReadsPass(t *testing.T) {
	const auth = "Authorization: Bearer " + pass + "\r\n"
	with := func(line string) string {
		return "GET /x HTTP/1.1\r\nHost: " + name + "\r\n" + auth + line + "\r\n\r\n"
	}
	to := func(target, host string) string {
		return "GET " + target + " HTTP/1.1\r\nHost: " + host + "\r\n" + auth + "\r\n"
	}
	each(t, map[string]struct {
		raw  string
		want int
	}{
		"GET":                        {get, 200},
		"HEAD":                       {strings.Replace(get, "GET", "HEAD", 1), 200},
		"the port in the host":       {to("/x", name+":443"), 200},
		"no body, said so":           {with("Content-Length: 0"), 200},
		"no pass":                    {"GET /x HTTP/1.1\r\nHost: " + name + "\r\n\r\n", 407},
		"a wrong pass":               {strings.Replace(get, pass, pass+"x", 1), 407},
		"POST":                       {strings.Replace(get, "GET", "POST", 1), 400},
		"PUT":                        {strings.Replace(get, "GET", "PUT", 1), 400},
		"CONNECT inside":             {"CONNECT " + name + ":443 HTTP/1.1\r\nHost: " + name + "\r\n" + auth + "\r\n", 400},
		"small letters":              {strings.Replace(get, "GET", "get", 1), 400},
		"another host":               {to("/x", "evil.example"), 400},
		"another port":               {to("/x", name+":80"), 400},
		"two hosts":                  {with("Host: " + name), 400},
		"no host":                    {"GET /x HTTP/1.1\r\n" + auth + "\r\n", 400},
		"an absolute address":        {to("https://"+name+"/x", name), 400},
		"another address, no scheme": {to("//evil.example/x", name), 400},
		"no path":                    {to("x", name), 400},
		"a broken path":              {to("/%zz", name), 400},
		"HTTP/1.0":                   {strings.Replace(get, "1.1", "1.0", 1), 400},
		"HTTP/2":                     {"PRI * HTTP/2.0\r\n\r\n", 400},
		"a fourth word":              {to("/x y", name), 400},
		"a body":                     {with("Content-Length: 4") + "body", 400},
		"two lengths":                {with("Content-Length: 0\r\nContent-Length: 0"), 400},
		"a body in pieces":           {with("Transfer-Encoding: chunked") + "0\r\n\r\n", 400},
		"expect":                     {with("Expect: 100-continue"), 400},
		"upgrade":                    {with("Connection: Upgrade\r\nUpgrade: websocket"), 400},
		"a space before the colon":   {with("Content-Length : 4"), 400},
		"a line without a colon":     {with("Content-Length"), 400},
		"a value over two lines":     {with("X-A: b\r\n c"), 400},
		"the same with a tab":        {with("X-A: b\r\n\tc"), 400},
		"a line end of one letter":   {with("X-A: b\nX-B: c"), 400},
		"half a line end":            {with("X-A: b\rX-B: c"), 400},
		"a zero byte":                {with("X-A: \x00"), 400},
		"a control character":        {with("X-A: \x01"), 400},
		"a delete":                   {with("X-A: \x7f"), 400},
		"an empty line first":        {"\r\n" + get, 400},
	}, func(t *testing.T, w *world, c struct {
		raw  string
		want int
	}) {
		l := w.tunnel()
		if got := l.ask(c.raw); got != c.want {
			t.Errorf("%d, want %d", got, c.want)
		}
		if c.want == 200 {
			w.want(1, 200, 1)
			return
		}
		if err := l.over(); err != nil {
			t.Error(err)
		}
		w.want(0, 0, 0)
	})
}

// A connection has 10 seconds to show the pass, wherever it stops. After that
// it may rest for as long as the grant lives, but not in the middle of a head.
func TestNobodyHoldsAPlaceWithoutThePass(t *testing.T) {
	each(t, map[string]func(w *world) *line{
		"silent":         func(w *world) *line { return w.open() },
		"half a CONNECT": func(w *world) *line { l := w.open(); l.send("CONNECT "); return l },
		"a tunnel, no TLS": func(w *world) *line {
			l := w.open()
			l.ask("CONNECT " + name + ":443 HTTP/1.1\r\nHost: " + name + "\r\n\r\n")
			return l
		},
		"TLS, no request":     func(w *world) *line { return w.tunnel() },
		"half of a request":   func(w *world) *line { l := w.tunnel(); l.send(get[:len(get)-2]); return l },
		"after the pass, too": func(w *world) *line { l := w.tunnel(); l.ask(get); l.send("GET"); return l },
	}, func(t *testing.T, w *world, begin func(w *world) *line) {
		l := begin(w)
		time.Sleep(10*time.Second - 1)
		synctest.Wait()
		if len(l.end) != 0 {
			t.Error("cut before 10 seconds")
		}
		time.Sleep(time.Nanosecond)
		if err := l.over(); err != nil {
			t.Error(err)
		}
	})
}

func TestAPlaceIsFreeOnceThePassIsShown(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.use.Places = 1
		first := w.tunnel()
		if full := w.open(); full.over() != nil || full.ask(get) != 0 {
			t.Error("served without a place")
		}
		if code := first.ask(strings.Replace(get, pass, "wrong", 1)); code != 407 {
			t.Errorf("a wrong pass: %d", code)
		}
		_ = first.over()
		second := w.tunnel() // the refused one gave its place back
		if code := second.ask(get); code != 200 {
			t.Errorf("the pass: %d", code)
		}
		time.Sleep(5 * time.Minute)
		third := w.tunnel() // the second still lives, and holds no place
		if a, b := second.ask(get), third.ask(get); a != 200 || b != 200 {
			t.Errorf("%d and %d", a, b)
		}
		w.want(3, 200, 3)
	})
}

func TestWithoutAKeyNothingIsServed(t *testing.T) {
	each(t, map[string]func(w *world){
		"no pass":           func(w *world) { w.g.Pass = "" },
		"no key":            func(w *world) { w.g.Key = nil },
		"no certificate":    func(w *world) { w.g.Leaf = tls.Certificate{} },
		"no counter":        func(w *world) { w.g.Use = nil },
		"no leave to ask":   func(w *world) { w.g.Permit = nil },
		"no service":        func(w *world) { w.g.Profile.Address = "" },
		"no TLS":            func(w *world) { w.g.Profile.Address = "http://" + name + ":443" },
		"no port":           func(w *world) { w.g.Profile.Address = "https://" + name },
		"a name of nothing": func(w *world) { w.g.Profile.Address = "https://:443" },
		"a broken address":  func(w *world) { w.g.Profile.Address = "https://%zz" },
	}, func(t *testing.T, w *world, spoil func(w *world)) {
		spoil(w)
		l := w.open()
		if err := l.over(); err != nil {
			t.Error(err)
		}
		if _, err := l.raw.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Errorf("not closed: %v", err)
		}
	})
}
