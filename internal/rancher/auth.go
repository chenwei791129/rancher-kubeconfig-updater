package rancher

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

type AuthType string

const (
	AuthTypeLDAP  AuthType = "ldap"
	AuthTypeLocal AuthType = "local"
)

const (
	V1LoginURL    = "/v1-public/login"
	LDAPLoginURL  = "/v3-public/openLdapProviders/openldap?action=login"
	LocalLoginURL = "/v3-public/localProviders/local?action=login"
)

// getRancherToken authenticates with Rancher and returns an API token.
// It tries POST /v1-public/login (Rancher v2.13+) and falls back to the
// deprecated /v3-public provider login only on 404, i.e. Rancher v2.12 and
// older (see docs/adr/0001-login-via-v1-public-with-v3-public-fallback.md).
func getRancherToken(baseurl, username, password string, authType AuthType, httpClient HTTPClient) (string, error) {
	type loginResponse struct {
		Token string `json:"token"`
	}

	var providerType, v3LoginURL string
	switch authType {
	case AuthTypeLDAP:
		providerType, v3LoginURL = "openLdapProvider", LDAPLoginURL
	case AuthTypeLocal:
		providerType, v3LoginURL = "localProvider", LocalLoginURL
	default:
		return "", fmt.Errorf("invalid auth type: %s", authType)
	}

	// /v3-public ignores "type", so the same body works for both endpoints
	jsonBody, err := json.Marshal(map[string]string{
		"type":         providerType,
		"username":     username,
		"password":     password,
		"responseType": "json",
	})
	if err != nil {
		return "", fmt.Errorf("failed to marshal request body: %w", err)
	}

	post := func(loginURL string) ([]byte, int, error) {
		req, err := http.NewRequest("POST", baseurl+loginURL, bytes.NewReader(jsonBody))
		if err != nil {
			return nil, 0, fmt.Errorf("failed to create request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		return doRequest(httpClient, req)
	}

	respBody, respCode, err := post(V1LoginURL)
	if err == nil && respCode == http.StatusNotFound {
		respBody, respCode, err = post(v3LoginURL)
	}
	if err != nil {
		return "", err
	}

	if respCode != http.StatusCreated {
		return "", fmt.Errorf("login failed with status %d: %s", respCode, string(respBody))
	}

	var result loginResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Token == "" {
		return "", fmt.Errorf("token not found in response")
	}

	return result.Token, nil
}
