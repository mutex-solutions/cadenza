package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// StatusOf maps an error kind to an HTTP status.
func StatusOf(k kernel.Kind) int {
	switch k {
	case kernel.KindInvalid:
		return http.StatusBadRequest
	case kernel.KindNotFound:
		return http.StatusNotFound
	case kernel.KindConflict:
		return http.StatusConflict
	case kernel.KindUnauthorized:
		return http.StatusUnauthorized
	case kernel.KindForbidden:
		return http.StatusForbidden
	case kernel.KindRateLimited:
		return http.StatusTooManyRequests
	case kernel.KindUnavailable:
		return http.StatusServiceUnavailable
	case kernel.KindOutdated:
		return http.StatusUpgradeRequired
	default:
		return http.StatusInternalServerError
	}
}

func writeErr(w http.ResponseWriter, log *slog.Logger, err error) {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		ke = kernel.Internal(err, "unexpected error")
	}
	// observe set the request id on the response before the handler ran.
	id := w.Header().Get(spec.HeaderRequestID)
	if errors.Is(err, context.Canceled) {
		log.Debug("request canceled", "error", err, "request_id", id)
		return
	}
	body := spec.Error{Error: spec.ErrorBody{Kind: string(ke.Kind), Message: ke.Msg, Fix: ke.Fix, RequestID: id, ArtifactID: ke.ArtifactID, Reason: ke.Reason, Free: ke.Free}}
	var stale *staleSettings
	if errors.As(err, &stale) {
		body.Error.Notifications = &stale.now
	}
	if ke.RetryAfter > 0 {
		body.Error.RetryAfter = kernel.Seconds(ke.RetryAfter)
		w.Header().Set("Retry-After", strconv.Itoa(body.Error.RetryAfter))
	}
	if kernel.DatabaseAway(ke) {
		log.Warn("the database is away", "error", err, "request_id", id)
	}
	if ke.Kind == kernel.KindInternal {
		log.Error("internal error", "error", err, "request_id", id)
		body.Error.Message = "something went wrong on the server"
	}
	if err := writeJSON(w, StatusOf(ke.Kind), body); err != nil {
		log.Debug("writing error response", "error", err)
	}
}
