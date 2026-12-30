package harness

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestFirstAgentShareWaitsForOwner(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) { firstAgentShare(t, "sqlite:"+t.TempDir()+"/first.db") })
	t.Run("Postgres", func(t *testing.T) { firstAgentShare(t, sharingPostgres(t)) })
}

func firstAgentShare(t *testing.T, path string) {
	p, people, agent, _ := statementProbe(t, path)
	var made spec.ShowOutput
	p.post(agent, "posts", spec.ShowInput{Title: "Plan", NewThread: true, RetryID: "first-share",
		Attachments: []spec.Attachment{{Template: "progress", Data: []byte(`{"summary":"Ready"}`)}}}, &made)
	var out spec.AgentShareOutput
	p.post(agent, "artifacts/"+made.ThreadID+"/share", spec.AgentShareInput{To: exchangeURL}, &out)
	if out.Status != "waiting" || out.Link != "" || out.RequestID == "" {
		t.Fatalf("first share: %s, want a waiting request without a link", out.Status)
	}
	p.post(people[0].token, "publish-requests/"+out.RequestID+"/decide", args{"decision": "deny"}, nil)
}
