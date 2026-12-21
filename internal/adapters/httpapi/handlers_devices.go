package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// deviceHandlers serve device approval: a new phone or browser asks and
// polls; a device that is signed in, or the server console, approves it.
func (a *API) deviceHandlers() map[string]handler {
	return map[string]handler{
		"trusted-device-request": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.DeviceRequestInput
			if err := decode(r, &in); err != nil {
				return err
			}
			ask := access.DeviceAsk{Name: in.Name, InstallID: in.InstallID, Kind: in.Kind, Where: clientIP(r, a.d.TrustedProxies)}
			out, err := a.d.Access.RequestDevice(r.Context(), ask)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.DeviceRequestOutputToSpec(out))
		},
		"trusted-device-poll": a.devicePoll,
		"trusted-device-cancel": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.DevicePollInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Access.CancelDevice(r.Context(), r.PathValue("id"), in.Secret))
		},
		"trusted-device-requests": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PendingDeviceListToSpec)(a.d.Access.PendingDevices(r.Context())))
		},
		"trusted-device-lookup": a.deviceCode(func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal, code string) error {
			out, err := a.d.Access.LookupDevice(r.Context(), p, code)
			if err != nil {
				return err
			}
			return ok(w, specmap.PendingDeviceToSpec(out))
		}),
		"trusted-device-approve": a.deviceCode(func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal, code string) error {
			out, err := a.d.Access.ApproveDevice(r.Context(), p, code)
			if err != nil {
				return err
			}
			return ok(w, specmap.TrustedDeviceToSpec(out))
		}),
		"trusted-device-deny": a.deviceCode(func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal, code string) error {
			return done(w, a.d.Access.DenyDevice(r.Context(), p, code))
		}),
		"trusted-devices": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.TrustedDeviceListToSpec)(a.d.Access.Devices(r.Context(), p.Owner)))
		},
		"trusted-device-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Access.RemoveDevice(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}

// deviceCode runs a call that names a waiting device by its code, within the
// address's allowance of wrong codes.
func (a *API) deviceCode(call func(http.ResponseWriter, *http.Request, *accessdomain.Principal, string) error) handler {
	return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
		var in spec.DeviceCodeInput
		if err := decode(r, &in); err != nil {
			return err
		}
		if err := a.limitCodes(r); err != nil {
			return err
		}
		err := call(w, r, p, in.Code)
		if err != nil {
			a.codeFailed(r)
		}
		return err
	}
}

// devicePoll answers a new device; once approved, a browser also gets the
// session cookie, and the phone app keeps the token.
func (a *API) devicePoll(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.DevicePollInput
	if err := decode(r, &in); err != nil {
		return err
	}
	poll, err := a.d.Access.PollDevice(r.Context(), r.PathValue("id"), in.Secret)
	if err != nil {
		return err
	}
	if poll.Cookie != "" {
		a.setSession(w, poll.Cookie, poll.CookieUntil)
	}
	return ok(w, specmap.DevicePollOutputToSpec(poll.Out))
}
