package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// deviceHandlers serve Local mode device approval: a new phone or
// browser asks and polls; a trusted device or the server console approves.
func (a *API) deviceHandlers() map[string]handler {
	return map[string]handler{
		"trusted-device-request": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.DeviceRequestInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.RequestDevice(r.Context(), in.Name, in.Kind)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.DeviceRequestOutputToSpec(out))
		},
		"trusted-device-poll": a.devicePoll,
		"trusted-device-requests": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PendingDeviceListToSpec)(a.d.Access.PendingDevices(r.Context())))
		},
		"trusted-device-approve": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DeviceCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.limitCodes(r); err != nil {
				return err
			}
			out, err := a.d.Access.ApproveDevice(r.Context(), p.Owner, in.Code)
			if err != nil {
				a.codeFailed(r)
				return err
			}
			return respond(w)(specmap.TrustedDeviceToSpec(out), nil)
		},
		"trusted-device-deny": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DeviceCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.limitCodes(r); err != nil {
				return err
			}
			if err := a.d.Access.DenyDevice(r.Context(), p.Owner, in.Code); err != nil {
				a.codeFailed(r)
				return err
			}
			return done(w, nil)
		},
		"trusted-devices": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.TrustedDeviceListToSpec)(a.d.Access.Devices(r.Context(), p.Owner)))
		},
		"trusted-device-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Access.RemoveDevice(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}

// devicePoll answers a new device; once approved, a browser also gets the
// session cookie, and the phone app keeps the token.
func (a *API) devicePoll(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.DevicePollInput
	if err := decode(r, &in); err != nil {
		return err
	}
	out, token, err := a.d.Access.PollDevice(r.Context(), r.PathValue("id"), in.Secret)
	if err != nil {
		return err
	}
	if token != "" {
		a.setSession(w, token, a.d.Clock.Now().Add(access.DeviceSessionTTL))
	}
	return ok(w, specmap.DevicePollOutputToSpec(out))
}
