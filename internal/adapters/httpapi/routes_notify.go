package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// staleSettings refuses a choice made on older settings and says what they are.
type staleSettings struct {
	error
	now spec.NotificationSettings
}

func (e *staleSettings) Unwrap() error { return e.error }

// notifyRoutes register phones and browsers for push and show what was sent.
func (a *API) notifyRoutes() map[string]handler {
	return map[string]handler{
		"push-config": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return ok(w, specmap.PushConfigToSpec(a.d.Notify.Config()))
		},
		"device-register": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DeviceInput
			if err := decode(r, &in); err != nil {
				return err
			}
			in.Keys = in.Keys && a.keys // a server without them stores nothing about them
			out, err := a.d.Notify.Register(r.Context(), p.Owner, p.SignIn(), specmap.DeviceInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.DeviceOutputToSpec(out))
		},
		"device-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Notify.Remove(r.Context(), p.Owner, r.PathValue("id")))
		},
		"device-badge": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DeviceBadgeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Notify.SetBadgeOthers(r.Context(), p.Owner, r.PathValue("id"), in.Others))
		},
		"notification-test": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			n, err := a.d.Notify.Test(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			if n == 0 {
				return kernel.Unavailable("no device received the test notification").
					WithFix("turn notifications off and on, then send another test; in the phone app, check Settings → Notifications")
			}
			return ok(w, nil)
		},
		"notifications": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Notify.Log(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.NotificationLogToSpec(out))
		},
		"notification-settings": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Notify.Settings(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.NotificationSettingsToSpec(out))
		},
		"notification-settings-change": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.NotificationSettingsChange
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Notify.ChangeSettings(r.Context(), p.Owner, specmap.NotificationSettingsChangeFromSpec(in))
			if kernel.HasReason(err, kernel.ReasonStale) {
				return &staleSettings{error: err, now: specmap.NotificationSettingsToSpec(out)}
			}
			if err != nil {
				return err
			}
			return ok(w, specmap.NotificationSettingsToSpec(out))
		},
		"notification-settings-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.NotificationSettings
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Notify.SaveSettings(r.Context(), p.Owner, specmap.NotificationSettingsFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.NotificationSettingsToSpec(out))
		},
	}
}
