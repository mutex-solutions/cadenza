package library

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// New versions of what an agent read: the agent acknowledges the
// version it opened (responses-ack with versions, which `cadenza open` sends
// once its files are saved, so reading stays a read); `cadenza inbox` reports
// newer versions of those it can still read, once each (acknowledging them
// records them too). A version the agent adds itself is recorded with the post.

// maxUpdates bounds how many new versions one inbox reports, and how many
// one acknowledgement records.
const maxUpdates = 50

// updates lists new versions of artifacts the session read and can still
// read, not of its own work. The policy decides each that storage found.
func (s *Service) updates(ctx context.Context, a Actor) ([]ArtifactUpdate, error) {
	rows, err := s.store.ArtifactUpdates(ctx, a.viewer(), maxUpdates)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	policy, err := s.policy(ctx, a, ids...)
	if err != nil {
		return nil, err
	}
	var out []ArtifactUpdate
	for i := range rows {
		row := &rows[i]
		if policy.Decide(row.Artifact()) != permissiondomain.Read {
			continue
		}
		v := row.LatestVersion
		out = append(out, ArtifactUpdate{ArtifactVersion: ArtifactVersion{ArtifactID: row.ID, Version: v},
			Title: row.Title, Text: fmt.Sprintf("%s: version %d%s", row.Title, v, row.versionBy())})
	}
	return out, nil
}

// versionBy names only invited authors, using their handle, not their display name.
func (r *UpdateRow) versionBy() string {
	if r.VersionAuthor == "" {
		return ""
	}
	name := PersonName{Handle: r.AuthorHandle}
	did := "wrote it"
	if r.RestoredFrom > 0 {
		did = fmt.Sprintf("put version %d back", r.RestoredFrom)
	}
	return fmt.Sprintf(" (%s %s)", name.toAgents(r.VersionAuthor, r.ByAgent), did)
}

// recordSeen records the versions the agent acknowledged being told about, in
// one transaction. An artifact the session can't read is passed over without a
// word: it may have been hidden or deleted since, and the answer must not say
// which artifacts exist.
func (s *Service) recordSeen(ctx context.Context, a Actor, versions []ArtifactVersion) error {
	if len(versions) > maxUpdates {
		return kernel.Invalid("acknowledge at most %d versions at once", maxUpdates)
	}
	named := make([]ArtifactVersion, 0, len(versions))
	ids := make([]string, 0, len(versions))
	for _, v := range versions {
		if v.ArtifactID == "" || v.Version < 1 {
			return kernel.Invalid("a version needs an artifact id and a number from 1")
		}
		if kernel.CheckText("artifact", v.ArtifactID, kernel.MaxIDBytes) == nil {
			named, ids = append(named, v), append(ids, v.ArtifactID)
		}
	}
	if len(named) == 0 {
		return nil
	}
	// The caller's key was checked for this request: no idle limit here.
	policy, err := s.store.SessionPolicies(ctx, a.Owner, a.SessionID, ids, time.Time{})
	if err != nil {
		return err
	}
	var seen []ReadVersion
	for _, v := range named {
		t, err := getThread(ctx, s.store, a, v.ArtifactID)
		if err != nil {
			return err
		}
		if decide(policy, t) == permissiondomain.Read {
			seen = append(seen, ReadVersion(v))
		}
	}
	now := s.clock.Now()
	if len(seen) == 1 { // as after every open: a transaction of its own would only cost time
		return s.store.RecordRead(ctx, a.Owner, a.SessionID, seen[0], now)
	}
	if len(seen) == 0 {
		return nil
	}
	return s.store.InTx(ctx, func(r Repo) error {
		for _, v := range seen {
			if err := r.RecordRead(ctx, a.Owner, a.SessionID, v, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// Acknowledge is responses-ack: replies up to the cursor and by id, and the
// new versions the agent was told about.
func (s *Service) Acknowledge(ctx context.Context, a Actor, in AckInput) error {
	if err := s.AckReplies(ctx, a, in.Cursor, in.ReplyIDs); err != nil {
		return err
	}
	return s.recordSeen(ctx, a, in.Versions)
}

// withUpdates adds the new versions to the inbox's next step.
func withUpdates(step string, ups []ArtifactUpdate) string {
	if len(ups) == 0 {
		return step
	}
	texts := make([]string, len(ups))
	for i, u := range ups {
		// A title is what somebody called it, not a sentence of this step.
		texts[i] = strconv.Quote(u.Title) + strings.TrimPrefix(u.Text, u.Title)
	}
	return step + " New versions of what you read: " + strings.Join(texts, "; ") + " (`cadenza open <id>` reads one)."
}

// version is the version p is, 0 when it is only a question: it has a number
// of its own but replaces nothing, so no work is made from it.
func (p *Post) version() int {
	if p.Question {
		return 0
	}
	return p.Seq
}

// latestVersion is the highest version among posts, 0 for none.
func latestVersion(posts []Post) int {
	v := 0
	for i := range posts {
		v = max(v, posts[i].version())
	}
	return v
}
