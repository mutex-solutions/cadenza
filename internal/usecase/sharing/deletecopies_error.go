package sharing

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const maxNamedRemovals = 5

func (s *Service) deleteCopyError(ctx context.Context, failed *sharingdomain.Sent, removed []sharingdomain.Sent, cause error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	original, ok := errors.AsType[*kernel.Error](cause)
	if !ok || original.Kind == kernel.KindInternal || kernel.DatabaseAway(cause) || errors.Is(cause, context.Canceled) {
		return cause
	}
	problem := *original
	problem.Err = cause
	var places map[string]string
	if failed != nil {
		s.log.WarnContext(ctx, "deleting with copies: a copy could not be removed", "copy", failed.ID, "error", copyFailureDiagnostic(cause))
		places = s.deleteCopySources(ctx, failed.Owner)
		place := nameOfCopySource(failed, places)
		problem.Msg = copyFailureReason(problem.Msg, place) + " The artifact was not deleted."
		if problem.Kind == kernel.KindUnavailable && problem.Fix == "" {
			problem.Fix = "Try again when " + place + " works again"
		}
	} else if len(removed) > 0 {
		places = s.deleteCopySources(ctx, removed[0].Owner)
		problem.Msg += "."
	}
	problem.Msg += removedCopiesText(removed, places)
	return &problem
}

func copyFailureReason(reason, place string) string {
	if strings.HasPrefix(reason, "can't reach the source:") {
		return "Can't reach " + place + "."
	}
	if tail, ok := strings.CutPrefix(reason, "the source "); ok {
		reason = place + " " + tail
	} else if !strings.Contains(reason, " was not removed: ") {
		reason = "On " + place + ": " + reason
	}
	if strings.HasSuffix(reason, ".") || strings.HasSuffix(reason, "!") || strings.HasSuffix(reason, "?") {
		return reason
	}
	return reason + "."
}

func copyFailureDiagnostic(err error) string {
	cause, hasCause := errors.AsType[*kernel.Error](err)
	joined, hasJoin := errors.AsType[interface {
		error
		Unwrap() []error
	}](err)
	// Visit a join that encloses the kernel error before selecting one of its branches.
	if hasJoin && (!hasCause || !errors.Is(cause, joined)) {
		var parts []string
		for _, nested := range joined.Unwrap() {
			parts = append(parts, copyFailureDiagnostic(nested))
		}
		return strings.Join(parts, ": ")
	}
	if hasCause {
		if cause.Log != "" {
			return cause.Log
		}
		if cause.Err == nil {
			return cause.Msg
		}
		return cause.Msg + ": " + copyFailureDiagnostic(cause.Err)
	}
	if nested := errors.Unwrap(err); nested != nil {
		return copyFailureDiagnostic(nested)
	}
	return err.Error()
}

func removedCopiesText(removed []sharingdomain.Sent, places map[string]string) string {
	if len(removed) == 0 {
		return ""
	}
	copies := make([]string, 0, min(len(removed), maxNamedRemovals)+1)
	for i := range removed[:min(len(removed), maxNamedRemovals)] {
		sent := &removed[i]
		label := "the public page"
		if sent.Audience != sharingdomain.AudiencePublic {
			label = "the copy sent to " + sent.To
		}
		if sent.Audience == sharingdomain.AudienceLink {
			label = "the copy by link"
		}
		copies = append(copies, label+" on "+nameOfCopySource(sent, places))
	}
	if more := len(removed) - maxNamedRemovals; more > 0 {
		copies = append(copies, fmt.Sprintf("and %d more", more))
	}
	return " Already removed: " + strings.Join(copies, "; ") + "."
}

func (s *Service) deleteCopySources(ctx context.Context, owner kernel.OwnerID) map[string]string {
	hosts, err := s.d.Store.ListShareHosts(ctx, owner)
	if err != nil && ctx.Err() == nil {
		s.log.WarnContext(ctx, "reading source names for a partial delete", "error", copyFailureDiagnostic(err))
	}
	counts := make(map[string]int, len(hosts))
	for _, host := range hosts {
		counts[strings.ToLower(host.Name)]++
	}
	places := make(map[string]string, len(hosts))
	for _, host := range hosts {
		label := "“" + host.Name + "”"
		if address := copySourceAddress(host.URL); counts[strings.ToLower(host.Name)] > 1 && address != "" {
			label += " (" + address + ")"
		}
		places[host.ID] = label
	}
	return places
}

func nameOfCopySource(sent *sharingdomain.Sent, places map[string]string) string {
	if sent.HostID == "" {
		return "this server"
	}
	if place, ok := places[sent.HostID]; ok {
		return place
	}
	if address := copySourceAddress(sent.Link); address != "" {
		return address
	}
	return "its source"
}

func copySourceAddress(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Host
}
