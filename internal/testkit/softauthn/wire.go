package softauthn

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
)

// b64url is binary data in WebAuthn's JSON forms: base64url without padding
// (padding is accepted when read).
type b64url []byte

func (b *b64url) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	v, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return err
	}
	*b = v
	return nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// creationOptions is what Create reads of PublicKeyCredentialCreationOptionsJSON.
type creationOptions struct {
	Challenge b64url `json:"challenge"`
	RP        struct {
		ID string `json:"id"`
	} `json:"rp"`
	User struct {
		ID b64url `json:"id"`
	} `json:"user"`
	Exclude []descriptor `json:"excludeCredentials"`
}

// requestOptions is what Get reads of PublicKeyCredentialRequestOptionsJSON.
type requestOptions struct {
	Challenge b64url       `json:"challenge"`
	RPID      string       `json:"rpId"`
	Allow     []descriptor `json:"allowCredentials"`
}

type descriptor struct {
	ID b64url `json:"id"`
}

// publicKeyCredential is the browser's answer, as PublicKeyCredential.toJSON
// writes it.
type publicKeyCredential struct {
	ID         string   `json:"id"`
	RawID      string   `json:"rawId"`
	Type       string   `json:"type"`
	Attachment string   `json:"authenticatorAttachment"`
	Response   response `json:"response"`
	Extensions struct{} `json:"clientExtensionResults"`
}

type response struct {
	ClientDataJSON    string   `json:"clientDataJSON"`
	AttestationObject string   `json:"attestationObject,omitempty"`
	Transports        []string `json:"transports,omitempty"`
	AuthenticatorData string   `json:"authenticatorData,omitempty"`
	Signature         string   `json:"signature,omitempty"`
	UserHandle        string   `json:"userHandle,omitempty"`
}

// hostOf is the host of an origin, the relying party id a browser assumes
// when the options name none.
func hostOf(origin string) string {
	u, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
