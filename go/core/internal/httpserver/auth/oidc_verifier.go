package auth

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/kagent-dev/kagent/go/pkg/logging"
)

// discoveryTimeout bounds the issuer discovery request made on behalf of a caller.
const discoveryTimeout = 10 * time.Second

// OIDCVerifier verifies ID tokens issued for one OIDC client.
//
// Discovery runs on first use rather than at startup, so an identity provider
// outage delays authentication instead of stopping the controller. A failed
// discovery is retried by the next request.
type OIDCVerifier struct {
	issuerURL string
	clientID  string
	client    *http.Client

	mu       sync.Mutex
	verifier *oidc.IDTokenVerifier
}

// NewOIDCVerifier verifies the signature, issuer, audience and expiry of ID tokens.
// A nil client uses http.DefaultClient.
func NewOIDCVerifier(issuerURL, clientID string, client *http.Client) *OIDCVerifier {
	if client == nil {
		client = http.DefaultClient
	}
	return &OIDCVerifier{issuerURL: issuerURL, clientID: clientID, client: client}
}

// Verify returns the claims of a valid ID token.
func (v *OIDCVerifier) Verify(ctx context.Context, rawToken string) (map[string]any, error) {
	verifier, err := v.idTokenVerifier(ctx)
	if err != nil {
		return nil, err
	}
	token, err := verifier.Verify(oidc.ClientContext(ctx, v.client), rawToken)
	if err != nil {
		return nil, err
	}
	claims := map[string]any{}
	if err := token.Claims(&claims); err != nil {
		return nil, err
	}
	return claims, nil
}

func (v *OIDCVerifier) idTokenVerifier(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.verifier != nil {
		return v.verifier, nil
	}
	discoveryContext, cancel := context.WithTimeout(oidc.ClientContext(context.WithoutCancel(ctx), v.client), discoveryTimeout)
	defer cancel()
	provider, err := oidc.NewProvider(discoveryContext, v.issuerURL)
	if err != nil {
		err = fmt.Errorf("discover OIDC issuer %q: %w", v.issuerURL, err)
		logging.FromContext(ctx).WarnContext(ctx, "OIDC token verification is unavailable", "error", err)
		return nil, err
	}
	// The key set refreshes itself with this background context when keys rotate.
	v.verifier = provider.VerifierContext(oidc.ClientContext(context.Background(), v.client), &oidc.Config{ClientID: v.clientID})
	return v.verifier, nil
}
