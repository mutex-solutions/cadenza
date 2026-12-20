package cli

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestLinksOnLocalhostUseTheAddressTheCLIReached(t *testing.T) {
	a := &App{}
	a.lastServer.Store("http://192.168.1.20:28793")
	got := a.reachableURLs(map[string]string{"url": "http://localhost:28793/a/t_1"}).(map[string]string)["url"]
	if got != "http://192.168.1.20:28793/a/t_1" {
		t.Fatalf("url = %q", got)
	}
	keep := a.reachableURLs(map[string]any{"url": "https://cadenza.example.com/a/t_1"}).(map[string]any)["url"]
	if keep != "https://cadenza.example.com/a/t_1" {
		t.Fatalf("a public link changed: %q", keep)
	}
	a.lastServer.Store("http://127.0.0.1:28793")
	same := a.reachableURLs(map[string]string{"url": "http://localhost:28793/x"}).(map[string]string)["url"]
	if same != "http://localhost:28793/x" {
		t.Fatalf("a CLI on the same computer keeps localhost: %q", same)
	}
	a.lastServer.Store("http://192.168.1.20:28793")
	st := a.reachableURLs(posted{ShowOutput: spec.ShowOutput{URL: "http://localhost:28793/a/t_2"}}).(map[string]any)["url"]
	if st != "http://192.168.1.20:28793/a/t_2" {
		t.Fatalf("a struct's url = %v", st)
	}
}
