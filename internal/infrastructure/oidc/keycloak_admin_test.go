package oidc

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// rotateKeys adds a new RSA signing key to the realm with a higher priority
// than any before it, through Keycloak's admin API, as an operator rotating
// keys would. Keycloak signs new tokens with it at once.
func (k *keycloak) rotateKeys() {
	k.t.Helper()
	token := k.adminToken()
	body, err := json.Marshal(map[string]any{
		"name": "rotated-" + strconv.FormatInt(time.Now().UnixNano(), 10), "providerId": "rsa-generated",
		"providerType": "org.keycloak.keys.KeyProvider", "parentId": "cadenza",
		"config": map[string][]string{
			"priority": {strconv.FormatInt(time.Now().Unix(), 10)}, "enabled": {"true"}, "active": {"true"},
			"algorithm": {"RS256"}, "keySize": {"2048"},
		},
	})
	if err != nil {
		k.t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, k.base+"/admin/realms/cadenza/components", bytes.NewReader(body))
	if err != nil {
		k.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		k.t.Fatal(err)
	}
	defer closeBody(k.t, resp)
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		k.t.Fatalf("adding a key: %s %s", resp.Status, b)
	}
}

// adminToken signs in to the master realm as the bootstrap admin.
func (k *keycloak) adminToken() string {
	k.t.Helper()
	resp, err := http.PostForm(k.base+"/realms/master/protocol/openid-connect/token", url.Values{
		"grant_type": {"password"}, "client_id": {"admin-cli"}, "username": {kcAdminUser}, "password": {kcAdminPassword},
	})
	if err != nil {
		k.t.Fatal(err)
	}
	defer closeBody(k.t, resp)
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.AccessToken == "" {
		k.t.Fatalf("admin sign-in: %s %v", resp.Status, err)
	}
	return out.AccessToken
}
