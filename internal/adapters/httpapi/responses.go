package httpapi

import (
	"net/http"
	"strconv"
	"time"

)

// done answers {} for a call with nothing to return, or returns its error.
func done(w http.ResponseWriter, err error) error {
	if err != nil {
		return err
	}
	return ok(w, nil)
}

// waitTimeout reads ?timeout=<seconds>, clamped to [0, maxWait].
func waitTimeout(r *http.Request) time.Duration {
	v := r.URL.Query().Get("timeout")
	if v == "" {
		return defaultWait
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return defaultWait
	}
	d := time.Duration(n) * time.Second
	if d > maxWait {
		d = maxWait
	}
	return d
}

// respond writes a service's answer, or returns its error.
func respond(w http.ResponseWriter) func(out any, err error) error {
	return func(out any, err error) error {
		if err != nil {
			return err
		}
		return ok(w, out)
	}
}

// created is respond for a call that made something: 201 Created.
func created(w http.ResponseWriter) func(out any, err error) error {
	return func(out any, err error) error {
		if err != nil {
			return err
		}
		return writeJSON(w, http.StatusCreated, out)
	}
}
