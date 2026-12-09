package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/core/pkg/auth"
	"github.com/kagent-dev/kagent/go/pkg/logging"
)

var ErrUnauthenticated = errors.New("unauthenticated: missing or invalid Authorization header")

// TokenVerifier verifies a bearer token and returns its claims.
type TokenVerifier interface {
	Verify(ctx context.Context, rawToken string) (map[string]any, error)
}

type ProxyAuthenticator struct {
	userIDClaim string
	// verifier is nil when the proxy alone establishes trust in the token.
	verifier TokenVerifier
}

func NewProxyAuthenticator(userIDClaim string) *ProxyAuthenticator {
	if userIDClaim == "" {
		userIDClaim = "sub"
	}
	return &ProxyAuthenticator{userIDClaim: userIDClaim}
}

// NewTrustedProxyAuthenticator authenticates trusted-proxy credentials. OIDC tenant
// access grants depend on the groups claim, so with that policy the controller
// also verifies the forwarded ID token instead of trusting the network path.
func NewTrustedProxyAuthenticator(config *configv1.AuthenticationConfig) *ProxyAuthenticator {
	authenticator := NewProxyAuthenticator(config.GetUserIdClaim())
	if policy := config.GetOidcTenantAccess(); policy != nil {
		authenticator.verifier = NewOIDCVerifier(policy.GetIssuerUrl(), policy.GetClientId(), nil)
	}
	return authenticator
}

// WithTokenVerifier returns a copy that verifies each bearer token with verifier.
func (a *ProxyAuthenticator) WithTokenVerifier(verifier TokenVerifier) *ProxyAuthenticator {
	verified := *a
	verified.verifier = verifier
	return &verified
}

func (a *ProxyAuthenticator) Authenticate(ctx context.Context, reqHeaders http.Header, query url.Values) (auth.Session, error) {
	if len(reqHeaders.Values("Authorization")) != 1 {
		return nil, ErrUnauthenticated
	}
	authHeader := reqHeaders.Get("Authorization")

	tokenString, ok := strings.CutPrefix(authHeader, "Bearer ")
	if !ok {
		return nil, ErrUnauthenticated
	}

	if len(reqHeaders.Values(auth.TenantHeader)) > 1 {
		return nil, ErrUnauthenticated
	}

	rawClaims, err := a.claims(ctx, tokenString)
	if err != nil {
		return nil, ErrUnauthenticated
	}

	// Direct user call: identity comes from the OIDC JWT claims.
	userID, _ := rawClaims[a.userIDClaim].(string)
	if userID == "" && a.userIDClaim != "sub" {
		userID, _ = rawClaims["sub"].(string)
	}
	if userID == "" {
		return nil, ErrUnauthenticated
	}
	expiresAt, err := jwtExpiration(rawClaims)
	if err != nil {
		return nil, err
	}
	issuer, _ := rawClaims["iss"].(string)
	return &SimpleSession{
		P: auth.Principal{
			ID:     auth.PrincipalID("trusted-proxy:"+issuer, userID),
			Claims: rawClaims,
			OIDC:   true,
			Tenant: strings.TrimSpace(reqHeaders.Get(auth.TenantHeader)),
		},
		bearerCredential: bearerCredential{authHeader: authHeader, expiresAt: expiresAt},
	}, nil
}

func (a *ProxyAuthenticator) UpstreamAuth(r *http.Request, session auth.Session, destinationSessionID string) error {
	return auth.ForwardCredential(r, session)
}

// claims verifies the token when a verifier is configured. Otherwise the configured
// trusted proxy must verify this credential before forwarding it. Kubernetes
// credentials are independently verified by ServiceAccountProvider.
func (a *ProxyAuthenticator) claims(ctx context.Context, tokenString string) (map[string]any, error) {
	if a.verifier == nil {
		return parseJWTPayload(tokenString)
	}
	claims, err := a.verifier.Verify(ctx, tokenString)
	if err != nil {
		logging.FromContext(ctx).DebugContext(ctx, "rejected OIDC bearer token", "error", err)
		return nil, err
	}
	return claims, nil
}

// parseJWTPayload parses JWT claims without signature verification. Callers must
// establish trust through the configured proxy or an independent verifier.
func parseJWTPayload(tokenString string) (map[string]any, error) {
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(tokenString, claims); err != nil {
		return nil, err
	}
	return claims, nil
}
