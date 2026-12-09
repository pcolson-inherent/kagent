package tenantauth_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kagent-dev/kagent/go/api/authorization"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/core/internal/tenantauth"
	"github.com/kagent-dev/kagent/go/core/pkg/auth"
)

func TestOIDCTenantAccess(t *testing.T) {
	policy := tenantauth.New(&configv1.OIDCTenantAccess{
		GroupsClaim: "teams",
		AdminGroups: []string{"platform"},
		Grants: []*configv1.OIDCTenantNamespaceGrant{
			{Groups: []string{"dev", "platform"}, Namespaces: []string{"team-a"}},
			{Groups: []string{"dev"}, Namespaces: []string{"team-b"}},
			{Groups: []string{"finance"}, Namespaces: []string{"billing"}},
		},
	})
	developer := auth.Principal{OIDC: true, Claims: map[string]any{"teams": []any{"dev"}}}
	admin := auth.Principal{OIDC: true, Claims: map[string]any{"teams": []any{"platform"}}}

	t.Run("Given group grants in two namespaces, when a member lists AgentTemplates, assert that the scope includes both namespaces", func(t *testing.T) {
		scope, err := policy.Scope(t.Context(), developer, auth.VerbList, "AgentTemplate")
		require.NoError(t, err)
		require.Equal(t, authorization.AuthorizationScope{
			Kind: authorization.ScopeAnyOf,
			AnyOf: []authorization.ScopeClause{{All: []authorization.ScopePredicate{{
				Attribute: authorization.AttributeNamespace,
				Operator:  authorization.ScopeIn,
				Values:    []string{"team-a", "team-b"},
			}}}},
		}, scope)
	})

	t.Run("Given a tenant member, when they update a CRD, assert that only their namespaces permit the update", func(t *testing.T) {
		require.NoError(t, policy.Check(t.Context(), developer, auth.VerbUpdate, auth.Resource{Type: "Agent", Namespace: "team-b", Name: "agent"}))
		require.Error(t, policy.Check(t.Context(), developer, auth.VerbUpdate, auth.Resource{Type: "Agent", Namespace: "billing", Name: "agent"}))
	})

	t.Run("Given an administrator group, when its member lists templates, assert that the scope is unrestricted", func(t *testing.T) {
		scope, err := policy.Scope(t.Context(), admin, auth.VerbList, "AgentTemplate")
		require.NoError(t, err)
		require.Equal(t, authorization.ScopeAll, scope.Kind)
	})

	t.Run("Given the internal scheduler identity, when it checks access, assert that it can operate Sessions but cannot edit tenant CRDs", func(t *testing.T) {
		scheduler := auth.ControlPlaneSession{}
		ctx := auth.AuthSessionTo(t.Context(), scheduler)
		require.NoError(t, policy.Check(ctx, scheduler.Principal(), auth.VerbCreate, auth.Resource{Type: "Session"}))
		require.Error(t, policy.Check(ctx, scheduler.Principal(), auth.VerbUpdate, auth.Resource{Type: "AgentTemplate", Namespace: "team-a", Name: "assistant"}))
	})

	scenarios := []struct {
		name      string
		principal auth.Principal
	}{
		{
			name:      "Given an unrelated OIDC group, when its member lists templates, assert that the scope is empty",
			principal: auth.Principal{OIDC: true, Claims: map[string]any{"teams": []any{"developer"}}},
		},
		{
			name:      "Given a malformed OIDC group claim, when its subject lists templates, assert that the scope is empty",
			principal: auth.Principal{OIDC: true, Claims: map[string]any{"teams": []any{"platform", 42}}},
		},
		{
			name:      "Given a non-OIDC principal with a matching group claim, when it lists templates, assert that the scope is empty",
			principal: auth.Principal{Claims: map[string]any{"teams": []any{"platform"}}},
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			scope, err := policy.Scope(t.Context(), scenario.principal, auth.VerbList, "AgentTemplate")
			require.NoError(t, err)
			require.Equal(t, authorization.ScopeNone, scope.Kind)
			require.Error(t, policy.Check(t.Context(), scenario.principal, auth.VerbGet, auth.Resource{Type: "AgentTemplate", Namespace: "team-a", Name: "template"}))
		})
	}
}
