package oidc

import (
	"encoding/json"
	"strings"
)

// idClaims are the ID token claims beyond the ones go-oidc checks itself.
type idClaims struct {
	Email         string       `json:"email"`
	EmailVerified flexibleBool `json:"email_verified"`
	Name          string       `json:"name"`
	Username      string       `json:"preferred_username"`
	Groups        []string     `json:"groups"`
	// HD is the company a Google account belongs to. Another provider may use
	// the name for anything, so any shape is read.
	HD any `json:"hd"`
}

// hostedDomain is the token's hd when it is text, or empty.
func (c idClaims) hostedDomain() string {
	hd, _ := c.HD.(string)
	return hd
}

// flexibleBool reads a JSON boolean, or the string "true" or "false" that
// some providers send instead.
type flexibleBool bool

// UnmarshalJSON accepts true, false, "true" and "false"; anything else is false.
func (b *flexibleBool) UnmarshalJSON(data []byte) error {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	switch x := v.(type) {
	case bool:
		*b = flexibleBool(x)
	case string:
		*b = flexibleBool(strings.EqualFold(x, "true"))
	default:
		*b = false
	}
	return nil
}

// groupNames normalizes group claims: Keycloak sends full paths such as
// "/cadenza-admins" when its mapper is set to; the leading slash is dropped
// so admins can write the group's name. Empty entries are left out.
func groupNames(in []string) []string {
	out := make([]string, 0, len(in))
	for _, g := range in {
		g = strings.TrimPrefix(strings.TrimSpace(g), "/")
		if g != "" {
			out = append(out, g)
		}
	}
	return out
}
