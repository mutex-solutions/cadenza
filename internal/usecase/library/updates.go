package library

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// New versions of what an agent read (R19): the agent acknowledges the
// version it opened (responses-ack with versions, which `cadenza open` sends
// once its files are saved, so reading stays a read); `cadenza inbox` reports
// newer versions of those it can still read, once each (acknowledging them
// records them too).

// maxUpdates bounds how many new versions one inbox reports, and how many
// one acknowledgement records.
const maxUpdates = 50

// updates lists new versions of artifacts the session read and can still
// read. The policy is loaded only when there is something to report.
func (s *Service) updates(ctx context.Context, a Actor) ([]spec.ArtifactUpdate, error) {
	rows, err := s.store.ArtifactUpdates(ctx, a.Owner, a.SessionID, maxUpdates)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	p, err := s.policy(ctx, a, "")
	if err != nil {
		return nil, err
	}
	var out []spec.ArtifactUpdate
	for i := range rows {
		row := &rows[i]
		if row.owns(a) || p.Decide(row.Artifact()) != permission.Read {
			continue
		}
		v := row.NextSeq - 1
		out = append(out, spec.ArtifactUpdate{ArtifactVersion: spec.ArtifactVersion{ArtifactID: row.ID, Version: v},
			Title: row.Title, Text: fmt.Sprintf("%s: version %d", row.Title, v)})
	}
	return out, nil
}

// recordSeen records the versions the agent acknowledged being told about.
func (s *Service) recordSeen(ctx context.Context, a Actor, versions []spec.ArtifactVersion) error {
	if len(versions) > maxUpdates {
		return kernel.Invalid("acknowledge at most %d versions at once", maxUpdates)
	}
	now := s.clock.Now()
	for _, v := range versions {
		if v.ArtifactID == "" || v.Version < 1 {
			return kernel.Invalid("a version needs an artifact id and a number from 1")
		}
		if err := s.store.RecordRead(ctx, a.Owner, a.SessionID, ReadVersion{ArtifactID: v.ArtifactID, Version: v.Version}, now); err != nil {
			return err
		}
	}
	return nil
}

// Acknowledge is responses-ack: replies up to the cursor and by id, and the
// new versions the agent was told about.
func (s *Service) Acknowledge(ctx context.Context, a Actor, in spec.AckInput) error {
	if err := s.AckReplies(ctx, a, in.Cursor, in.ReplyIDs); err != nil {
		return err
	}
	return s.recordSeen(ctx, a, in.Versions)
}

// withUpdates adds the new versions to the inbox's next step.
func withUpdates(step string, ups []spec.ArtifactUpdate) string {
	if len(ups) == 0 {
		return step
	}
	texts := make([]string, len(ups))
	for i, u := range ups {
		texts[i] = u.Text
	}
	return step + " New versions of what you read: " + strings.Join(texts, "; ") + " (`cadenza open <id>` reads one)."
}

// latestVersion is the highest version among posts, 0 for none.
func latestVersion(posts []Post) int {
	v := 0
	for _, p := range posts {
		v = max(v, p.Seq)
	}
	return v
}
