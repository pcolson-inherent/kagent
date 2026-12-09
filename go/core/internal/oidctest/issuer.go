// Package oidctest serves a local OIDC identity provider for tests.
package oidctest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const keyID = "oidctest"

// Issuer publishes discovery metadata and a signing key over TLS, and signs ID tokens.
type Issuer struct {
	*httptest.Server
	key *rsa.PrivateKey
}

// NewIssuer starts an issuer that the test closes on cleanup.
func NewIssuer(t testing.TB) *Issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	issuer := &Issuer{key: key}
	mux := http.NewServeMux()
	issuer.Server = httptest.NewTLSServer(mux)
	t.Cleanup(issuer.Close)
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"issuer":                                issuer.URL,
			"authorization_endpoint":                issuer.URL + "/authorize",
			"token_endpoint":                        issuer.URL + "/token",
			"jwks_uri":                              issuer.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA",
			"use": "sig",
			"alg": "RS256",
			"kid": keyID,
			"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	return issuer
}

// IDToken signs a token for audience that is valid for an hour. Claims override
// the defaults, so a test can supply a wrong issuer, audience or expiry.
func (i *Issuer) IDToken(t testing.TB, audience string, claims jwt.MapClaims) string {
	t.Helper()
	return i.sign(t, i.key, audience, claims)
}

// ForgedIDToken signs a token with a key that the issuer does not publish.
func (i *Issuer) ForgedIDToken(t testing.TB, audience string, claims jwt.MapClaims) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	return i.sign(t, key, audience, claims)
}

func (i *Issuer) sign(t testing.TB, key *rsa.PrivateKey, audience string, claims jwt.MapClaims) string {
	t.Helper()
	signed := jwt.MapClaims{
		"iss": i.URL,
		"aud": audience,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(time.Hour).Unix(),
	}
	maps.Copy(signed, claims)
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, signed)
	token.Header["kid"] = keyID
	raw, err := token.SignedString(key)
	require.NoError(t, err)
	return raw
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
