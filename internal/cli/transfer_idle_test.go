// Transfers stop on silence, not on elapsed time.
package cli

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestStalledUploadRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
		defer cancel()
		attempts := 0
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			defer r.Body.Close()
			attempts++
			_, err := io.ReadFull(r.Body, make([]byte, 1))
			must(t, err)
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("xy")), nil }
		err := (&client{a: a}).put(ctx, spec.Upload{URL: "https://example.test/file"}, open, 2)
		if ctx.Err() != nil || !kernel.Is(err, kernel.KindUnavailable) || attempts != 3 {
			t.Errorf("%d attempts: caller=%v, upload=%v", attempts, ctx.Err(), err)
		}
	})
}

func TestSlowTransfersKeepGoing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPut {
				defer r.Body.Close()
				for range 12 {
					select {
					case <-r.Context().Done():
						return nil, r.Context().Err()
					case <-time.After(20 * time.Second):
					}
					_, err := io.ReadFull(r.Body, make([]byte, 1))
					must(t, err)
				}
				return agentResponse(""), nil
			}
			reader, writer := io.Pipe()
			go func() {
				defer writer.Close()
				for range 12 {
					select {
					case <-r.Context().Done():
						_ = writer.CloseWithError(r.Context().Err())
						return
					case <-time.After(20 * time.Second):
					}
					_, _ = writer.Write([]byte("x"))
				}
			}()
			return &http.Response{StatusCode: http.StatusOK, Body: reader}, nil
		})}
		open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("hello world!")), nil }
		const url = "https://example.test/file"
		must(t, (&client{a: a}).put(t.Context(), spec.Upload{URL: url}, open, 12))
		_, err := a.download(t.Context(), url, a.Cwd, "report.html", "")
		must(t, err)
	})
}

// The network may hold the end of a file for minutes after it was handed over,
// and storage answers only then.
func TestAnUploadWaitsForWhatIsOnItsWay(t *testing.T) {
	const size = 4 << 20
	for after, want := range map[time.Duration]bool{5 * time.Minute: true, 7 * time.Minute: false} {
		synctest.Test(t, func(t *testing.T) {
			a, _, _ := fakeApp(t)
			a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				_, err := io.Copy(io.Discard, r.Body)
				must(t, err)
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-time.After(after):
					return agentResponse(""), nil
				}
			})}
			open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(strings.Repeat("x", size))), nil }
			if err := (&client{a: a}).put(t.Context(), spec.Upload{URL: "https://example.test/file"}, open, size); (err == nil) != want {
				t.Errorf("an answer after %v: %v", after, err)
			}
		})
	}
}

// An upload that was cut says so: storage itself is fine.
func TestACutUploadSaysThatTheConnectionWasSlow(t *testing.T) {
	answer := func(status int, body string) roundTrip {
		return func(r *http.Request) (*http.Response, error) {
			_, _ = io.ReadFull(r.Body, make([]byte, 1))
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
	}
	for name, c := range map[string]struct {
		tr   roundTrip
		want string
	}{
		"this server":     {answer(400, "The connection was too slow or was lost. Try again.\n"), "too slow or was lost"},
		"an older server": {answer(400, "reading upload failed\n"), "too slow or was lost"},
		"S3":              {answer(400, "<Error><Code>RequestTimeout</Code></Error>"), "too slow or was lost"},
		"a store's 408":   {answer(408, ""), "too slow or was lost"},
		"other bytes":     {answer(400, "upload SHA-256 does not match\n"), "refused the upload (400)"},
		"lost halfway": {func(r *http.Request) (*http.Response, error) {
			_, _ = io.ReadFull(r.Body, make([]byte, 1))
			return nil, io.ErrUnexpectedEOF
		}, "too slow or was lost"},
		"never reached": {func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF }, "file storage is unreachable"},
	} {
		a, _, _ := fakeApp(t)
		a.HTTP = &http.Client{Transport: c.tr}
		open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("xy")), nil }
		err := (&client{a: a}).put(t.Context(), spec.Upload{URL: "https://example.test/file"}, open, 2)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "refused") != strings.Contains(c.want, "refused") {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// The CLI's own client waits for that answer too: its wait for the first line
// of an answer is no shorter than an upload's.
func TestTheClientWaitsForTheAnswerOfAnUpload(t *testing.T) {
	const size = 4 << 20
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		a.HTTP = newHTTPClient()
		tr, ok := a.HTTP.Transport.(*http.Transport)
		if !ok {
			t.Fatal("the client has another transport")
		}
		defer tr.CloseIdleConnections()
		tr.Proxy = nil
		tr.DialContext = func(context.Context, string, string) (net.Conn, error) {
			here, there := net.Pipe()
			go func() {
				defer there.Close()
				req, err := http.ReadRequest(bufio.NewReader(there))
				if err != nil {
					return
				}
				_, _ = io.Copy(io.Discard, req.Body)
				time.Sleep(5 * time.Minute)
				_, _ = io.WriteString(there, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			}()
			return here, nil
		}
		open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(strings.Repeat("x", size))), nil }
		must(t, (&client{a: a}).put(t.Context(), spec.Upload{URL: "http://example.test/file"}, open, size))
	})
}
