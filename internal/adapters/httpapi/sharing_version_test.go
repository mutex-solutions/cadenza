package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Publishing over HTTP freezes the round chosen, even after a newer round
// has arrived, and refuses a version the artifact does not have.
func TestPublishChosenVersionOverHTTP(t *testing.T) {
	w := newWorld(t)
	var later spec.ShowOutput
	w.home.mustCall(t, "POST", "/api/v1/posts", w.agent, spec.ShowInput{Title: "Round 2", Summary: "Second round",
		ThreadID: w.thread, RetryID: "round-2", Attachments: []spec.Attachment{{File: &w.file}}}, &later)
	if later.ThreadID != w.thread {
		t.Fatalf("second post landed in %s, want %s", later.ThreadID, w.thread)
	}

	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID, Version: 1}, &pub)
	if pub.Version != 1 || pub.Behind != 1 {
		t.Fatalf("published version %d behind %d, want 1 behind 1", pub.Version, pub.Behind)
	}
	_, body := w.page(t, pub.Link, "")
	if !strings.Contains(body, "Version 1") || strings.Contains(body, "Second round") {
		t.Fatalf("the copy is not version 1: %s", body)
	}

	code, _ := w.home.call(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID, Version: 1, Sync: true}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("older version with Keep up to date answer: %d", code)
	}
	code, _ = w.home.call(t, "POST", "/api/v1/artifacts/"+w.thread+"/send", w.owner, spec.SendInput{To: "@bao", HostID: w.hostID, Version: 1, Sync: true}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("older send with Keep up to date answer: %d", code)
	}
	code, _ = w.home.call(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID, Version: 9}, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("a missing version answer: %d", code)
	}
}
