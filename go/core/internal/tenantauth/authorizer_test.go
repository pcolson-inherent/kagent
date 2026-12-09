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

func TestOIDCTenantSelection(t *testing.T) {
	team := "team"
	billing := "billing"
	policy := tenantauth.New(&configv1.OIDCTenantAccess{
		AdminGroups: []string{"platform"},
		Grants: []*configv1.OIDCTenantNamespaceGrant{
			{Tenant: &team, Groups: []string{"dev"}, Namespaces: []string{"team-a"}},
			{Tenant: &team, Groups: []string{"ops"}, Namespaces: []string{"team-ops"}},
			{Tenant: &billing, Groups: []string{"dev", "finance"}, Namespaces: []string{"billing"}},
			{Groups: []string{"dev"}, Namespaces: []string{"sandbox"}},
		},
	})
	member := func(tenant string, groups ...any) auth.Principal {
		return auth.Principal{OIDC: true, Tenant: tenant, Claims: map[string]any{"groups": groups}}
	}

	scenarios := []struct {
		name      string
		principal auth.Principal
		want      []string
	}{
		{
			name:      "Given a member of two tenants, when they select no tenant, assert that they see every granted namespace",
			principal: member("", "dev"),
			want:      []string{"billing", "sandbox", "team-a"},
		},
		{
			name:      "Given a member of two tenants, when they select one tenant, assert that they see only their namespaces in it",
			principal: member("team", "dev"),
			want:      []string{"team-a"},
		},
		{
			name:      "Given an administrator, when they select a tenant, assert that they see all of its namespaces",
			principal: member("team", "platform"),
			want:      []string{"team-a", "team-ops"},
		},
		{
			name:      "Given a member, when they select a tenant without one of their groups, assert that they see no namespace",
			principal: member("team", "finance"),
			want:      []string{},
		},
		{
			name:      "Given a member, when they select an unknown tenant, assert that they see no namespace",
			principal: member("finance", "finance"),
			want:      []string{},
		},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			namespaces, restricted := policy.VisibleNamespaces(scenario.principal)
			require.True(t, restricted)
			require.Equal(t, scenario.want, namespaces)
		})
	}

	t.Run("Given a member of two tenants, when they update a resource in the other tenant while one is selected, assert that the update is denied", func(t *testing.T) {
		resource := auth.Resource{Type: "Agent", Namespace: "billing", Name: "agent"}
		require.Error(t, policy.Check(t.Context(), member("team", "dev"), auth.VerbUpdate, resource))
		require.NoError(t, policy.Check(t.Context(), member("billing", "dev"), auth.VerbUpdate, resource))
	})
}

func TestOIDCConfigurationWrites(t *testing.T) {
	disabled, enabled := false, true
	developer := auth.Principal{OIDC: true, Claims: map[string]any{"groups": []any{"dev"}}}
	editor := auth.Principal{OIDC: true, Claims: map[string]any{"groups": []any{"dev", "editors"}}}
	admin := auth.Principal{OIDC: true, Claims: map[string]any{"groups": []any{"platform"}}}
	policy := func(allow *bool, writers ...string) *tenantauth.Authorizer {
		return tenantauth.New(&configv1.OIDCTenantAccess{
			AdminGroups:               []string{"platform"},
			AllowConfigurationWrites:  allow,
			ConfigurationWriterGroups: writers,
			Grants:                    []*configv1.OIDCTenantNamespaceGrant{{Groups: []string{"dev"}, Namespaces: []string{"team-a"}}},
		})
	}

	scenarios := []struct {
		name       string
		authorizer *tenantauth.Authorizer
		principal  auth.Principal
		want       bool
	}{
		{name: "Given no write setting, when a member asks to write configuration, assert that writes are allowed", authorizer: policy(nil), principal: developer, want: true},
		{name: "Given writes enabled for everyone, when a member asks to write configuration, assert that writes are allowed", authorizer: policy(&enabled), principal: developer, want: true},
		{name: "Given configuration managed as code, when an administrator asks to write configuration, assert that writes are denied", authorizer: policy(&disabled), principal: admin, want: false},
		{name: "Given writes limited to a group, when one of its members asks to write configuration, assert that writes are allowed", authorizer: policy(&enabled, "editors"), principal: editor, want: true},
		{name: "Given writes limited to a group, when a member outside it asks to write configuration, assert that writes are denied", authorizer: policy(&enabled, "editors"), principal: developer, want: false},
		{name: "Given writes limited to a group, when an administrator outside it asks to write configuration, assert that writes are denied", authorizer: policy(&enabled, "editors"), principal: admin, want: false},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			require.Equal(t, scenario.want, scenario.authorizer.CanWriteConfiguration(scenario.principal))
		})
	}
}
