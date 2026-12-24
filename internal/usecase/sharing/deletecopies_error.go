package sharing

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const maxNamedRemovals = 5

// Keep the actual public or person link in a fix. Only redact a transport request address.
var copyRequestAddress = regexp.MustCompile(`(?i)\b(?:delete|get|post|put|patch|head) "https?://[^"\s]+"|https?://[^"'\s<>]+/api/v[0-9]+/[^"'\s<>]+`)

func (s *Service) deleteCopyError(ctx context.Context, failed *sharingdomain.Sent, removed []sharingdomain.Sent, cause error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	original, ok := errors.AsType[*kernel.Error](cause)
	if !ok || original.Kind == kernel.KindInternal || errors.Is(cause, context.Canceled) {
		return cause
	}
	problem := *original
	problem.Err = cause
	var places map[string]copySourceName
	if failed != nil {
		s.log.Warn("deleting with copies: a copy could not be removed", "copy", failed.ID, "error", cause)
		places = s.deleteCopySources(ctx, failed.Owner)
		place := nameOfCopySource(failed, places)
		problem.Msg = copyFailureReason(problem.Msg, place) + " The artifact was not deleted."
		problem.Fix = copyRequestAddress.ReplaceAllStringFunc(problem.Fix, func(string) string { return place.label })
		if problem.Kind == kernel.KindUnavailable {
			retry := "Try again when " + place.label + " answers"
			if problem.Fix != "" {
				retry = problem.Fix + sentenceEnd(problem.Fix) + " " + retry
			}
			problem.Fix = retry
		}
	} else if len(removed) > 0 {
		places = s.deleteCopySources(ctx, removed[0].Owner)
		problem.Msg += "."
	}
	problem.Msg += removedCopiesText(removed, places)
	return &problem
}

func copyFailureReason(reason string, place copySourceName) string {
	reason = copyRequestAddress.ReplaceAllStringFunc(reason, func(string) string { return place.label })
	if tail, ok := strings.CutPrefix(reason, "can't reach the source: "+place.label); ok {
		return "Can't reach " + place.label + tail + sentenceEnd(tail)
	}
	if tail, ok := strings.CutPrefix(reason, "the source answered "); ok {
		return place.label + " answered " + tail + sentenceEnd(tail)
	}
	named := strings.NewReplacer("on "+place.name+" any more", "on "+place.label+" any more",
		"from "+place.name+" any more", "from "+place.label+" any more",
		"an admin of "+place.name+" took", "an admin of "+place.label+" took").Replace(reason)
	if named == reason && !strings.Contains(reason, place.label) {
		named = "On " + place.label + ": " + reason
	}
	return named + sentenceEnd(named)
}

func sentenceEnd(text string) string {
	if strings.HasSuffix(text, ".") || strings.HasSuffix(text, "!") || strings.HasSuffix(text, "?") {
		return ""
	}
	return "."
}

func removedCopiesText(removed []sharingdomain.Sent, places map[string]copySourceName) string {
	if len(removed) == 0 {
		return ""
	}
	copies := make([]string, 0, min(len(removed), maxNamedRemovals)+1)
	for i := range removed[:min(len(removed), maxNamedRemovals)] {
		sent := &removed[i]
		label := "the public link"
		if sent.Audience != sharingdomain.AudiencePublic {
			label = "the copy sent to " + sent.To
		}
		copies = append(copies, label+" on "+nameOfCopySource(sent, places).label)
	}
	if more := len(removed) - maxNamedRemovals; more > 0 {
		copies = append(copies, fmt.Sprintf("and %d more", more))
	}
	return " Already removed: " + strings.Join(copies, "; ") + "."
}

type copySourceName struct{ name, label string }

func (s *Service) deleteCopySources(ctx context.Context, owner kernel.OwnerID) map[string]copySourceName {
	hosts, err := s.d.Store.ListShareHosts(ctx, owner)
	if err != nil && ctx.Err() == nil {
		s.log.Warn("reading source names for a partial delete", "error", err)
	}
	counts := make(map[string]int, len(hosts))
	for _, host := range hosts {
		counts[strings.ToLower(host.Name)]++
	}
	places := make(map[string]copySourceName, len(hosts))
	for _, host := range hosts {
		label := "“" + host.Name + "”"
		if hostname := copyLinkHostname(host.URL); counts[strings.ToLower(host.Name)] > 1 && hostname != "" {
			label += " (" + hostname + ")"
		}
		places[host.ID] = copySourceName{host.Name, label}
	}
	return places
}

func nameOfCopySource(sent *sharingdomain.Sent, places map[string]copySourceName) copySourceName {
	if sent.HostID == "" {
		return copySourceName{"this server", "this server"}
	}
	if place, ok := places[sent.HostID]; ok {
		return place
	}
	if hostname := copyLinkHostname(sent.Link); hostname != "" {
		return copySourceName{"its source", hostname}
	}
	return copySourceName{"its source", "its source"}
}

func copyLinkHostname(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
