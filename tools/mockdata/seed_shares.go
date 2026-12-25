package main

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// shares: share hosts (this server, with a host key made on it), the
// owner's copies, and agents publishing or asking to.
func (s *seeder) shares(ctx context.Context) error {
	for _, h := range s.world.ShareHosts {
		if err := s.shareHost(ctx, h); err != nil {
			s.skip("share host %s: %v", h.Name, err)
		}
	}
	for _, c := range s.world.Copies {
		req, err := s.copyRequest(c)
		if err != nil {
			s.skip("copy of %s: %v", c.Artifact, err)
			continue
		}
		if err := s.owner.do(ctx, req, nil); err != nil {
			s.skip("copy of %s: %v", c.Artifact, err)
		}
	}
	if err := s.reports(ctx); err != nil {
		return err
	}
	for _, a := range s.world.AgentShares {
		id, err := s.artifactID(a.Artifact)
		if err != nil {
			return err
		}
		if err := s.asksFirst(ctx, a, true); err != nil {
			return err
		}
		sess := s.sessions[a.Session]
		stdout, code := s.machines[sess.Machine].run(ctx, &sess, nil, agentShareArgs(a, id)...)
		if code != 0 && code != 2 { // 2: waiting for the owner's OK
			s.skip("agent share of %s: exit %d %s", a.Artifact, code, lastLines(stdout, 1))
		}
		if err := s.asksFirst(ctx, a, false); err != nil {
			return err
		}
	}
	return nil
}

// asksFirst has agents ask on the host of a share that asks first, or puts the host's own setting back.
func (s *seeder) asksFirst(ctx context.Context, a AgentShare, on bool) error {
	if !a.AsksFirst {
		return nil
	}
	for _, h := range s.world.ShareHosts {
		if id := s.hosts[h.Key]; h.Name == a.Host && id != "" {
			return s.owner.do(ctx, agentsPublishRequest(id, h.AgentsPublish && !on), nil)
		}
	}
	return nil
}

func agentsPublishRequest(hostID string, may bool) request {
	return request{"POST", "/share-hosts/" + hostID, spec.ShareHostSettings{AgentsMayPublish: &may}}
}

func (s *seeder) shareHost(ctx context.Context, h ShareHost) error {
	var key spec.HostKeyOutput
	if err := s.owner.do(ctx, request{"POST", "/host-keys", spec.HostKeyInput{Label: h.Name}}, &key); err != nil {
		return err
	}
	var host spec.ShareHost
	if err := s.owner.do(ctx, request{"POST", "/share-hosts", spec.ShareHostInput{Name: h.Name, URL: s.base, Key: key.Key}}, &host); err != nil {
		return err
	}
	s.hosts[h.Key] = host.ID
	return s.owner.do(ctx, agentsPublishRequest(host.ID, h.AgentsPublish), nil)
}

// copyRequest is the call for one copy the owner sends: publish to a host or send to a person.
func (s *seeder) copyRequest(c Copy) (request, error) {
	id, err := s.artifactID(c.Artifact)
	if err != nil {
		return request{}, err
	}
	if c.Host != "" {
		host, ok := s.hosts[c.Host]
		if !ok {
			return request{}, fmt.Errorf("share host %s was not added", c.Host)
		}
		return request{"POST", "/artifacts/" + id + "/copies", spec.PublishInput{HostID: host, Sync: c.Sync}}, nil
	}
	return request{"POST", "/artifacts/" + id + "/send", spec.SendInput{To: c.To, Sync: c.Sync}}, nil
}

// agentShareArgs builds `cadenza share`.
func agentShareArgs(a AgentShare, id string) []string {
	if a.Host != "" {
		return []string{"share", id, "--to", a.Host}
	}
	return []string{"share", id, "--to-person", a.ToPerson}
}

// reports: someone reports a public copy, by its link.
func (s *seeder) reports(ctx context.Context) error {
	if len(s.world.Reports) == 0 {
		return nil
	}
	var hosts spec.ShareHostList
	if err := s.owner.do(ctx, request{"GET", "/share-hosts", nil}, &hosts); err != nil {
		return err
	}
	anon := newAPI(s.base, "")
	for _, r := range s.world.Reports {
		link := copyLink(hosts, s.result.Artifacts[r.Artifact])
		if link == "" {
			s.skip("report on %s: it has no public copy", r.Artifact)
			continue
		}
		in := spec.ReportInput{URL: link, Reason: r.Reason, Name: r.Name, Email: r.Email, Details: r.Details}
		if r.Reason == spec.ReasonCopyright {
			in.GoodFaith, in.Accurate, in.Signature = true, true, r.Name
		}
		if err := anon.do(ctx, request{"POST", "/reports", in}, nil); err != nil {
			s.skip("report on %s: %v", r.Artifact, err)
		}
	}
	return nil
}

// copyLink is the public link of an artifact's copy on any share host.
func copyLink(hosts spec.ShareHostList, artifactID string) string {
	for _, h := range hosts.Hosts {
		for _, c := range h.Copies {
			if c.ArtifactID == artifactID && c.Link != "" {
				return c.Link
			}
		}
	}
	return ""
}
