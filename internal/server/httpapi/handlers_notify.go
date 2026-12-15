package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// notifyHandlers serve push devices, the notification log and settings.
func (a *API) notifyHandlers() map[string]handler {
	return map[string]handler{
		"push-config": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			return ok(w, a.d.Notify.Config())
		},
		"device-register": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.DeviceInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Notify.Register(r.Context(), p.Owner, in)
			if err != nil {
				return err
			}
			return ok(w, out)
		},
		"device-remove": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, a.d.Notify.Remove(r.Context(), p.Owner, r.PathValue("id")))
		},
		"notification-test": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			n, err := a.d.Notify.Test(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			if n == 0 {
				return kernel.Unavailable("no device received the test notification").
					WithFix("allow notifications in this app, then check the log for errors")
			}
			return ok(w, nil)
		},
		"notifications": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			out, err := a.d.Notify.Log(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, out)
		},
		"notification-settings": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			out, err := a.d.Notify.Settings(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, out)
		},
		"notification-settings-set": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.NotificationSettings
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Notify.SaveSettings(r.Context(), p.Owner, in)
			if err != nil {
				return err
			}
			return ok(w, out)
		},
	}
}
