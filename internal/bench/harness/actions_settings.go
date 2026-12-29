package harness

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// These calls run as isolated probes, not as extra background traffic.
// Only include settings that leave the other actions' fixtures intact.
func settingsActions() []Action {
	var actions []Action
	for _, name := range []string{
		"discover-pending", "trusted-device-requests", "trusted-devices",
		"notification-settings", "settings-mentions", "session-usage", "retention", "pictures", "reports", "update-check",
		"account-export-status", "signin-methods", "passkeys", "signin-devices",
		"security-log", "signin-settings", "hosts", "share-hosts", "agent-publishing",
		"agent-links", "host-keys", "shared", "people", "publish-requests",
		"synced-settings", "sharing", "trace", "artifact-copies", "first-share", "invites-stopped",
	} {
		a := settingsCall(name, nil)
		if name == "first-share" {
			a.MaxSamples = 100
		}
		actions = append(actions, a)
	}
	return append(actions,
		settingsCall("agent-publishing-seen", nil),
		settingsCall("pictures-set", func(i int) any { return spec.Pictures{KeepSharp: i%2 == 0} }),
		settingsCall("retention-set", func(i int) any { return spec.RetentionInput{AgentsArchiveOthers: new(i%2 == 0)} }),
		settingsCall("notification-settings-set", func(i int) any {
			return spec.NotificationSettings{Question: i%2 == 0, PrivateTitles: true, Review: true, Request: true, Publish: true,
				Quiet: spec.QuietHours{Start: "22:00", End: "07:00", TimeZone: "UTC"}}
		}),
		settingsCall("notification-settings-change", func(i int) any { return spec.NotificationSettingsChange{Review: new(i%2 == 0)} }),
		settingsCall("artifact-unsent", func(i int) any { return spec.UnsentInput{Unsent: i%2 == 0} }),
		settingsCall("synced-settings-merge", func(i int) any {
			return spec.SyncedSettings{Settings: map[string]spec.SyncedSetting{"theme": {V: []byte(`"dark"`), T: int64(i + 1), By: "phone"}}}
		}),
		Action{Name: "files", Endpoint: "files",
			Setup: replyWithFile,
			Call:  replyFiles},
	)
}

func settingsCall(name string, body func(int) any) Action {
	e, _ := spec.Lookup(name)
	path := strings.Replace(e.Path, "{category}", "appearance", 1)
	return Action{Name: name, Endpoint: name, Call: func(w *World, i int) Call {
		c := Call{Method: e.Method, Path: path, Token: w.owner}
		switch e.Auth {
		case spec.AuthSession:
			c.Token = w.probe.key
		case spec.AuthNone:
			c.Token = ""
		}
		if strings.Contains(path, "{id}") {
			index := i
			if name == "artifact-unsent" {
				index = i / 2
			}
			id := w.fixtureFor(index).id
			if name == "first-share" && len(w.publishers) > 0 {
				p := w.publishers[i%len(w.publishers)]
				id, c.Token = p.ArtifactID, p.Token
			}
			c.Path = strings.Replace(path, "{id}", id, 1)
		}
		if body != nil {
			c.Body = body(i)
		}
		return c
	}}
}

func replyWithFile(ctx context.Context, w *World, n int) error {
	if err := ownerFile(ctx, w, n); err != nil {
		return err
	}
	var reply spec.ReplyOutput
	in := spec.ReplyInput{PostID: w.fixtureFor(0).posts[0], Kind: spec.ReplyNote, Text: "Check the attachment.", Files: []media.FileRef{w.file}}
	if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/replies", Token: w.owner, Body: in}, &reply); err != nil {
		return err
	}
	w.queue = []string{reply.ReplyID}
	var out spec.ReplyFiles
	if _, err := w.c.Do(ctx, replyFiles(w, 0), &out); err != nil {
		return err
	}
	if len(out.Files) != 1 || out.Files[0].URL == "" {
		return fmt.Errorf("reply has no download link")
	}
	return nil
}

func replyFiles(w *World, _ int) Call {
	return Call{Method: "GET", Path: "/api/v1/replies/" + w.queue[0] + "/files", Token: w.probe.key}
}
