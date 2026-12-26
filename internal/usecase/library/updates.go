package library

import (
	"context"
	"fmt"
	"strings"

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

// maxUpdatePages bounds the reads one inbox makes while filtered rows are
// skipped, so a large library of the agent's own work cannot make it unbounded.
const maxUpdatePages = 100

// updates lists new versions of artifacts the session read and can still
// read, paging until it has maxUpdates eligible ones or runs out. The policy
// is loaded only when there is something to report.
func (s *Service) updates(ctx context.Context, a Actor) ([]ArtifactUpdate, error) {
	var out []ArtifactUpdate
	var policy *permissiondomain.Policy
	for page := 0; page < maxUpdatePages && len(out) < maxUpdates; page++ {
		rows, err := s.store.ArtifactUpdatesPage(ctx, a.Owner, a.SessionID, page*maxUpdates, maxUpdates)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			break
		}
		if policy == nil {
			if policy, err = s.policy(ctx, a, ""); err != nil {
				return nil, err
			}
		}
		for i := range rows {
			row := &rows[i]
			if row.owns(a) || policy.Decide(row.Artifact()) != permissiondomain.Read {
				continue
			}
			v := row.LatestVersion
			out = append(out, ArtifactUpdate{ArtifactVersion: ArtifactVersion{ArtifactID: row.ID, Version: v},
				Title: row.Title, Text: fmt.Sprintf("%s: version %d%s", row.Title, v, row.versionBy())})
			if len(out) == maxUpdates {
				break
			}
		}
		if len(rows) < maxUpdates {
			break
		}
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

// recordSeen records the versions the agent acknowledged being told about.
func (s *Service) recordSeen(ctx context.Context, a Actor, versions []ArtifactVersion) error {
	if len(versions) > maxUpdates {
		return kernel.Invalid("acknowledge at most %d versions at once", maxUpdates)
	}
	now := s.clock.Now()
	for _, v := range versions {
		if v.ArtifactID == "" || v.Version < 1 {
			return kernel.Invalid("a version needs an artifact id and a number from 1")
		}
		if err := s.store.RecordRead(ctx, a.Owner, a.SessionID, ReadVersion(v), now); err != nil {
			return err
		}
	}
	return nil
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
		texts[i] = u.Text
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
