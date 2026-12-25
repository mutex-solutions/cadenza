package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// An admin's old page changes one switch: what another admin turned off since
// stays off, and company SSO keeps its secret.
func TestChangingOneSigninSettingKeepsTheOthers(t *testing.T) {
	e := newSigninEnv(t)
	on, off := true, false
	sso := access.SSOSettingsView{On: true, Name: "Acme", Issuer: "https://id.acme.dev", ClientID: "c", ClientSecret: "s"}
	_, err := e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{SSO: &sso})
	must(t, err)
	_, err = e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{EmailLink: &off})
	must(t, err)
	got, err := e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{Password: &on})
	must(t, err)
	if !got.Passkey || got.EmailLink || !got.Password || !got.SSO.On || got.SSO.Name != "Acme" {
		t.Fatalf("settings = %+v, sso %+v", got, got.SSO)
	}
	_, err = e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{SSO: &access.SSOSettingsView{}})
	must(t, err)
	_, err = e.sg.ChangeSettings(ctx, e.owner, access.SigninSettingsChange{Passkey: &off})
	wantKind(t, err, kernel.KindInvalid) // the last way in
}
