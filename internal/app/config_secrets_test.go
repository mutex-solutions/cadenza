package app

import (
	"log/slog"
	"strings"
	"testing"
)

// A setting that may hold a secret is not repeated when it is wrong: the
// error ends up in the log.
func TestWrongSettingsKeepTheirSecrets(t *testing.T) {
	const secret = "5ec4e75ec4e75ec4e75ec4e75ec4e75ec4e75ec4e75ec4e75ec4e75ec4e75ec4"
	s3 := func(name, address string) map[string]string {
		return map[string]string{"CADENZA_S3_BUCKET": "b", "CADENZA_S3_ACCESS_KEY": "a", "CADENZA_S3_SECRET_KEY": "s", name: address}
	}
	for name, tc := range map[string]struct {
		vars map[string]string
		says string
	}{
		"database, one slash":   {map[string]string{"CADENZA_DATABASE": "postgres:/cadenza:" + secret + "@db:5432/cadenza"}, "two slashes"},
		"database, capitals":    {map[string]string{"CADENZA_DATABASE": "Postgres://cadenza:" + secret + "@db/cadenza"}, "small letters"},
		"database, no scheme":   {map[string]string{"CADENZA_DATABASE": "cadenza:" + secret + "@db:5432/cadenza"}, "must start with sqlite: or postgres://"},
		"database, a bad port":  {map[string]string{"CADENZA_DATABASE": "postgres://cadenza:x/" + secret + "@db/cadenza"}, "the port is not a number"},
		"mail":                  {map[string]string{"CADENZA_SMTP_URL": "smtp:/u:" + secret + "@mail", "CADENZA_SMTP_FROM": "a@example.com"}, "smtp: the address must look like"},
		"mail, an escape":       {map[string]string{"CADENZA_SMTP_URL": "smtps://u:%zz" + secret + "@mail", "CADENZA_SMTP_FROM": "a@example.com"}, "smtp: the address must look like"},
		"storage":               {s3("CADENZA_S3_ENDPOINT", "htps://a:"+secret+"@files"), "s3: the endpoint must start with"},
		"storage from outside":  {s3("CADENZA_S3_PUBLIC_ENDPOINT", "a:"+secret+"@files"), "s3: the public endpoint must start with"},
		"relay":                 {map[string]string{"CADENZA_PUSH_RELAY": "htps://a:" + secret + "@relay"}, "CADENZA_PUSH_RELAY"},
		"Firebase account":      {map[string]string{"CADENZA_FCM_SERVICE_ACCOUNT_FILE": `{"private_key": "` + secret + `"}`}, "save it in a file"},
		"partial account":       {map[string]string{"CADENZA_FCM_SERVICE_ACCOUNT_FILE": `"private_key": "` + secret + `"`}, "CADENZA_FCM_SERVICE_ACCOUNT_FILE"},
		"partial key":           {map[string]string{"CADENZA_SECRET_KEY_FILE": secret[:63]}, "CADENZA_SECRET_KEY_FILE"},
		"server key":            {map[string]string{"CADENZA_SECRET_KEY": secret + "0"}, "CADENZA_SECRET_KEY must be"},
		"server key as a file":  {map[string]string{"CADENZA_SECRET_KEY_FILE": secret}, "takes the path of a file"},
		"human check, one half": {map[string]string{"CADENZA_TURNSTILE_SECRET": secret}, "or neither"},
		"metrics":               {map[string]string{"CADENZA_METRICS_TOKEN": secret[:15]}, "at least 16"},
		"traces":                {map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://u:" + secret + "@traces"}, "OTEL_EXPORTER_OTLP_ENDPOINT must be"},
		"traces, a header":      {map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": "https://traces.example.com", "OTEL_EXPORTER_OTLP_HEADERS": secret}, "invalid OTEL_EXPORTER_OTLP_HEADERS"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.vars["CADENZA_DATA_DIR"] = t.TempDir()
			var log strings.Builder
			cfg, err := LoadConfig(env(tc.vars))
			if err == nil {
				var s *Server
				if s, err = New(t.Context(), cfg, "test", slog.New(slog.NewTextHandler(&log, nil))); err == nil {
					s.Close()
					t.Fatal("the server started")
				}
			}
			if said := err.Error() + log.String(); strings.Contains(said, secret[:15]) {
				t.Errorf("the secret is in the output: %s", said)
			}
			if !strings.Contains(err.Error(), tc.says) {
				t.Errorf("the error %q doesn't say %q", err, tc.says)
			}
		})
	}
}
