package httpapi

import (
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// deviceHandlers serve Local mode device approval (R67): a new phone or
// browser asks and polls; a trusted device or the server console approves.
func (a *API) deviceHandlers() map[string]handler {
	return map[string]handler{
		"trusted-device-request": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			var in spec.DeviceRequestInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.RequestDevice(r.Context(), in.Name)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, out)
		},
		"trusted-device-poll": a.devicePoll,
		"trusted-device-requests": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			return respond(w)(a.d.Access.PendingDevices(r.Context()))
		},
		"trusted-device-approve": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.DeviceCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(a.d.Access.ApproveDevice(r.Context(), p.Owner, in.Code))
		},
		"trusted-device-deny": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			var in spec.DeviceCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Access.DenyDevice(r.Context(), in.Code))
		},
		"trusted-devices": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(a.d.Access.Devices(r.Context(), p.Owner))
		},
		"trusted-device-remove": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, a.d.Access.RemoveDevice(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}

// devicePoll answers a new device; once approved, a browser also gets the
// session cookie, and the phone app keeps the token.
func (a *API) devicePoll(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
	var in spec.DevicePollInput
	if err := decode(r, &in); err != nil {
		return err
	}
	out, token, err := a.d.Access.PollDevice(r.Context(), r.PathValue("id"), in.Secret)
	if err != nil {
		return err
	}
	if token != "" {
		http.SetCookie(w, a.cookie(token, int(access.DeviceSessionTTL/time.Second)))
	}
	return ok(w, out)
}
